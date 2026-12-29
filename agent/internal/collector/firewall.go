package collector

import (
	"bufio"
	"encoding/xml"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type FirewallRule struct {
	Action  string `json:"action"`           // "allow" | "deny" | "reject" | "limit"
	Port    string `json:"port"`             // ex. "22", "80", "8000:8010"
	Proto   string `json:"proto"`            // "tcp" | "udp" | "any"
	Source  string `json:"source,omitempty"` // ex. "Anywhere", "192.168.1.0/24"
	Comment string `json:"comment,omitempty"`
}

type FirewallInfo struct {
	Detected      bool           `json:"detected"`
	Active        bool           `json:"active"`
	Backend       string         `json:"backend"`        // "ufw" | "firewalld" | "nftables" | "iptables" | "none"
	Status        string         `json:"status"`         // "active" | "inactive" | "not_installed"
	DefaultInput  string         `json:"default_input"`  // "deny" | "drop" | "reject" | "allow" | "unknown"
	DefaultOutput string         `json:"default_output"` // "allow" | "deny" | "unknown"
	Rules         []FirewallRule `json:"rules,omitempty"`
}

func hostPath(rel string) string {
	p := filepath.Join("/host/root", rel)
	if _, err := os.Stat(p); err == nil {
		return p
	}
	return rel
}

func detectFirewall() FirewallInfo {
	// 1. UFW (Ubuntu / Debian)
	if fw, ok := detectUFW(); ok {
		return fw
	}
	// 2. firewalld (Debian / RHEL / Fedora)
	if fw, ok := detectFirewalld(); ok {
		return fw
	}
	// 3. nftables
	if fw, ok := detectNftables(); ok {
		return fw
	}
	// 4. iptables-persistent / netfilter-persistent
	if fw, ok := detectIPTables(); ok {
		return fw
	}
	return FirewallInfo{
		Detected:      false,
		Active:        false,
		Backend:       "none",
		Status:        "not_installed",
		DefaultInput:  "unknown",
		DefaultOutput: "unknown",
	}
}

// --- UFW ---

func detectUFW() (FirewallInfo, bool) {
	confPath := hostPath("/etc/ufw/ufw.conf")
	binInstalled := fileExists("/host/root/usr/sbin/ufw") || fileExists("/usr/sbin/ufw") || fileExists(confPath)
	if !binInstalled {
		return FirewallInfo{}, false
	}

	active := parseKeyValueFlag(confPath, "ENABLED", "yes")
	defIn, defOut := parseUFWDefaults(hostPath("/etc/default/ufw"))

	var rules []FirewallRule
	seen := make(map[string]struct{})
	for _, rel := range []string{"/etc/ufw/user.rules", "/etc/ufw/user6.rules"} {
		for _, r := range parseUFWRulesFile(hostPath(rel)) {
			key := r.Action + "|" + r.Proto + "|" + r.Port + "|" + r.Source
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			rules = append(rules, r)
		}
	}
	sortFirewallRules(rules)

	status := "inactive"
	if active {
		status = "active"
	}
	return FirewallInfo{
		Detected:      true,
		Active:        active,
		Backend:       "ufw",
		Status:        status,
		DefaultInput:  defIn,
		DefaultOutput: defOut,
		Rules:         rules,
	}, true
}

func parseKeyValueFlag(path, key, expected string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexByte(line, '='); idx > 0 {
			k := strings.TrimSpace(line[:idx])
			v := strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`)
			if strings.EqualFold(k, key) {
				return strings.EqualFold(v, expected)
			}
		}
	}
	return false
}

func parseUFWDefaults(path string) (string, string) {
	defIn, defOut := "deny", "allow"
	f, err := os.Open(path)
	if err != nil {
		return defIn, defOut
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:idx])
		v := strings.ToLower(strings.Trim(strings.TrimSpace(line[idx+1:]), `"'`))
		switch k {
		case "DEFAULT_INPUT_POLICY":
			switch v {
			case "accept", "allow":
				defIn = "allow"
			case "reject":
				defIn = "reject"
			default:
				defIn = "deny"
			}
		case "DEFAULT_OUTPUT_POLICY":
			switch v {
			case "drop", "deny", "reject":
				defOut = "deny"
			default:
				defOut = "allow"
			}
		}
	}
	return defIn, defOut
}

// parseUFWRulesFile lit les marqueurs officiels UFW :
// ### tuple ### allow tcp 22 0.0.0.0/0 any 0.0.0.0/0 in
func parseUFWRulesFile(path string) []FirewallRule {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []FirewallRule
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "### tuple ### ") {
			continue
		}
		rest := strings.TrimPrefix(line, "### tuple ### ")
		fields := strings.Fields(rest)
		// Format: action proto dport dst sport src direction [comment=...]
		if len(fields) < 7 {
			continue
		}
		direction := strings.ToLower(fields[6])
		if direction != "in" {
			continue
		}
		action := strings.ToLower(fields[0])
		if action != "allow" && action != "deny" && action != "reject" && action != "limit" {
			continue
		}
		proto := strings.ToLower(fields[1])
		if proto != "tcp" && proto != "udp" {
			proto = "any"
		}
		port := fields[2]
		if port == "any" {
			port = "*"
		}
		src := fields[5]
		if src == "0.0.0.0/0" || src == "::/0" {
			src = "Anywhere"
		}
		out = append(out, FirewallRule{
			Action: action,
			Port:   port,
			Proto:  proto,
			Source: src,
		})
	}
	return out
}

