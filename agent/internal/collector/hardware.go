package collector

import (
	"bufio"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type GPUStat struct {
	Name       string  `json:"name"`
	Vendor     string  `json:"vendor"` // nvidia | amd | intel | other
	UtilPct    float64 `json:"util_pct,omitempty"`
	MemUsedMB  float64 `json:"mem_used_mb,omitempty"`
	MemTotalMB float64 `json:"mem_total_mb,omitempty"`
	TempC      float64 `json:"temp_c,omitempty"`
	PowerW     float64 `json:"power_w,omitempty"`
}

type RAIDArray struct {
	Device        string  `json:"device"`
	Level         string  `json:"level"`
	State         string  `json:"state"` // active | degraded | resyncing | inactive
	DevicesActive int     `json:"devices_active"`
	DevicesTotal  int     `json:"devices_total"`
	SyncPct       float64 `json:"sync_pct,omitempty"`
	Details       string  `json:"details,omitempty"`
}

type ZFSPool struct {
	Name       string  `json:"name"`
	State      string  `json:"state"` // ONLINE | DEGRADED | FAULTED | OFFLINE | UNAVAIL
	SizeBytes  uint64  `json:"size_bytes,omitempty"`
	AllocBytes uint64  `json:"alloc_bytes,omitempty"`
	FreeBytes  uint64  `json:"free_bytes,omitempty"`
	UsedPct    float64 `json:"used_pct,omitempty"`
}

type HardwareExtra struct {
	GPUs []GPUStat `json:"gpus,omitempty"`
	ZFS  []ZFSPool `json:"zfs,omitempty"`
}

// collectSysfsGPUs lit les GPU AMD / Intel / NVIDIA exposés dans /host/sys/class/drm en lecture seule.
func collectSysfsGPUs(sysDir string) []GPUStat {
	drmRoot := filepath.Join(sysDir, "class", "drm")
	entries, err := os.ReadDir(drmRoot)
	if err != nil {
		return nil
	}
	var out []GPUStat
	for _, e := range entries {
		name := e.Name()
		if !strings.HasPrefix(name, "card") || strings.Contains(name, "-") {
			continue
		}
		devDir := filepath.Join(drmRoot, name, "device")
		vendorHex := strings.ToLower(readTrimmed(filepath.Join(devDir, "vendor")))
		if vendorHex == "" {
			continue
		}
		vendor := "other"
		switch vendorHex {
		case "0x10de":
			vendor = "nvidia"
		case "0x1002":
			vendor = "amd"
		case "0x8086":
			vendor = "intel"
		default:
			continue // ignore virtual/non-GPU DRM devices (virtio, bochs, simpledrm)
		}

		gpu := GPUStat{
			Vendor: vendor,
			Name:   readGPUName(devDir, vendor, name),
		}

		// Utilisation GPU (AMD amdgpu: gpu_busy_percent)
		if busyRaw := readTrimmed(filepath.Join(devDir, "gpu_busy_percent")); busyRaw != "" {
			if v, err := strconv.ParseFloat(busyRaw, 64); err == nil && v >= 0 && v <= 100 {
				gpu.UtilPct = v
			}
		}

		// VRAM (AMD amdgpu: mem_info_vram_used / mem_info_vram_total en octets)
		if usedRaw := readTrimmed(filepath.Join(devDir, "mem_info_vram_used")); usedRaw != "" {
			if u, err := strconv.ParseUint(usedRaw, 10, 64); err == nil {
				gpu.MemUsedMB = float64(u) / (1024 * 1024)
			}
		}
		if totRaw := readTrimmed(filepath.Join(devDir, "mem_info_vram_total")); totRaw != "" {
			if t, err := strconv.ParseUint(totRaw, 10, 64); err == nil && t > 0 {
				gpu.MemTotalMB = float64(t) / (1024 * 1024)
			}
		}

		// Température & Puissance via hwmon du périphérique GPU
		hwmonEntries, err := os.ReadDir(filepath.Join(devDir, "hwmon"))
		if err == nil {
			for _, h := range hwmonEntries {
				hdir := filepath.Join(devDir, "hwmon", h.Name())
				if gpu.TempC == 0 {
					if tRaw := readTrimmed(filepath.Join(hdir, "temp1_input")); tRaw != "" {
						if milli, err := strconv.ParseFloat(tRaw, 64); err == nil && milli > 0 && milli < 150000 {
							gpu.TempC = float64(int(milli/100+0.5)) / 10.0
						}
					}
				}
				if gpu.PowerW == 0 {
					for _, pf := range []string{"power1_average", "power1_input"} {
						if pRaw := readTrimmed(filepath.Join(hdir, pf)); pRaw != "" {
							if micro, err := strconv.ParseFloat(pRaw, 64); err == nil && micro > 0 {
								gpu.PowerW = float64(int(micro/100000+0.5)) / 10.0
								break
							}
						}
					}
				}
			}
		}
		out = append(out, gpu)
	}
	return out
}

func readGPUName(devDir, vendor, cardName string) string {
	if prod := readTrimmed(filepath.Join(devDir, "product_name")); prod != "" {
		return prod
	}
	devHex := strings.ToLower(readTrimmed(filepath.Join(devDir, "device")))
	switch vendor {
	case "nvidia":
		if devHex != "" {
			return "NVIDIA GPU (" + devHex + ")"
		}
		return "NVIDIA GPU (" + cardName + ")"
	case "amd":
		if devHex != "" {
			return "AMD Radeon (" + devHex + ")"
		}
		return "AMD GPU (" + cardName + ")"
	case "intel":
		if devHex != "" {
			return "Intel Graphics (" + devHex + ")"
		}
		return "Intel GPU (" + cardName + ")"
	default:
		return "GPU (" + cardName + ")"
	}
}

// mergeGPUs fusionne les GPU issus de nvidia-smi (updater) et de sysfs sans doublon.
func mergeGPUs(sysfsGPUs, updaterGPUs []GPUStat) []GPUStat {
	if len(updaterGPUs) == 0 {
		return sysfsGPUs
	}
	hasNvidiaUpdater := false
	for _, g := range updaterGPUs {
		if g.Vendor == "nvidia" {
			hasNvidiaUpdater = true
			break
		}
	}
	out := make([]GPUStat, 0, len(updaterGPUs)+len(sysfsGPUs))
	out = append(out, updaterGPUs...)
	for _, g := range sysfsGPUs {
		if hasNvidiaUpdater && g.Vendor == "nvidia" {
			continue // remplacé par les métriques complètes nvidia-smi
		}
		out = append(out, g)
	}
	return out
}

// --- RAID logiciel Linux (/proc/mdstat) ---

var (
	mdHeaderRe = regexp.MustCompile(`^(md\d+)\s*:\s*(\S+)\s+(\S+)`)
	mdRatioRe  = regexp.MustCompile(`\[(\d+)/(\d+)\]\s+\[([U_]+)\]`)
	mdSyncRe   = regexp.MustCompile(`(recovery|resync|reshape)\s*=\s*([0-9.]+)%`)
)

func collectRAIDArrays() []RAIDArray {
	p := firstExisting("/host/proc/mdstat", "/proc/mdstat")
	if p == "" {
		return nil
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return parseProcMdstat(string(raw))
}

func parseProcMdstat(content string) []RAIDArray {
	var arrays []RAIDArray
	var cur *RAIDArray
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "Personalities") || strings.HasPrefix(line, "unused devices") {
			if cur != nil {
				arrays = append(arrays, *cur)
				cur = nil
			}
			continue
		}
		if m := mdHeaderRe.FindStringSubmatch(line); m != nil {
			if cur != nil {
				arrays = append(arrays, *cur)
			}
			state := "active"
			if strings.EqualFold(m[2], "inactive") {
				state = "inactive"
			}
			level := m[3]
			if strings.HasPrefix(level, "(") {
				level = "unknown"
			}
			cur = &RAIDArray{
				Device: m[1],
				Level:  level,
				State:  state,
			}
			continue
		}
		if cur == nil {
			continue
		}
		if m := mdRatioRe.FindStringSubmatch(line); m != nil {
			tot, _ := strconv.Atoi(m[1])
			act, _ := strconv.Atoi(m[2])
			cur.DevicesTotal = tot
			cur.DevicesActive = act
			cur.Details = "[" + m[3] + "]"
			if act < tot || strings.Contains(m[3], "_") {
				cur.State = "degraded"
			}
		}
		if m := mdSyncRe.FindStringSubmatch(line); m != nil {
			if pct, err := strconv.ParseFloat(m[2], 64); err == nil {
				cur.SyncPct = pct
				if cur.State == "active" {
					cur.State = "resyncing"
				}
			}
		}
	}
	if cur != nil {
		arrays = append(arrays, *cur)
	}
	sort.Slice(arrays, func(i, j int) bool { return arrays[i].Device < arrays[j].Device })
	return arrays
}

// --- ZFS (lecture seule /proc/spl/kstat/zfs/*/state + enrichissement updater) ---

func collectProcZFSPools() []ZFSPool {
	zfsRoot := firstExistingDir("/host/proc/spl/kstat/zfs", "/proc/spl/kstat/zfs")
	if zfsRoot == "" {
		return nil
	}
	entries, err := os.ReadDir(zfsRoot)
	if err != nil {
		return nil
	}
	var out []ZFSPool
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		stateRaw := readTrimmed(filepath.Join(zfsRoot, e.Name(), "state"))
		if stateRaw == "" {
			continue
		}
		out = append(out, ZFSPool{
			Name:  e.Name(),
			State: strings.ToUpper(stateRaw),
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}
