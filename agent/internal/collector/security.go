package collector

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Fail2banInfo struct {
	Installed bool     `json:"installed"`
	Active    bool     `json:"active"`
	Status    string   `json:"status"` // "active" | "inactive" | "not_installed"
	Jails     []string `json:"jails,omitempty"`
}

type OpenPort struct {
	Port          int    `json:"port"`
	Proto         string `json:"proto"`                    // "tcp" | "udp"
	Bind          string `json:"bind"`                     // "0.0.0.0" | "::" | "127.0.0.1" | ...
	Exposed       bool   `json:"exposed"`                  // true si non-loopback
	Service       string `json:"service"`                  // ex. "SSH", "HTTP", "PostgreSQL"
	Description   string `json:"description"`              // ex. "Accès shell distant"
	Risk          string `json:"risk"`                     // "safe" | "warning" | "danger"
	Reason        string `json:"reason"`                   // explication du niveau de risque
	FirewallState string `json:"firewall_state,omitempty"` // "allowed" | "blocked" | "no_firewall" | "local"
}

type SecurityInfo struct {
	Fail2ban     Fail2banInfo `json:"fail2ban"`
	Firewall     FirewallInfo `json:"firewall"`
	Ports        []OpenPort   `json:"ports"`
	DangerCount  int          `json:"danger_count"`
	WarningCount int          `json:"warning_count"`
	ExposedCount int          `json:"exposed_count"`
	CheckedAt    int64        `json:"checked_at"`
}

// SecurityCollector détecte Fail2ban et les ports en écoute de l'hôte en lecture seule
// via /host/proc et /host/root (aucun privilège supplémentaire requis). Cache 60 secondes.
type SecurityCollector struct {
	mu       sync.Mutex
	cached   *SecurityInfo
	cachedAt time.Time
	ttl      time.Duration
}

func NewSecurityCollector() *SecurityCollector {
	return &SecurityCollector{ttl: 60 * time.Second}
}

func (c *SecurityCollector) Name() string { return "security" }

func (c *SecurityCollector) InvalidateCache() {
	c.mu.Lock()
	c.cached = nil
	c.cachedAt = time.Time{}
	c.mu.Unlock()
}

func (c *SecurityCollector) Collect(_ context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	if c.cached != nil && time.Since(c.cachedAt) < c.ttl {
		out := c.cached
		c.mu.Unlock()
		return json.Marshal(out)
	}
	c.mu.Unlock()

	info := collectSecurityInfo()

	c.mu.Lock()
	c.cached = info
	c.cachedAt = time.Now()
	c.mu.Unlock()
	return json.Marshal(info)
}

func collectSecurityInfo() *SecurityInfo {
	f2b := detectFail2ban()
	fw := detectFirewall()
	ports := detectOpenPorts(f2b.Active)

	var danger, warn, exposed int
	for i := range ports {
		ports[i].FirewallState = matchPortFirewall(ports[i], fw)
		if ports[i].Exposed {
			exposed++
		}
		switch ports[i].Risk {
		case "danger":
			danger++
		case "warning":
			warn++
		}
	}

	return &SecurityInfo{
		Fail2ban:     f2b,
		Firewall:     fw,
		Ports:        ports,
		DangerCount:  danger,
		WarningCount: warn,
		ExposedCount: exposed,
		CheckedAt:    time.Now().Unix(),
	}
}

// --- Détection Fail2ban ---

func detectFail2ban() Fail2banInfo {
	installed := fileExists("/host/root/usr/bin/fail2ban-server") ||
		fileExists("/host/root/usr/sbin/fail2ban-server") ||
		fileExists("/host/root/etc/fail2ban/jail.conf") ||
		fileExists("/usr/bin/fail2ban-server") ||
		fileExists("/etc/fail2ban/jail.conf")

	active := isProcessRunning("fail2ban-server") ||
		fileExists("/host/root/var/run/fail2ban/fail2ban.sock") ||
		fileExists("/host/root/run/fail2ban/fail2ban.sock") ||
		fileExists("/var/run/fail2ban/fail2ban.sock") ||
		fileExists("/run/fail2ban/fail2ban.sock")

	if active {
		installed = true
	}

	status := "not_installed"
	if active {
		status = "active"
	} else if installed {
		status = "inactive"
	}

	var jails []string
	if installed {
		jails = detectEnabledFail2banJails()
	}

	return Fail2banInfo{
		Installed: installed,
		Active:    active,
		Status:    status,
		Jails:     jails,
	}
}

