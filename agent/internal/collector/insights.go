package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type TempSensor struct {
	Label string  `json:"label"`
	TempC float64 `json:"temp_c"`
}

type SmartDisk struct {
	Device      string `json:"device"`
	Model       string `json:"model,omitempty"`
	Health      string `json:"health"` // "PASSED" | "FAILED" | "UNKNOWN"
	TempC       int    `json:"temp_c,omitempty"`
	PowerOnHrs  int    `json:"power_on_hours,omitempty"`
	Reallocated int    `json:"reallocated,omitempty"`
}

type ProcStat struct {
	PID    int     `json:"pid"`
	Name   string  `json:"name"`
	CPUPct float64 `json:"cpu_pct"`
	MemMB  float64 `json:"mem_mb"`
}

type ServiceStat struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Active bool   `json:"active"`
}

type InsightsInfo struct {
	Temps     []TempSensor  `json:"temps,omitempty"`
	MaxTempC  float64       `json:"max_temp_c,omitempty"`
	Smart     []SmartDisk   `json:"smart,omitempty"`
	GPUs      []GPUStat     `json:"gpus,omitempty"`
	RAID      []RAIDArray   `json:"raid,omitempty"`
	ZFS       []ZFSPool     `json:"zfs,omitempty"`
	TopCPU    []ProcStat    `json:"top_cpu,omitempty"`
	TopMem    []ProcStat    `json:"top_mem,omitempty"`
	Services  []ServiceStat `json:"services,omitempty"`
	CheckedAt int64         `json:"checked_at"`
}

type InsightsCollector struct {
	updater *UpdaterClient

	mu          sync.Mutex
	cached      *InsightsInfo
	cachedAt    time.Time
	smartCache  []SmartDisk
	smartAt     time.Time
	hwCache     *HardwareExtra
	hwAt        time.Time
	prevProcCPU map[int]uint64
	prevSample  time.Time
	pageSize    uint64
}

func NewInsightsCollector(updater *UpdaterClient) *InsightsCollector {
	ps := os.Getpagesize()
	if ps <= 0 {
		ps = 4096
	}
	return &InsightsCollector{
		updater:     updater,
		prevProcCPU: make(map[int]uint64),
		pageSize:    uint64(ps),
	}
}

func (c *InsightsCollector) Name() string { return "insights" }

func (c *InsightsCollector) Collect(ctx context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	if c.cached != nil && time.Since(c.cachedAt) < 15*time.Second {
		out := c.cached
		c.mu.Unlock()
		return json.Marshal(out)
	}
	needSmart := c.updater != nil && (c.smartAt.IsZero() || time.Since(c.smartAt) >= 5*time.Minute)
	smartCached := c.smartCache
	needHW := c.updater != nil && (c.hwAt.IsZero() || time.Since(c.hwAt) >= 30*time.Second)
	hwCached := c.hwCache
	c.mu.Unlock()

	temps, maxTemp := collectTemperatures()
	topCPU, topMem := c.collectTopProcesses()
	services := collectCommonServices()
	sysfsGPUs := collectSysfsGPUs(hostSysDir())
	raidArrays := collectRAIDArrays()
	zfsPools := collectProcZFSPools()

	smart := smartCached
	if needSmart {
		if disks, err := c.updater.Smart(ctx); err == nil {
			smart = disks
		}
		c.mu.Lock()
		c.smartCache = smart
		c.smartAt = time.Now()
		c.mu.Unlock()
	}

	hw := hwCached
	if needHW {
		if extra, err := c.updater.Hardware(ctx); err == nil {
			hw = extra
		}
		c.mu.Lock()
		c.hwCache = hw
		c.hwAt = time.Now()
		c.mu.Unlock()
	}

	gpus := sysfsGPUs
	if hw != nil {
		gpus = mergeGPUs(sysfsGPUs, hw.GPUs)
		if len(hw.ZFS) > 0 {
			zfsPools = hw.ZFS
		}
	}

	// Inclut aussi les températures SMART et GPU dans maxTemp si plus élevées
	for _, d := range smart {
		if float64(d.TempC) > maxTemp {
			maxTemp = float64(d.TempC)
		}
	}
	for _, g := range gpus {
		if g.TempC > maxTemp {
			maxTemp = g.TempC
		}
	}

	info := &InsightsInfo{
		Temps:     temps,
		MaxTempC:  maxTemp,
		Smart:     smart,
		GPUs:      gpus,
		RAID:      raidArrays,
		ZFS:       zfsPools,
		TopCPU:    topCPU,
		TopMem:    topMem,
		Services:  services,
		CheckedAt: time.Now().Unix(),
	}

	c.mu.Lock()
	c.cached = info
	c.cachedAt = time.Now()
	c.mu.Unlock()
	return json.Marshal(info)
}

// --- Températures (lecture seule /host/sys) ---

func hostSysDir() string {
	if env := strings.TrimSpace(os.Getenv("HOST_SYS")); env != "" && isDir(env) {
		return env
	}
	if isDir("/host/sys") {
		return "/host/sys"
	}
	return "/sys"
}