// --- firewalld ---

var firewalldServicePorts = map[string]struct {
	port  string
	proto string
}{
	"ssh":        {"22", "tcp"},
	"http":       {"80", "tcp"},
	"https":      {"443", "tcp"},
	"dns":        {"53", "any"},
	"dhcpv6-client": {"546", "udp"},
	"cockpit":    {"9090", "tcp"},
	"samba":      {"445", "tcp"},
	"nfs":        {"2049", "tcp"},
	"mysql":      {"3306", "tcp"},
	"postgresql": {"5432", "tcp"},
	"redis":      {"6379", "tcp"},
	"wireguard":  {"51820", "udp"},
	"openvpn":    {"1194", "udp"},
}

type firewalldZoneXML struct {
	Target   string `xml:"target,attr"`
	Services []struct {
		Name string `xml:"name,attr"`
	} `xml:"service"`
	Ports []struct {
		Port     string `xml:"port,attr"`
		Protocol string `xml:"protocol,attr"`
	} `xml:"port"`
}

func detectFirewalld() (FirewallInfo, bool) {
	confPath := hostPath("/etc/firewalld/firewalld.conf")
	installed := fileExists("/host/root/usr/bin/firewall-cmd") || fileExists("/usr/bin/firewall-cmd") || fileExists(confPath)
	if !installed {
		return FirewallInfo{}, false
	}
	active := isProcessRunning("firewalld")
	zone := "public"
	if f, err := os.Open(confPath); err == nil {
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if strings.HasPrefix(line, "DefaultZone=") {
				if z := strings.TrimSpace(strings.TrimPrefix(line, "DefaultZone=")); z != "" {
					zone = z
				}
			}
		}
		_ = f.Close()
	}

	rules := parseFirewalldZone(hostPath(filepath.Join("/etc/firewalld/zones", zone+".xml")))
	sortFirewallRules(rules)

	status := "inactive"
	if active {
		status = "active"
	}
	return FirewallInfo{
		Detected:      true,
		Active:        active,
		Backend:       "firewalld",
		Status:        status,
		DefaultInput:  "deny",
		DefaultOutput: "allow",
		Rules:         rules,
	}, true
}

func parseFirewalldZone(path string) []FirewallRule {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var z firewalldZoneXML
	if err := xml.Unmarshal(raw, &z); err != nil {
		return nil
	}
	var out []FirewallRule
	for _, s := range z.Services {
		if info, ok := firewalldServicePorts[strings.ToLower(s.Name)]; ok {
			out = append(out, FirewallRule{
				Action:  "allow",
				Port:    info.port,
				Proto:   info.proto,
				Source:  "Anywhere",
				Comment: s.Name,
			})
		}
	}
	for _, p := range z.Ports {
		proto := strings.ToLower(p.Protocol)
		if proto != "tcp" && proto != "udp" {
			proto = "any"
		}
		out = append(out, FirewallRule{
			Action: "allow",
			Port:   strings.ReplaceAll(p.Port, "-", ":"),
			Proto:  proto,
			Source: "Anywhere",
		})
	}
	return out
}