func hostProcDir() string {
	if env := strings.TrimSpace(os.Getenv("HOST_PROC")); env != "" && isDir(env) {
		return env
	}
	if isDir("/host/proc") {
		return "/host/proc"
	}
	return "/proc"
}

func isProcessRunning(name string) bool {
	procDir := hostProcDir()
	entries, err := os.ReadDir(procDir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		if raw, err := os.ReadFile(filepath.Join(procDir, e.Name(), "comm")); err == nil {
			if strings.TrimSpace(string(raw)) == name {
				return true
			}
		}
		if raw, err := os.ReadFile(filepath.Join(procDir, e.Name(), "cmdline")); err == nil {
			if strings.Contains(string(raw), name) {
				return true
			}
		}
	}
	return false
}

func detectEnabledFail2banJails() []string {
	baseDir := firstExistingDir("/host/root/etc/fail2ban", "/etc/fail2ban")
	if baseDir == "" {
		return nil
	}
	files := []string{filepath.Join(baseDir, "jail.local")}
	if entries, err := os.ReadDir(filepath.Join(baseDir, "jail.d")); err == nil {
		for _, e := range entries {
			if !e.IsDir() && (strings.HasSuffix(e.Name(), ".conf") || strings.HasSuffix(e.Name(), ".local")) {
				files = append(files, filepath.Join(baseDir, "jail.d", e.Name()))
			}
		}
	}
	return parseFail2banJails(files)
}

