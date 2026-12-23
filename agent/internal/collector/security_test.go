package collector

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseProcNetAndClassify(t *testing.T) {
	sampleTCP := `  sl  local_address rem_address   st tx_queue rx_queue tr tm->when retrnsmt   uid  timeout inode
   0: 00000000:0016 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12345 1 00000000 100 0 0 10 0
   1: 0100007F:0CE4 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12346 1 00000000 100 0 0 10 0
   2: 00000000:0947 00000000:0000 0A 00000000:00000000 00:00000000 00000000     0        0 12347 1 00000000 100 0 0 10 0
   3: 00000000:01BB 00000000:0000 01 00000000:00000000 00:00000000 00000000     0        0 12348 1 00000000 100 0 0 10 0
`
	socks := parseProcNet(sampleTCP, "tcp", false, false)
	if len(socks) != 3 {
		t.Fatalf("expected 3 LISTEN sockets, got %d: %+v", len(socks), socks)
	}
	if socks[0].port != 22 || socks[0].bind != "0.0.0.0" {
		t.Fatalf("unexpected socket 0: %+v", socks[0])
	}
	if socks[1].port != 3300 || socks[1].bind != "127.0.0.1" {
		t.Fatalf("unexpected socket 1: %+v", socks[1])
	}
	if socks[2].port != 2375 || socks[2].bind != "0.0.0.0" {
		t.Fatalf("unexpected socket 2: %+v", socks[2])
	}

	// Docker API 2375 exposé => danger ; en loopback => safe
	pDanger := classifyPort(2375, "tcp", "0.0.0.0", true)
	if pDanger.Risk != "danger" || !pDanger.Exposed {
		t.Fatalf("expected 2375 exposed to be danger, got %+v", pDanger)
	}
	pLocal := classifyPort(2375, "tcp", "127.0.0.1", false)
	if pLocal.Risk != "safe" || pLocal.Exposed {
		t.Fatalf("expected 2375 loopback to be safe, got %+v", pLocal)
	}

	// SSH 22 exposé sans fail2ban => danger ; avec fail2ban => warning
	sshNoF2B := classifyPort(22, "tcp", "0.0.0.0", false)
	if sshNoF2B.Risk != "danger" {
		t.Fatalf("expected SSH without fail2ban to be danger, got %+v", sshNoF2B)
	}
	sshWithF2B := classifyPort(22, "tcp", "0.0.0.0", true)
	if sshWithF2B.Risk != "warning" {
		t.Fatalf("expected SSH with fail2ban to be warning, got %+v", sshWithF2B)
	}
}

func TestParseFail2banJails(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "jail.local")
	content := `
[DEFAULT]
enabled = false

[sshd]
enabled = true

[nginx-http-auth]
enabled = true

[postfix]
enabled = false
`
	if err := os.WriteFile(f, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	jails := parseFail2banJails([]string{f})
	if len(jails) != 2 || jails[0] != "nginx-http-auth" || jails[1] != "sshd" {
		t.Fatalf("unexpected jails: %+v", jails)
	}
}