// --- nftables ---

var (
	reNftPort   = regexp.MustCompile(`(?i)\b(tcp|udp)\s+dport\s+\{?\s*([0-9,\s:-]+)\s*\}?.*\b(accept|drop|reject)\b`)
	reNftPolicy = regexp.MustCompile(`(?i)hook\s+input\b.*policy\s+(accept|drop)`)
)

func detectNftables() (FirewallInfo, bool) {
	confPath := hostPath("/etc/nftables.conf")
	enabled := fileExists("/host/root/etc/systemd/system/sysinit.target.wants/nftables.service") ||
		fileExists("/host/root/etc/systemd/system/multi-user.target.wants/nftables.service") ||
		fileExists("/etc/systemd/system/sysinit.target.wants/nftables.service") ||
		fileExists("/etc/systemd/system/multi-user.target.wants/nftables.service")

	if !enabled {
		return FirewallInfo{}, false
	}

	defIn, rules := parseNftablesFile(confPath)
	sortFirewallRules(rules)

	return FirewallInfo{
		Detected:      true,
		Active:        true,
		Backend:       "nftables",
		Status:        "active",
		DefaultInput:  defIn,
		DefaultOutput: "allow",
		Rules:         rules,
	}, true
}

func parseNftablesFile(path string) (string, []FirewallRule) {
	defIn := "unknown"
	f, err := os.Open(path)
	if err != nil {
		return defIn, nil
	}
	defer f.Close()
	var rules []FirewallRule
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if m := reNftPolicy.FindStringSubmatch(line); len(m) == 2 {
			if strings.EqualFold(m[1], "drop") {
				defIn = "deny"
			} else {
				defIn = "allow"
			}
		}
		if m := reNftPort.FindStringSubmatch(line); len(m) == 4 {
			proto := strings.ToLower(m[1])
			act := strings.ToLower(m[3])
			if act == "accept" {
				act = "allow"
			} else if act == "drop" {
				act = "deny"
			}
			for _, part := range strings.Split(m[2], ",") {
				p := strings.TrimSpace(strings.ReplaceAll(part, "-", ":"))
				if p == "" {
					continue
				}
				rules = append(rules, FirewallRule{
					Action: act,
					Port:   p,
					Proto:  proto,
					Source: "Anywhere",
				})
			}
		}
	}
	return defIn, rules
}

// --- iptables-persistent ---

var (
	reIptPolicy = regexp.MustCompile(`^:INPUT\s+(ACCEPT|DROP)\b`)
	reIptRule   = regexp.MustCompile(`^-A\s+INPUT\b.*?-p\s+(tcp|udp)\b.*?(?:--dport|--dports)\s+([0-9,:]+)\b.*?-j\s+(ACCEPT|DROP|REJECT)\b`)
	reIptSource = regexp.MustCompile(`(?:^|\s)(!\s+)?(?:-s|--source|--src)\s+(\S+)`)
	reIptIface  = regexp.MustCompile(`(?:^|\s)(!\s+)?(?:-i|--in-interface)\s+(\S+)`)
)

func detectIPTables() (FirewallInfo, bool) {
	v4 := hostPath("/etc/iptables/rules.v4")
	v6 := hostPath("/etc/iptables/rules.v6")
	if !fileExists(v4) && !fileExists(v6) {
		return FirewallInfo{}, false
	}
	defIn := "unknown"
	var rules []FirewallRule
	seen := make(map[string]struct{})
	for _, p := range []string{v4, v6} {
		pol, rs := parseIPTablesFile(p)
		if defIn == "unknown" && pol != "unknown" {
			defIn = pol
		}
		for _, r := range rs {
			key := r.Action + "|" + r.Proto + "|" + r.Port + "|" + r.Source
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			rules = append(rules, r)
		}
	}
	if len(rules) == 0 && defIn == "unknown" {
		return FirewallInfo{}, false
	}
	sortFirewallRules(rules)
	return FirewallInfo{
		Detected:      true,
		Active:        true,
		Backend:       "iptables",
		Status:        "active",
		DefaultInput:  defIn,
		DefaultOutput: "allow",
		Rules:         rules,
	}, true
}

