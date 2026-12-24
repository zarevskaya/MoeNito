package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"moenito/shared/model"
)

// DockerCollector lit les conteneurs en lecture seule via socket Unix ou docker-socket-proxy (TCP/HTTP).
type DockerCollector struct {
	client   *http.Client
	baseURL  string
	mu       sync.Mutex
	lastNet  map[string]netSample
}

type netSample struct {
	rx uint64
	tx uint64
	at time.Time
}

func NewDockerCollector(dockerHost string) *DockerCollector {
	h := strings.TrimSpace(dockerHost)
	if h == "" {
		h = "unix:///var/run/docker.sock"
	}
	if strings.HasPrefix(h, "unix://") {
		sockPath := strings.TrimPrefix(h, "unix://")
		tr := &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", sockPath)
			},
		}
		return &DockerCollector{
			client:  &http.Client{Transport: tr, Timeout: 6 * time.Second},
			baseURL: "http://docker",
			lastNet: make(map[string]netSample),
		}
	}
	if strings.HasPrefix(h, "tcp://") {
		h = "http://" + strings.TrimPrefix(h, "tcp://")
	}
	return &DockerCollector{
		client:  &http.Client{Timeout: 6 * time.Second},
		baseURL: strings.TrimRight(h, "/"),
		lastNet: make(map[string]netSample),
	}
}

func (d *DockerCollector) Check(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+"/_ping", nil)
	if err != nil {
		return err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("docker _ping returned status %d", resp.StatusCode)
	}
	return nil
}

type dockerContainerListItem struct {
	ID      string   `json:"Id"`
	Names   []string `json:"Names"`
	Image   string   `json:"Image"`
	State   string   `json:"State"`
	Status  string   `json:"Status"`
	Created int64    `json:"Created"`
}

type dockerStatsResp struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs     uint32 `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemCPUUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
	Networks map[string]struct {
		RxBytes uint64 `json:"rx_bytes"`
		TxBytes uint64 `json:"tx_bytes"`
	} `json:"networks"`
}

func (d *DockerCollector) Collect(ctx context.Context) ([]model.ContainerStat, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.baseURL+"/containers/json?all=1", nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("docker list returned %d", resp.StatusCode)
	}
	var list []dockerContainerListItem
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&list); err != nil {
		return nil, err
	}

	out := make([]model.ContainerStat, len(list))
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	now := time.Now()

	for i, c := range list {
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		shortID := c.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		item := model.ContainerStat{
			ID:        shortID,
			Name:      name,
			Image:     c.Image,
			State:     strings.ToLower(c.State),
			Status:    c.Status,
			Health:    extractHealth(c.Status),
			StartedAt: c.Created,
		}
		out[i] = item

		if item.State != "running" {
			continue
		}
		wg.Add(1)
		go func(idx int, fullID, sID string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			st, err := d.fetchStats(ctx, fullID)
			if err != nil {
				return
			}
			cpuPct := calcContainerCPU(st)
			memUsed := st.MemoryStats.Usage
			if cache := st.MemoryStats.Stats["inactive_file"]; cache > 0 && memUsed > cache {
				memUsed -= cache
			} else if cache := st.MemoryStats.Stats["cache"]; cache > 0 && memUsed > cache {
				memUsed -= cache
			}
			var rx, tx uint64
			for _, nw := range st.Networks {
				rx += nw.RxBytes
				tx += nw.TxBytes
			}
			rxBps, txBps := d.netRate(sID, rx, tx, now)
			out[idx].CPUPct = cpuPct
			out[idx].MemUsed = memUsed
			out[idx].MemLimit = st.MemoryStats.Limit
			out[idx].NetRxBps = rxBps
			out[idx].NetTxBps = txBps
		}(i, c.ID, shortID)
	}
	wg.Wait()
	activeIDs := make(map[string]struct{}, len(out))
	for _, c := range out {
		activeIDs[c.ID] = struct{}{}
	}
	d.mu.Lock()
	for id := range d.lastNet {
		if _, ok := activeIDs[id]; !ok {
			delete(d.lastNet, id)
		}
	}
	d.mu.Unlock()
	return out, nil
}

func (d *DockerCollector) fetchStats(ctx context.Context, id string) (*dockerStatsResp, error) {
	u := fmt.Sprintf("%s/containers/%s/stats?stream=false&one-shot=false", d.baseURL, url.PathEscape(id))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("stats status %d", resp.StatusCode)
	}
	var st dockerStatsResp
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&st); err != nil {
		return nil, err
	}
	return &st, nil
}

func calcContainerCPU(st *dockerStatsResp) float64 {
	cpuDelta := float64(st.CPUStats.CPUUsage.TotalUsage) - float64(st.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(st.CPUStats.SystemCPUUsage) - float64(st.PreCPUStats.SystemCPUUsage)
	if cpuDelta <= 0 || sysDelta <= 0 {
		return 0
	}
	cpus := float64(st.CPUStats.OnlineCPUs)
	if cpus <= 0 {
		cpus = 1
	}
	return (cpuDelta / sysDelta) * cpus * 100.0
}

func (d *DockerCollector) netRate(id string, rx, tx uint64, now time.Time) (float64, float64) {
	d.mu.Lock()
	defer d.mu.Unlock()
	prev, ok := d.lastNet[id]
	d.lastNet[id] = netSample{rx: rx, tx: tx, at: now}
	if !ok {
		return 0, 0
	}
	dt := now.Sub(prev.at).Seconds()
	if dt <= 0.1 {
		return 0, 0
	}
	var rxBps, txBps float64
	if rx >= prev.rx {
		rxBps = float64(rx-prev.rx) / dt
	}
	if tx >= prev.tx {
		txBps = float64(tx-prev.tx) / dt
	}
	return rxBps, txBps
}

func extractHealth(status string) string {
	low := strings.ToLower(status)
	switch {
	case strings.Contains(low, "(unhealthy)"):
		return "unhealthy"
	case strings.Contains(low, "(healthy)"):
		return "healthy"
	case strings.Contains(low, "(starting)"):
		return "starting"
	default:
		return ""
	}
}
