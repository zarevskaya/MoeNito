package collector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseProcStatLine(t *testing.T) {
	line := "1234 (my (proc) name) S 1 1234 1234 0 -1 4194304 100 0 0 0 250 150 0 0 20 0 1 0 1000 104857600 4096 18446744073709551615"
	name, ticks, rss, ok := parseProcStatLine(line)
	if !ok {
		t.Fatal("expected parseProcStatLine to succeed")
	}
	if name != "my (proc) name" {
		t.Fatalf("unexpected name: %q", name)
	}
	if ticks != 400 {
		t.Fatalf("expected 400 ticks, got %d", ticks)
	}
	if rss != 4096 {
		t.Fatalf("expected 4096 rss pages, got %d", rss)
	}
}

func TestReadHwmonTemps(t *testing.T) {
	root := t.TempDir()
	h0 := filepath.Join(root, "hwmon0")
	if err := os.MkdirAll(h0, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(h0, "name"), []byte("coretemp\n"), 0o600)
	_ = os.WriteFile(filepath.Join(h0, "temp1_label"), []byte("Package id 0\n"), 0o600)
	_ = os.WriteFile(filepath.Join(h0, "temp1_input"), []byte("52500\n"), 0o600)

	temps := readHwmonTemps(root)
	if len(temps) != 1 {
		t.Fatalf("expected 1 sensor, got %d", len(temps))
	}
	if temps[0].Label != "coretemp · Package id 0" || temps[0].TempC != 52.5 {
		t.Fatalf("unexpected sensor: %+v", temps[0])
	}
}