func collectTemperatures() ([]TempSensor, float64) {
	sysDir := hostSysDir()
	sensors := readHwmonTemps(filepath.Join(sysDir, "class", "hwmon"))
	if len(sensors) == 0 {
		sensors = readThermalZoneTemps(filepath.Join(sysDir, "class", "thermal"))
	}
	sort.Slice(sensors, func(i, j int) bool {
		return sensors[i].TempC > sensors[j].TempC
	})
	if len(sensors) > 12 {
		sensors = sensors[:12]
	}
	var maxT float64
	for _, s := range sensors {
		if s.TempC > maxT {
			maxT = s.TempC
		}
	}
	return sensors, maxT
}

func readHwmonTemps(hwmonRoot string) []TempSensor {
	entries, err := os.ReadDir(hwmonRoot)
	if err != nil {
		return nil
	}
	var out []TempSensor
	seen := make(map[string]struct{})
	for _, e := range entries {
		dir := filepath.Join(hwmonRoot, e.Name())
		chip := readTrimmed(filepath.Join(dir, "name"))
		files, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, f := range files {
			fn := f.Name()
			if !strings.HasPrefix(fn, "temp") || !strings.HasSuffix(fn, "_input") {
				continue
			}
			raw := readTrimmed(filepath.Join(dir, fn))
			milli, err := strconv.ParseFloat(raw, 64)
			if err != nil || milli <= 0 || milli > 150000 {
				continue
			}
			tempC := float64(int(milli/100+0.5)) / 10.0 // arrondi à 0.1°C
			prefix := strings.TrimSuffix(fn, "_input")
			lbl := readTrimmed(filepath.Join(dir, prefix+"_label"))
			label := chip
			if lbl != "" {
				if chip != "" {
					label = fmt.Sprintf("%s · %s", chip, lbl)
				} else {
					label = lbl
				}
			}
			if label == "" {
				label = e.Name() + " " + prefix
			}
			if _, dup := seen[label]; dup {
				continue
			}
			seen[label] = struct{}{}
			out = append(out, TempSensor{Label: label, TempC: tempC})
		}
	}
	return out
}

func readThermalZoneTemps(thermalRoot string) []TempSensor {
	entries, err := os.ReadDir(thermalRoot)
	if err != nil {
		return nil
	}
	var out []TempSensor
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), "thermal_zone") {
			continue
		}
		dir := filepath.Join(thermalRoot, e.Name())
		raw := readTrimmed(filepath.Join(dir, "temp"))
		milli, err := strconv.ParseFloat(raw, 64)
		if err != nil || milli <= 0 || milli > 150000 {
			continue
		}
		typ := readTrimmed(filepath.Join(dir, "type"))
		if typ == "" {
			typ = e.Name()
		}
		out = append(out, TempSensor{
			Label: typ,
			TempC: float64(int(milli/100+0.5)) / 10.0,
		})
	}
	return out
}

func readTrimmed(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

// --- Top 5 Processus CPU & RAM (lecture seule /host/proc) ---

func (c *InsightsCollector) collectTopProcesses() (topCPU []ProcStat, topMem []ProcStat) {
	procDir := hostProcDir()
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return nil, nil
	}

	now := time.Now()
	c.mu.Lock()
	prevMap := c.prevProcCPU
	prevTime := c.prevSample
	c.mu.Unlock()

	dt := now.Sub(prevTime).Seconds()
	hasPrev := !prevTime.IsZero() && dt > 0.2

	curMap := make(map[int]uint64, len(entries))
	var all []ProcStat

	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil || pid <= 0 {
			continue
		}
		statRaw, err := os.ReadFile(filepath.Join(procDir, e.Name(), "stat"))
		if err != nil {
			continue
		}
		name, cpuTicks, rssPages, ok := parseProcStatLine(string(statRaw))
		if !ok || name == "" {
			continue
		}
		curMap[pid] = cpuTicks

		var cpuPct float64
		if hasPrev {
			if prevTicks, found := prevMap[pid]; found && cpuTicks >= prevTicks {
				// Linux USER_HZ = 100 ticks/sec
				cpuPct = float64(cpuTicks-prevTicks) / (dt * 100.0) * 100.0
				cpuPct = float64(int(cpuPct*10+0.5)) / 10.0
			}
		}
		memMB := float64(rssPages*c.pageSize) / (1024 * 1024)
		memMB = float64(int(memMB*10+0.5)) / 10.0

		all = append(all, ProcStat{
			PID:    pid,
			Name:   name,
			CPUPct: cpuPct,
			MemMB:  memMB,
		})
	}

	c.mu.Lock()
	c.prevProcCPU = curMap
	c.prevSample = now
	c.mu.Unlock()

	if len(all) == 0 {
		return nil, nil
	}

	// Top 5 CPU
	byCPU := append([]ProcStat(nil), all...)
	sort.Slice(byCPU, func(i, j int) bool {
		if byCPU[i].CPUPct != byCPU[j].CPUPct {
			return byCPU[i].CPUPct > byCPU[j].CPUPct
		}
		return byCPU[i].MemMB > byCPU[j].MemMB
	})
	if len(byCPU) > 5 {
		byCPU = byCPU[:5]
	}

	// Top 5 RAM
	byMem := append([]ProcStat(nil), all...)
	sort.Slice(byMem, func(i, j int) bool {
		return byMem[i].MemMB > byMem[j].MemMB
	})
	if len(byMem) > 5 {
		byMem = byMem[:5]
	}

	return byCPU, byMem
}

