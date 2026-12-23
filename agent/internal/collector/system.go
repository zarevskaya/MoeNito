package collector

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/shirou/gopsutil/v4/cpu"
	"github.com/shirou/gopsutil/v4/disk"
	"github.com/shirou/gopsutil/v4/host"
	"github.com/shirou/gopsutil/v4/load"
	"github.com/shirou/gopsutil/v4/mem"
	gnet "github.com/shirou/gopsutil/v4/net"

	"moenito/shared/model"
)

type HostMeta struct {
	Hostname string
	OS       string
	Arch     string
	Kernel   string
	CPUCores int
	MemTotal uint64
}

type SystemCollector struct {
	mu          sync.Mutex
	lastSample  time.Time
	lastNetRx   uint64
	lastNetTx   uint64
	lastDiskRd  uint64
	lastDiskWr  uint64
	initialized bool
}

func NewSystemCollector() *SystemCollector {
	return &SystemCollector{}
}

func (s *SystemCollector) HostInfo(ctx context.Context, fallbackHostname string) HostMeta {
	info, _ := host.InfoWithContext(ctx)
	vm, _ := mem.VirtualMemoryWithContext(ctx)
	cores, _ := cpu.CountsWithContext(ctx, true)
	if cores <= 0 {
		cores = runtime.NumCPU()
	}

	m := HostMeta{
		Hostname: fallbackHostname,
		OS:       runtime.GOOS,
		Arch:     runtime.GOARCH,
		CPUCores: cores,
	}
	if info != nil {
		if m.Hostname == "" && info.Hostname != "" {
			m.Hostname = info.Hostname
		}
		if info.Platform != "" {
			m.OS = strings.TrimSpace(info.Platform + " " + info.PlatformVersion)
		}
		m.Kernel = info.KernelVersion
	}
	if vm != nil {
		m.MemTotal = vm.Total
	}
	return m
}

