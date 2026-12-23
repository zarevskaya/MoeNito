package collector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCompareDebianVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0-1", "1.0-1", 0},
		{"1.0-2", "1.0-1", 1},
		{"1.0~rc1", "1.0", -1},
		{"1:1.0", "2.0", 1},
		{"3.0.15-1~deb12u1", "3.0.14-1~deb12u2", 1},
	}
	for _, tc := range cases {
		if got := CompareDebianVersion(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareDebianVersion(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckAptLists(t *testing.T) {
	dir := t.TempDir()
	dpkg := filepath.Join(dir, "status")
	lists := filepath.Join(dir, "lists")
	_ = os.MkdirAll(lists, 0o755)

	_ = os.WriteFile(dpkg, []byte("Package: openssl\nStatus: install ok installed\nVersion: 3.0.11-1~deb12u2\n\nPackage: curl\nStatus: install ok installed\nVersion: 7.88.1-10+deb12u8\n\n"), 0o644)
	_ = os.WriteFile(filepath.Join(lists, "deb.debian.org_debian-security_dists_bookworm-security_main_binary-amd64_Packages"),
		[]byte("Package: openssl\nVersion: 3.0.15-1~deb12u1\n\nPackage: curl\nVersion: 7.88.1-10+deb12u8\n\n"), 0o644)

	info := checkAptLists(dpkg, lists, true)
	if info == nil || info.Available != 1 || info.Security != 1 || !info.RebootRequired || len(info.Packages) != 1 || info.Packages[0] != "openssl" {
		t.Fatalf("unexpected os updates info: %+v", info)
	}
}