func parseFail2banJails(files []string) []string {
	enabled := make(map[string]bool)
	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		section := ""
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
				continue
			}
			if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
				section = strings.TrimSpace(line[1 : len(line)-1])
				continue
			}
			if section == "" || strings.EqualFold(section, "DEFAULT") || strings.EqualFold(section, "INCLUDES") {
				continue
			}
			if idx := strings.IndexByte(line, '='); idx > 0 {
				k := strings.ToLower(strings.TrimSpace(line[:idx]))
				v := strings.ToLower(strings.TrimSpace(line[idx+1:]))
				if k == "enabled" {
					enabled[section] = (v == "true" || v == "yes" || v == "1")
				}
			}
		}
		_ = f.Close()
	}
	var out []string
	for name, on := range enabled {
		if on {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// --- Détection des ports ouverts (hôte via /host/proc/1/net/*) ---

type rawSocket struct {
	proto string
	bind  string
	port  int
}

func detectOpenPorts(fail2banActive bool) []OpenPort {
	procDir := hostProcDir()
	netDir := filepath.Join(procDir, "1", "net")
	if !isDir(netDir) {
		netDir = filepath.Join(procDir, "net")
	}

	sources := []struct {
		file  string
		proto string
		ipv6  bool
		isUDP bool
	}{
		{"tcp", "tcp", false, false},
		{"tcp6", "tcp", true, false},
		{"udp", "udp", false, true},
		{"udp6", "udp", true, true},
	}

	type portKey struct {
		proto string
		port  int
	}
	bestByKey := make(map[portKey]rawSocket)

	for _, src := range sources {
		raw, err := os.ReadFile(filepath.Join(netDir, src.file))
		if err != nil {
			continue
		}
		for _, sock := range parseProcNet(string(raw), src.proto, src.ipv6, src.isUDP) {
			k := portKey{proto: sock.proto, port: sock.port}
			prev, exists := bestByKey[k]
			// Préfère l'adresse exposée si le port écoute à la fois en IPv4/IPv6 ou 0.0.0.0 + loopback
			if !exists || (!isExposedBind(prev.bind) && isExposedBind(sock.bind)) {
				bestByKey[k] = sock
			}
		}
	}

	out := make([]OpenPort, 0, len(bestByKey))
	for _, s := range bestByKey {
		out = append(out, classifyPort(s.port, s.proto, s.bind, fail2banActive))
	}

	riskRank := func(r string) int {
		switch r {
		case "danger":
			return 0
		case "warning":
			return 1
		default:
			return 2
		}
	}
	sort.Slice(out, func(i, j int) bool {
		ri, rj := riskRank(out[i].Risk), riskRank(out[j].Risk)
		if ri != rj {
			return ri < rj
		}
		if out[i].Exposed != out[j].Exposed {
			return out[i].Exposed
		}
		if out[i].Port != out[j].Port {
			return out[i].Port < out[j].Port
		}
		return out[i].Proto < out[j].Proto
	})

	if len(out) > 80 {
		out = out[:80]
	}
	return out
}

func parseProcNet(content, proto string, ipv6, isUDP bool) []rawSocket {
	var out []rawSocket
	sc := bufio.NewScanner(strings.NewReader(content))
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(sc.Text())
		if len(fields) < 4 {
			continue
		}
		state := fields[3]
		// TCP LISTEN = 0A ; UDP listening = 07 (on ignore les ports éphémères UDP >= 32768)
		if !isUDP && state != "0A" {
			continue
		}
		if isUDP && state != "07" {
			continue
		}
		parts := strings.Split(fields[1], ":")
		if len(parts) != 2 {
			continue
		}
		port64, err := strconv.ParseInt(parts[1], 16, 32)
		if err != nil || port64 <= 0 || port64 > 65535 {
			continue
		}
		port := int(port64)
		if isUDP && port >= 32768 {
			continue
		}
		bind := decodeProcIP(parts[0], ipv6)
		out = append(out, rawSocket{proto: proto, bind: bind, port: port})
	}
	return out
}

func decodeProcIP(hexIP string, ipv6 bool) string {
	b, err := hex.DecodeString(hexIP)
	if err != nil {
		return hexIP
	}
	if !ipv6 && len(b) == 4 {
		// /proc/net/tcp stocke l'IPv4 en little-endian (4 octets inversés)
		ip := net.IPv4(b[3], b[2], b[1], b[0])
		return ip.String()
	}
	if ipv6 && len(b) == 16 {
		// /proc/net/tcp6 stocke 4 mots uint32 en little-endian
		var ipBytes [16]byte
		for w := 0; w < 4; w++ {
			ipBytes[w*4+0] = b[w*4+3]
			ipBytes[w*4+1] = b[w*4+2]
			ipBytes[w*4+2] = b[w*4+1]
			ipBytes[w*4+3] = b[w*4+0]
		}
		return net.IP(ipBytes[:]).String()
	}
	return hexIP
}

func isExposedBind(bind string) bool {
	if bind == "0.0.0.0" || bind == "::" {
		return true
	}
	ip := net.ParseIP(bind)
	if ip == nil {
		return true
	}
	return !ip.IsLoopback()
}

type knownPort struct {
	service string
	desc    string
	risk    string // risque si exposé hors loopback
	reason  string
}

var knownPorts = map[int]knownPort{
	21:    {"FTP", "Transfert de fichiers non chiffré", "danger", "Identifiants et données transmis en clair — préférez SFTP"},
	22:    {"SSH", "Accès administration distant", "warning", "Port sensible : privilégiez les clés SSH et Fail2ban"},
	23:    {"Telnet", "Terminal distant obsolète", "danger", "Protocole totalement non chiffré — à désactiver immédiatement"},
	25:    {"SMTP", "Serveur d'envoi d'e-mails", "warning", "Risque de relais spam s'il est exposé sur Internet"},
	53:    {"DNS", "Résolution de noms de domaine", "safe", "Service DNS (vérifiez qu'il n'est pas résolveur ouvert sur Internet)"},
	67:    {"DHCP", "Attribution d'adresses IP locales", "safe", "Service réseau local DHCP"},
	80:    {"HTTP", "Serveur web non chiffré", "warning", "Trafic en clair — utilisez une redirection vers HTTPS (443)"},
	111:   {"RPCbind", "Portmapper NFS / RPC", "warning", "À réserver strictement au réseau local"},
	123:   {"NTP", "Synchronisation de l'horloge", "safe", "Service standard de synchronisation horaire"},
	137:   {"NetBIOS", "Découverte réseau Windows", "warning", "À réserver strictement au réseau local"},
	138:   {"NetBIOS", "Datagrammes réseau Windows", "warning", "À réserver strictement au réseau local"},
	139:   {"NetBIOS/SMB", "Partage fichiers Windows", "warning", "Ne jamais exposer sur Internet (LAN uniquement)"},
	443:   {"HTTPS", "Serveur web chiffré TLS", "safe", "Trafic web chiffré standard"},
	445:   {"SMB / Samba", "Partage de fichiers réseau", "warning", "Cible fréquente de ransomwares : LAN uniquement"},
	514:   {"Syslog", "Collecte de journaux système", "warning", "Non chiffré : à limiter au réseau local"},
	631:   {"CUPS", "Serveur d'impression", "warning", "Interface d'impression : à garder sur le LAN"},
	1883:  {"MQTT", "Broker domotique sans TLS", "warning", "Trafic domotique non chiffré (préférez 8883 TLS)"},
	2049:  {"NFS", "Partage de fichiers Linux", "warning", "À restreindre par IP sur le réseau local uniquement"},
	2375:  {"Docker API", "API Docker SANS chiffrement TLS", "danger", "Accès root complet au serveur sans authentification !"},
	2376:  {"Docker API TLS", "API Docker chiffrée TLS", "warning", "Assurez-vous que l'auth par certificat client est active"},
	3000:  {"Web / Grafana", "Interface web / tableau de bord", "warning", "Interface HTTP : placez derrière un reverse proxy HTTPS"},
	3306:  {"MySQL / MariaDB", "Base de données SQL", "danger", "Base de données exposée sur le réseau — liez à 127.0.0.1"},
	3389:  {"RDP", "Bureau à distance Windows", "danger", "Très ciblé par brute-force — utilisez un VPN"},
	5353:  {"mDNS", "Découverte locale Avahi/Bonjour", "safe", "Diffusion multicast locale normale"},
	5432:  {"PostgreSQL", "Base de données SQL", "danger", "Base de données exposée sur le réseau — liez à 127.0.0.1"},
	5900:  {"VNC", "Bureau à distance graphique", "danger", "Souvent faiblement protégé — utilisez un tunnel SSH ou VPN"},
	6379:  {"Redis", "Cache / base clé-valeur", "danger", "Souvent sans authentification — ne jamais exposer hors loopback"},
	8006:  {"Proxmox VE", "Console d'administration hyperviseur", "warning", "Interface critique : accès LAN ou VPN uniquement"},
	8080:  {"HTTP Alt", "Application web / proxy", "warning", "Service HTTP non chiffré : à protéger derrière HTTPS"},
	8090:  {"MoeNito / HTTP", "Interface web de monitoring", "safe", "Interface d'administration locale (HTTPS recommandé si exposé)"},
	8443:  {"HTTPS Alt", "Service web chiffré TLS", "safe", "Trafic web chiffré"},
	9000:  {"Portainer / HTTP", "Interface Docker ou service web", "warning", "Interface d'administration critique : LAN ou HTTPS"},
	9090:  {"Prometheus / Cockpit", "Métriques ou administration", "warning", "Interface sensible : à garder sur le LAN"},
	9200:  {"Elasticsearch", "Moteur de recherche / logs", "danger", "Base de données souvent exposée sans auth — liez à 127.0.0.1"},
	9443:  {"Portainer HTTPS", "Gestion conteneurs TLS", "safe", "Interface chiffrée (restreignez au LAN/VPN)"},
	11211: {"Memcached", "Cache mémoire", "danger", "Aucune authentification + risque d'amplification DDoS"},
	27017: {"MongoDB", "Base de données NoSQL", "danger", "Base exposée sur le réseau — liez à 127.0.0.1"},
	51820: {"WireGuard", "Tunnel VPN chiffré", "safe", "Port VPN chiffré standard"},
}

func classifyPort(port int, proto, bind string, fail2banActive bool) OpenPort {
	exposed := isExposedBind(bind)
	kp, known := knownPorts[port]

	service := kp.service
	desc := kp.desc
	if !known {
		service = fmt.Sprintf("Port %d", port)
		desc = "Service personnalisé ou applicatif"
	}

	if !exposed {
		return OpenPort{
			Port:        port,
			Proto:       proto,
			Bind:        bind,
			Exposed:     false,
			Service:     service,
			Description: desc,
			Risk:        "safe",
			Reason:      "Écoute uniquement en local (loopback)",
		}
	}

	// Cas particulier SSH : si exposé sans Fail2ban actif, on le signale clairement
	if port == 22 && !fail2banActive {
		return OpenPort{
			Port:        port,
			Proto:       proto,
			Bind:        bind,
			Exposed:     true,
			Service:     service,
			Description: desc,
			Risk:        "danger",
			Reason:      "SSH exposé sur le réseau sans Fail2ban actif",
		}
	}

	if known {
		return OpenPort{
			Port:        port,
			Proto:       proto,
			Bind:        bind,
			Exposed:     true,
			Service:     service,
			Description: desc,
			Risk:        kp.risk,
			Reason:      kp.reason,
		}
	}

	return OpenPort{
		Port:        port,
		Proto:       proto,
		Bind:        bind,
		Exposed:     true,
		Service:     service,
		Description: desc,
		Risk:        "warning",
		Reason:      "Port non standard exposé sur le réseau — vérifiez son utilité",
	}
}
