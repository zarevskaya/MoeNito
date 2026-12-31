package collector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseProcMdstat(t *testing.T) {
	sample := `Personalities : [raid1] [raid5]
md0 : active raid1 sda1[0] sdb1[1]
      976630464 blocks super 1.2 [2/2] [UU]

md1 : active raid5 sdc1[0] sdd1[1] sde1[2](F)
      1953260928 blocks super 1.2 level 5, 512k chunk, algorithm 2 [3/2] [UU_]
      [=====>...............]  recovery = 27.5% (268435456/976630464) finish=45.2min speed=100000K/sec

unused devices: <none>
`
	arrays := parseProcMdstat(sample)
	if len(arrays) != 2 {
		t.Fatalf("expected 2 RAID arrays, got %d: %+v", len(arrays), arrays)
	}
	if arrays[0].Device != "md0" || arrays[0].State != "active" || arrays[0].DevicesActive != 2 || arrays[0].DevicesTotal != 2 {
		t.Fatalf("unexpected md0: %+v", arrays[0])
	}
	if arrays[1].Device != "md1" || arrays[1].State != "degraded" || arrays[1].DevicesActive != 2 || arrays[1].DevicesTotal != 3 || arrays[1].SyncPct != 27.5 {
		t.Fatalf("unexpected md1: %+v", arrays[1])
	}
}

func TestCollectSysfsGPUs(t *testing.T) {
	tmp := t.TempDir()
	devDir := filepath.Join(tmp, "class", "drm", "card0", "device")
	hwmonDir := filepath.Join(devDir, "hwmon", "hwmon0")
	if err := os.MkdirAll(hwmonDir, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(devDir, "vendor"), []byte("0x1002\n"), 0o644)
	_ = os.WriteFile(filepath.Join(devDir, "product_name"), []byte("AMD Radeon RX 6700 XT\n"), 0o644)
	_ = os.WriteFile(filepath.Join(devDir, "gpu_busy_percent"), []byte("42\n"), 0o644)
	_ = os.WriteFile(filepath.Join(devDir, "mem_info_vram_used"), []byte("2147483648\n"), 0o644)
	_ = os.WriteFile(filepath.Join(devDir, "mem_info_vram_total"), []byte("12884901888\n"), 0o644)
	_ = os.WriteFile(filepath.Join(hwmonDir, "temp1_input"), []byte("63500\n"), 0o644)
	_ = os.WriteFile(filepath.Join(hwmonDir, "power1_average"), []byte("115200000\n"), 0o644)

	gpus := collectSysfsGPUs(tmp)
	if len(gpus) != 1 {
		t.Fatalf("expected 1 GPU, got %d", len(gpus))
	}
	g := gpus[0]
	if g.Vendor != "amd" || g.Name != "AMD Radeon RX 6700 XT" || g.UtilPct != 42 || g.TempC != 63.5 || g.PowerW != 115.2 {
		t.Fatalf("unexpected GPU metrics: %+v", g)
	}
	if g.MemUsedMB != 2048 || g.MemTotalMB != 12288 {
		t.Fatalf("unexpected VRAM: used=%.0f total=%.0f", g.MemUsedMB, g.MemTotalMB)
	}
}
