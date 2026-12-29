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

func TestParseUFWRulesAndMatch(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "user.rules")
	content := `
### RULES ###

### tuple ### limit tcp 22 0.0.0.0/0 any 0.0.0.0/0 in
-A ufw-user-input -p tcp --dport 22 -m conntrack --ctstate NEW -m recent --set

### tuple ### allow tcp 80 0.0.0.0/0 any 0.0.0.0/0 in
-A ufw-user-input -p tcp --dport 80 -j ACCEPT

### tuple ### allow tcp 8000:8010 0.0.0.0/0 any 192.168.1.0/24 in
### tuple ### deny tcp 3306 0.0.0.0/0 any 0.0.0.0/0 in
### tuple ### allow tcp 443 0.0.0.0/0 any 0.0.0.0/0 out
`
	if err := os.WriteFile(f, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	rules := parseUFWRulesFile(f)
	if len(rules) != 4 {
		t.Fatalf("expected 4 inbound rules, got %d: %+v", len(rules), rules)
	}
	fw := FirewallInfo{
		Detected:     true,
		Active:       true,
		Backend:      "ufw",
		DefaultInput: "deny",
		Rules:        rules,
	}
	if got := matchPortFirewall(OpenPort{Port: 22, Proto: "tcp", Exposed: true}, fw); got != "allowed" {
		t.Fatalf("expected 22 allowed, got %s", got)
	}
	if got := matchPortFirewall(OpenPort{Port: 8005, Proto: "tcp", Exposed: true}, fw); got != "allowed" {
		t.Fatalf("expected 8005 allowed by range, got %s", got)
	}
	if got := matchPortFirewall(OpenPort{Port: 3306, Proto: "tcp", Exposed: true}, fw); got != "blocked" {
		t.Fatalf("expected 3306 blocked, got %s", got)
	}
	if got := matchPortFirewall(OpenPort{Port: 9999, Proto: "tcp", Exposed: true}, fw); got != "blocked" {
		t.Fatalf("expected 9999 blocked by default deny, got %s", got)
	}
	if got := matchPortFirewall(OpenPort{Port: 5432, Proto: "tcp", Exposed: false}, fw); got != "local" {
		t.Fatalf("expected loopback port to be local, got %s", got)
	}
}

func TestParseNftablesAndIPTables(t *testing.T) {
	dir := t.TempDir()
	nftFile := filepath.Join(dir, "nftables.conf")
	nftContent := `
table inet filter {
  chain input {
    type filter hook input priority 0; policy drop;
    tcp dport { 22, 80, 443 } accept
    udp dport 51820 accept
  }
}
`
	if err := os.WriteFile(nftFile, []byte(nftContent), 0o600); err != nil {
		t.Fatal(err)
	}
	pol, rules := parseNftablesFile(nftFile)
	if pol != "deny" || len(rules) != 4 {
		t.Fatalf("unexpected nftables parse: pol=%s rules=%+v", pol, rules)
	}

	iptFile := filepath.Join(dir, "rules.v4")
	iptContent := `
*filter
:INPUT DROP [0:0]
:FORWARD DROP [0:0]
:OUTPUT ACCEPT [0:0]
-A INPUT -s 192.168.1.0/24 -p tcp --dport 22 -j ACCEPT
-A INPUT -i eth0 -s 10.0.0.0/8 -p tcp --dport 8080 -j ACCEPT
-A INPUT -i wg0 -p udp --dport 53 -j DROP
-A INPUT -p tcp --dport 443 -j ACCEPT
COMMIT
*nat
:PREROUTING ACCEPT [0:0]
:INPUT ACCEPT [0:0]
:OUTPUT ACCEPT [0:0]
:POSTROUTING ACCEPT [0:0]
-A INPUT -p tcp --dport 9999 -j ACCEPT
COMMIT
*mangle
:INPUT ACCEPT [0:0]
COMMIT
`
	if err := os.WriteFile(iptFile, []byte(iptContent), 0o600); err != nil {
		t.Fatal(err)
	}
	ipol, irules := parseIPTablesFile(iptFile)
	if ipol != "deny" || len(irules) != 4 {
		t.Fatalf("unexpected iptables parse: pol=%s rules=%+v", ipol, irules)
	}
	if irules[0].Source != "192.168.1.0/24" {
		t.Fatalf("expected source 192.168.1.0/24, got %q", irules[0].Source)
	}
	if irules[1].Source != "10.0.0.0/8 (eth0)" {
		t.Fatalf("expected source 10.0.0.0/8 (eth0), got %q", irules[1].Source)
	}
	if irules[2].Source != "wg0" {
		t.Fatalf("expected source wg0, got %q", irules[2].Source)
	}
	if irules[3].Source != "Anywhere" {
		t.Fatalf("expected source Anywhere, got %q", irules[3].Source)
	}
}
