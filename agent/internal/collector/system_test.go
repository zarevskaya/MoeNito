package collector

import "testing"

func TestNormalizeMount(t *testing.T) {
	cases := map[string]string{
		"/":                     "/",
		"/host/root":            "/",
		"/host/root/srv/disk1":  "/srv/disk1",
		"/host/srv/disk1":       "/srv/disk1",
		"/host/mnt/backup":      "/mnt/backup",
		"/host/media/usb":       "/media/usb",
		"/srv/dev-disk-by-uuid": "/srv/dev-disk-by-uuid",
	}
	for in, want := range cases {
		if got := normalizeMount(in); got != want {
			t.Errorf("normalizeMount(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestShouldSkipFS(t *testing.T) {
	if !shouldSkipFS("tmpfs", "/run") {
		t.Error("expected tmpfs /run to be skipped")
	}
	if !shouldSkipFS("overlay", "/") {
		t.Error("expected overlay / to be skipped")
	}
	if !shouldSkipFS("ext4", "/var/lib/docker/overlay2") {
		t.Error("expected /var/lib/docker to be skipped")
	}
	if shouldSkipFS("ext4", "/") {
		t.Error("expected ext4 / not to be skipped")
	}
	if shouldSkipFS("ext4", "/srv/dev-disk-by-uuid-123") {
		t.Error("expected ext4 /srv/... not to be skipped")
	}
	if shouldSkipFS("fuse.mergerfs", "/srv/mergerfs/data") {
		t.Error("expected mergerfs not to be skipped")
	}
}