func parseIPTablesSource(line string) string {
	var src string
	if m := reIptSource.FindStringSubmatch(line); len(m) == 3 {
		cidr := strings.TrimSpace(m[2])
		if cidr != "" && cidr != "0.0.0.0/0" && cidr != "::/0" {
			if strings.TrimSpace(m[1]) != "" {
				src = "!" + cidr
			} else {
				src = cidr
			}
		}
	}
	var iface string
	if m := reIptIface.FindStringSubmatch(line); len(m) == 3 {
		ifName := strings.TrimSpace(m[2])
		if ifName != "" {
			if strings.TrimSpace(m[1]) != "" {
				iface = "!" + ifName
			} else {
				iface = ifName
			}
		}
	}
	switch {
	case src != "" && iface != "":
		return src + " (" + iface + ")"
	case src != "":
		return src
	case iface != "":
		return iface
	default:
		return "Anywhere"
	}
}

func parseIPTablesFile(path string) (string, []FirewallRule) {
	defIn := "unknown"
	f, err := os.Open(path)
	if err != nil {
		return defIn, nil
	}
	defer f.Close()
	var rules []FirewallRule
	inFilter := false
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "*") {
			inFilter = line == "*filter"
			continue
		}
		if line == "COMMIT" {
			inFilter = false
			continue
		}
		if !inFilter {
			continue
		}
		if m := reIptPolicy.FindStringSubmatch(line); len(m) == 2 {
			if m[1] == "DROP" {
				defIn = "deny"
			} else {
				defIn = "allow"
			}
		}
		if m := reIptRule.FindStringSubmatch(line); len(m) == 4 {
			proto := strings.ToLower(m[1])
			act := "allow"
			switch m[3] {
			case "DROP":
				act = "deny"
			case "REJECT":
				act = "reject"
			}
			src := parseIPTablesSource(line)
			for _, part := range strings.Split(m[2], ",") {
				port := strings.TrimSpace(part)
				if port == "" {
					continue
				}
				rules = append(rules, FirewallRule{
					Action: act,
					Port:   port,
					Proto:  proto,
					Source: src,
				})
			}
		}
	}
	return defIn, rules
}

// --- Utilitaires & corrélation port <-> pare-feu ---

func sortFirewallRules(rules []FirewallRule) {
	sort.Slice(rules, func(i, j int) bool {
		pi := ruleSortPort(rules[i].Port)
		pj := ruleSortPort(rules[j].Port)
		if pi != pj {
			return pi < pj
		}
		if rules[i].Proto != rules[j].Proto {
			return rules[i].Proto < rules[j].Proto
		}
		return rules[i].Action < rules[j].Action
	})
}

func ruleSortPort(p string) int {
	if idx := strings.IndexByte(p, ':'); idx > 0 {
		p = p[:idx]
	}
	n, err := strconv.Atoi(p)
	if err != nil {
		return 99999
	}
	return n
}

// matchPortFirewall indique si un port en écoute est "local", "no_firewall", "allowed" ou "blocked".
func matchPortFirewall(p OpenPort, fw FirewallInfo) string {
	if !p.Exposed {
		return "local"
	}
	if !fw.Active {
		return "no_firewall"
	}
	for _, r := range fw.Rules {
		if r.Proto != "any" && r.Proto != p.Proto {
			continue
		}
		if !ruleMatchesPort(r.Port, p.Port) {
			continue
		}
		if r.Action == "allow" || r.Action == "limit" {
			return "allowed"
		}
		if r.Action == "deny" || r.Action == "reject" {
			return "blocked"
		}
	}
	if fw.DefaultInput == "allow" {
		return "allowed"
	}
	if fw.DefaultInput == "deny" || fw.DefaultInput == "drop" || fw.DefaultInput == "reject" {
		return "blocked"
	}
	return ""
}

func ruleMatchesPort(spec string, port int) bool {
	if spec == "*" || spec == "any" {
		return true
	}
	if idx := strings.IndexByte(spec, ':'); idx > 0 {
		lo, err1 := strconv.Atoi(spec[:idx])
		hi, err2 := strconv.Atoi(spec[idx+1:])
		if err1 == nil && err2 == nil {
			return port >= lo && port <= hi
		}
		return false
	}
	n, err := strconv.Atoi(spec)
	return err == nil && n == port
}