func (s *SystemCollector) Collect(ctx context.Context) model.SystemMetrics {
	now := time.Now()
	var out model.SystemMetrics

	if pcts, err := cpu.PercentWithContext(ctx, 0, false); err == nil && len(pcts) > 0 {
		out.CPUPct = pcts[0]
	}

	if vm, err := mem.VirtualMemoryWithContext(ctx); err == nil && vm != nil {
		out.MemUsed = vm.Used
		out.MemTotal = vm.Total
		out.MemPct = vm.UsedPercent
	}
	if sw, err := mem.SwapMemoryWithContext(ctx); err == nil && sw != nil {
		out.SwapUsed = sw.Used
		out.SwapTotal = sw.Total
	}
	if avg, err := load.AvgWithContext(ctx); err == nil && avg != nil {
		out.Load1 = avg.Load1
		out.Load5 = avg.Load5
		out.Load15 = avg.Load15
	}
	if up, err := host.UptimeWithContext(ctx); err == nil {
		out.UptimeSec = up
	}

	// Partitions physiques pertinentes (OS + tous les disques montés via /host/root:ro,rslave)
	seenDev := make(map[string]struct{})
	seenMount := make(map[string]struct{})
	hasHostRoot := isDir("/host/root")
	var maxPct float64

	if parts, err := disk.PartitionsWithContext(ctx, true); err == nil {
		for _, p := range parts {
			if shouldSkipFS(p.Fstype, p.Mountpoint) {
				continue
			}
			displayMount := normalizeMount(p.Mountpoint)
			if p.Device != "" && strings.HasPrefix(p.Device, "/dev/") {
				if _, ok := seenDev[p.Device]; ok {
					continue
				}
			}
			if _, ok := seenMount[displayMount]; ok {
				continue
			}
			statPath := resolveStatPath(p.Mountpoint, hasHostRoot)
			u, err := disk.UsageWithContext(ctx, statPath)
			if err != nil || u == nil || u.Total == 0 {
				continue
			}
			if p.Device != "" && strings.HasPrefix(p.Device, "/dev/") {
				seenDev[p.Device] = struct{}{}
			}
			seenMount[displayMount] = struct{}{}
			fsType := p.Fstype
			if fsType == "" {
				fsType = u.Fstype
			}
			out.Disks = append(out.Disks, model.DiskStat{
				Mount:   displayMount,
				FS:      fsType,
				Total:   u.Total,
				Used:    u.Used,
				UsedPct: u.UsedPercent,
			})
			if u.UsedPercent > maxPct {
				maxPct = u.UsedPercent
			}
		}
	}

	// Garantie de détection du disque OS (/) monté sur /host/root dans Docker
	if _, hasRoot := seenMount["/"]; !hasRoot && hasHostRoot {
		if u, err := disk.UsageWithContext(ctx, "/host/root"); err == nil && u != nil && u.Total > 0 {
			out.Disks = append(out.Disks, model.DiskStat{
				Mount:   "/",
				FS:      u.Fstype,
				Total:   u.Total,
				Used:    u.Used,
				UsedPct: u.UsedPercent,
			})
			if u.UsedPercent > maxPct {
				maxPct = u.UsedPercent
			}
		}
	}

	sort.Slice(out.Disks, func(i, j int) bool {
		if out.Disks[i].Mount == "/" {
			return true
		}
		if out.Disks[j].Mount == "/" {
			return false
		}
		return out.Disks[i].Mount < out.Disks[j].Mount
	})
	out.DiskUsedPct = maxPct

	// Débits réseau & I/O disques calculés par delta depuis le dernier échantillon
	var netRx, netTx uint64
	if counters, err := gnet.IOCountersWithContext(ctx, true); err == nil {
		for _, c := range counters {
			if c.Name == "lo" || strings.HasPrefix(c.Name, "veth") || strings.HasPrefix(c.Name, "br-") || strings.HasPrefix(c.Name, "docker") {
				continue
			}
			netRx += c.BytesRecv
			netTx += c.BytesSent
		}
	}
	var diskRd, diskWr uint64
	if ioMap, err := disk.IOCountersWithContext(ctx); err == nil {
		for name, c := range ioMap {
			if strings.HasPrefix(name, "loop") || strings.HasPrefix(name, "ram") {
				continue
			}
			diskRd += c.ReadBytes
			diskWr += c.WriteBytes
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.initialized {
		dt := now.Sub(s.lastSample).Seconds()
		if dt > 0.1 {
			if netRx >= s.lastNetRx {
				out.NetRxBps = float64(netRx-s.lastNetRx) / dt
			}
			if netTx >= s.lastNetTx {
				out.NetTxBps = float64(netTx-s.lastNetTx) / dt
			}
			if diskRd >= s.lastDiskRd {
				out.DiskReadBps = float64(diskRd-s.lastDiskRd) / dt
			}
			if diskWr >= s.lastDiskWr {
				out.DiskWriteBps = float64(diskWr-s.lastDiskWr) / dt
			}
		}
	}
	s.lastSample = now
	s.lastNetRx = netRx
	s.lastNetTx = netTx
	s.lastDiskRd = diskRd
	s.lastDiskWr = diskWr
	s.initialized = true

	return out
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// resolveStatPath traduit un point de montage hôte (ex. "/" ou "/srv/disk1")
// vers le chemin réellement accessible dans le conteneur ("/host/root" ou "/host/root/srv/disk1").
func resolveStatPath(mount string, hasHostRoot bool) string {
	if !hasHostRoot || strings.HasPrefix(mount, "/host/") || mount == "/host" {
		return mount
	}
	candidate := filepath.Join("/host/root", mount)
	if isDir(candidate) {
		return candidate
	}
	// Compatibilité avec l'ancien montage dédié /host/srv, /host/mnt, /host/media
	legacy := filepath.Join("/host", mount)
	if isDir(legacy) {
		return legacy
	}
	return mount
}

func normalizeMount(mount string) string {
	if mount == "/host/root" {
		return "/"
	}
	if strings.HasPrefix(mount, "/host/root/") {
		return strings.TrimPrefix(mount, "/host/root")
	}
	for _, pfx := range []string{"/host/srv", "/host/mnt", "/host/media"} {
		if mount == pfx || strings.HasPrefix(mount, pfx+"/") {
			return strings.TrimPrefix(mount, "/host")
		}
	}
	return mount
}

func shouldSkipFS(fsType, mount string) bool {
	switch strings.ToLower(fsType) {
	case "tmpfs", "devtmpfs", "proc", "sysfs", "cgroup", "cgroup2", "overlay", "squashfs",
		"autofs", "mqueue", "hugetlbfs", "debugfs", "tracefs", "fusectl", "configfs", "pstore",
		"nsfs", "ramfs", "rpc_pipefs", "devpts", "securityfs", "efivarfs", "binfmt_misc",
		"fuse.lxcfs", "bpf", "selinuxfs":
		return true
	}
	for _, pfx := range []string{
		"/proc", "/sys", "/dev", "/run", "/etc",
		"/var/lib/docker", "/var/lib/containerd", "/var/lib/kubelet", "/snap",
		"/host/proc", "/host/sys", "/host/var",
	} {
		if mount == pfx || strings.HasPrefix(mount, pfx+"/") {
			return true
		}
	}
	return false
}