// parseProcStatLine parse /proc/[pid]/stat en gérant les noms de processus contenant des espaces ou parenthèses.
func parseProcStatLine(line string) (name string, cpuTicks uint64, rssPages uint64, ok bool) {
	open := strings.IndexByte(line, '(')
	closeIdx := strings.LastIndexByte(line, ')')
	if open < 0 || closeIdx <= open || closeIdx+2 >= len(line) {
		return "", 0, 0, false
	}
	name = line[open+1 : closeIdx]
	fields := strings.Fields(line[closeIdx+2:])
	// fields[0] = state (champ 3), donc utime (14) = index 11, stime (15) = index 12, rss (24) = index 21
	if len(fields) < 22 {
		return "", 0, 0, false
	}
	utime, err1 := strconv.ParseUint(fields[11], 10, 64)
	stime, err2 := strconv.ParseUint(fields[12], 10, 64)
	rss, err3 := strconv.ParseInt(fields[21], 10, 64)
	if err1 != nil || err2 != nil || err3 != nil || rss < 0 {
		return "", 0, 0, false
	}
	return name, utime + stime, uint64(rss), true
}

// --- Détection des services système clés (lecture seule) ---

type watchedService struct {
	name      string
	label     string
	unitFiles []string
	procNames []string
}

var commonServices = []watchedService{
	{"docker", "Docker", []string{"docker.service"}, []string{"dockerd"}},
	{"sshd", "SSH", []string{"ssh.service", "sshd.service"}, []string{"sshd"}},
	{"nginx", "Nginx", []string{"nginx.service"}, []string{"nginx"}},
	{"caddy", "Caddy", []string{"caddy.service"}, []string{"caddy"}},
	{"smbd", "Samba (SMB)", []string{"smbd.service"}, []string{"smbd"}},
	{"nfs-server", "NFS", []string{"nfs-server.service"}, []string{"nfsd", "rpc.mountd"}},
	{"postgresql", "PostgreSQL", []string{"postgresql.service"}, []string{"postgres"}},
	{"mariadb", "MariaDB / MySQL", []string{"mariadb.service", "mysql.service"}, []string{"mariadbd", "mysqld"}},
	{"redis", "Redis", []string{"redis-server.service", "redis.service"}, []string{"redis-server"}},
	{"netbird", "NetBird", []string{"netbird.service"}, []string{"netbird"}},
	{"tailscaled", "Tailscale", []string{"tailscaled.service"}, []string{"tailscaled"}},
	{"cron", "Cron", []string{"cron.service", "crond.service"}, []string{"cron", "crond"}},
	{"moenito-updater", "MoeNito Updater", []string{"moenito-updater.service"}, []string{"moenito-updater"}},
}

func collectCommonServices() []ServiceStat {
	running := collectRunningProcNames()
	var out []ServiceStat
	for _, svc := range commonServices {
		active := false
		for _, pn := range svc.procNames {
			if running[pn] {
				active = true
				break
			}
		}
		installed := active || isAnySystemdUnitInstalled(svc.unitFiles)
		if !installed {
			continue
		}
		out = append(out, ServiceStat{
			Name:   svc.name,
			Label:  svc.label,
			Active: active,
		})
	}
	return out
}

func collectRunningProcNames() map[string]bool {
	procDir := hostProcDir()
	res := make(map[string]bool)
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return res
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		if comm := readTrimmed(filepath.Join(procDir, e.Name(), "comm")); comm != "" {
			res[comm] = true
		}
		if cmdRaw, err := os.ReadFile(filepath.Join(procDir, e.Name(), "cmdline")); err == nil && len(cmdRaw) > 0 {
			cmd := string(cmdRaw)
			if strings.Contains(cmd, "moenito-updater") {
				res["moenito-updater"] = true
			}
		}
	}
	return res
}

func isAnySystemdUnitInstalled(units []string) bool {
	roots := []string{
		"/host/root/etc/systemd/system",
		"/host/root/lib/systemd/system",
		"/host/root/usr/lib/systemd/system",
		"/etc/systemd/system",
		"/lib/systemd/system",
		"/usr/lib/systemd/system",
	}
	for _, u := range units {
		for _, r := range roots {
			if fileExists(filepath.Join(r, u)) {
				return true
			}
		}
	}
	return false
}
