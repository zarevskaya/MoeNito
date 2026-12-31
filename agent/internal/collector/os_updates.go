package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// OSUpdatesInfo décrit les mises à jour système (APT/Debian/Ubuntu/OMV) détectées en lecture seule.
type OSUpdatesInfo struct {
	Available      int      `json:"available"`
	Security       int      `json:"security"`
	Autoremovable  int      `json:"autoremovable,omitempty"`
	RebootRequired bool     `json:"reboot_required"`
	RebootPackages []string `json:"reboot_packages,omitempty"`
	Manager        string   `json:"manager"`
	CheckedAt      int64    `json:"checked_at"`
	Packages       []string `json:"packages,omitempty"`
}

// OSUpdatesCollector interroge en priorité moenito-updater (simulation exacte APT respectant
// pinning, backports et holds), puis retombe en lecture seule dpkg/apt/lists si absent.
type OSUpdatesCollector struct {
	mu       sync.Mutex
	updater  *UpdaterClient
	cached   *OSUpdatesInfo
	cachedAt time.Time
	ttl      time.Duration
}

func NewOSUpdatesCollector(updater *UpdaterClient) *OSUpdatesCollector {
	return &OSUpdatesCollector{updater: updater, ttl: 15 * time.Minute}
}

func (c *OSUpdatesCollector) Name() string { return "os_updates" }

func (c *OSUpdatesCollector) InvalidateCache() {
	c.mu.Lock()
	c.cached = nil
	c.cachedAt = time.Time{}
	c.mu.Unlock()
}

func (c *OSUpdatesCollector) Collect(ctx context.Context) (json.RawMessage, error) {
	c.mu.Lock()
	if c.cached != nil && time.Since(c.cachedAt) < c.ttl {
		out := c.cached
		c.mu.Unlock()
		return json.Marshal(out)
	}
	c.mu.Unlock()

	var info *OSUpdatesInfo
	if c.updater != nil {
		if live, err := c.updater.Status(ctx); err == nil && live != nil {
			info = live
		}
	}
	if info == nil {
		info = detectOSUpdates()
	}
	if info == nil {
		return nil, nil
	}

	c.mu.Lock()
	c.cached = info
	c.cachedAt = time.Now()
	c.mu.Unlock()
	return json.Marshal(info)
}

func detectOSUpdates() *OSUpdatesInfo {
	reboot := fileExists("/host/root/var/run/reboot-required") ||
		fileExists("/host/root/run/reboot-required") ||
		fileExists("/host/var/run/reboot-required") ||
		fileExists("/var/run/reboot-required")
	rebootPkgs := readRebootPackages()

	// 1) Lecture dpkg/status + apt/lists/*_Packages (fonctionne sur Debian, Ubuntu, OMV, Proxmox, Raspberry Pi OS)
	dpkgPath := firstExisting("/host/var/lib/dpkg/status", "/host/root/var/lib/dpkg/status", "/var/lib/dpkg/status")
	aptListsDir := firstExistingDir("/host/var/lib/apt/lists", "/host/root/var/lib/apt/lists", "/var/lib/apt/lists")
	if dpkgPath != "" && aptListsDir != "" {
		if info := checkAptLists(dpkgPath, aptListsDir, reboot); info != nil {
			info.RebootPackages = rebootPkgs
			return info
		}
	}

	// 2) Fallback Ubuntu update-notifier
	if notifierPath := firstExisting("/host/var/lib/update-notifier/updates-available", "/host/root/var/lib/update-notifier/updates-available", "/var/lib/update-notifier/updates-available"); notifierPath != "" {
		if info := parseUpdateNotifier(notifierPath, reboot); info != nil {
			info.RebootPackages = rebootPkgs
			return info
		}
	}

	// 3) Détection multi-distros en lecture seule (dnf/yum, pacman, apk)
	// Les détails exacts des paquets sont fournis par moenito-updater si installé.
	if firstExisting("/host/root/usr/bin/dnf", "/usr/bin/dnf") != "" {
		return &OSUpdatesInfo{Manager: "dnf", RebootRequired: reboot, CheckedAt: time.Now().Unix()}
	}
	if firstExisting("/host/root/usr/bin/yum", "/usr/bin/yum") != "" {
		return &OSUpdatesInfo{Manager: "yum", RebootRequired: reboot, CheckedAt: time.Now().Unix()}
	}
	if firstExistingDir("/host/root/var/lib/pacman/local", "/var/lib/pacman/local") != "" {
		return &OSUpdatesInfo{Manager: "pacman", RebootRequired: reboot, CheckedAt: time.Now().Unix()}
	}
	if firstExisting("/host/root/lib/apk/db/installed", "/lib/apk/db/installed") != "" {
		return &OSUpdatesInfo{Manager: "apk", RebootRequired: reboot, CheckedAt: time.Now().Unix()}
	}
	return nil
}

func readRebootPackages() []string {
	p := firstExisting(
		"/host/root/var/run/reboot-required.pkgs",
		"/host/root/run/reboot-required.pkgs",
		"/host/var/run/reboot-required.pkgs",
		"/var/run/reboot-required.pkgs",
	)
	if p == "" {
		return nil
	}
	f, err := os.Open(p)
	if err != nil {
		return nil
	}
	defer f.Close()
	seen := make(map[string]struct{})
	var pkgs []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if _, ok := seen[line]; ok {
			continue
		}
		seen[line] = struct{}{}
		pkgs = append(pkgs, line)
		if len(pkgs) >= 20 {
			break
		}
	}
	sort.Strings(pkgs)
	return pkgs
}

func checkAptLists(dpkgPath, aptListsDir string, reboot bool) *OSUpdatesInfo {
	installed, err := parseDpkgInstalled(dpkgPath)
	if err != nil || len(installed) == 0 {
		return nil
	}
	entries, err := os.ReadDir(aptListsDir)
	if err != nil {
		return nil
	}

	type cand struct {
		version  string
		security bool
	}
	candidates := make(map[string]cand, len(installed))
	scannedFiles := 0

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_Packages") {
			continue
		}
		// Les dépôts *-backports ont une priorité APT 100 sur Debian/OMV : jamais installés par apt upgrade.
		if strings.Contains(strings.ToLower(e.Name()), "backports") {
			continue
		}
		scannedFiles++
		isSec := strings.Contains(strings.ToLower(e.Name()), "security")
		f, err := os.Open(filepath.Join(aptListsDir, e.Name()))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		var pkg, ver string
		flush := func() {
			if pkg != "" && ver != "" {
				if _, isInst := installed[pkg]; isInst {
					prev, ok := candidates[pkg]
					if !ok || CompareDebianVersion(ver, prev.version) > 0 {
						candidates[pkg] = cand{version: ver, security: isSec || (ok && prev.security && CompareDebianVersion(ver, prev.version) == 0)}
					}
				}
			}
			pkg, ver = "", ""
		}
		for sc.Scan() {
			line := sc.Text()
			if line == "" {
				flush()
				continue
			}
			if strings.HasPrefix(line, "Package: ") {
				pkg = strings.TrimSpace(line[9:])
			} else if strings.HasPrefix(line, "Version: ") {
				ver = strings.TrimSpace(line[9:])
			}
		}
		flush()
		_ = f.Close()
	}

	if scannedFiles == 0 {
		return nil
	}

	var upgradable []string
	secCount := 0
	for pkg, instVer := range installed {
		c, ok := candidates[pkg]
		if !ok {
			continue
		}
		if CompareDebianVersion(c.version, instVer) > 0 {
			upgradable = append(upgradable, pkg)
			if c.security {
				secCount++
			}
		}
	}
	sort.Strings(upgradable)
	total := len(upgradable)
	if len(upgradable) > 25 {
		upgradable = upgradable[:25]
	}

	return &OSUpdatesInfo{
		Available:      total,
		Security:       secCount,
		RebootRequired: reboot,
		Manager:        "apt",
		CheckedAt:      time.Now().Unix(),
		Packages:       upgradable,
	}
}

func parseDpkgInstalled(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	out := make(map[string]string, 512)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var pkg, ver, status string
	flush := func() {
		if pkg != "" && ver != "" && strings.Contains(status, "install ok installed") {
			out[pkg] = ver
		}
		pkg, ver, status = "", "", ""
	}
	for sc.Scan() {
		line := sc.Text()
		if line == "" {
			flush()
			continue
		}
		if strings.HasPrefix(line, "Package: ") {
			pkg = strings.TrimSpace(line[9:])
		} else if strings.HasPrefix(line, "Version: ") {
			ver = strings.TrimSpace(line[9:])
		} else if strings.HasPrefix(line, "Status: ") {
			status = strings.TrimSpace(line[8:])
		}
	}
	flush()
	return out, sc.Err()
}

func parseUpdateNotifier(path string, reboot bool) *OSUpdatesInfo {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var avail, sec int
	for _, line := range strings.Split(string(raw), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		n, err := strconv.Atoi(fields[0])
		if err != nil {
			continue
		}
		low := strings.ToLower(line)
		if strings.Contains(low, "security") {
			sec = n
		} else if strings.Contains(low, "update") || strings.Contains(low, "upgrad") {
			avail = n
		}
	}
	return &OSUpdatesInfo{
		Available:      avail,
		Security:       sec,
		RebootRequired: reboot,
		Manager:        "apt",
		CheckedAt:      time.Now().Unix(),
	}
}

// CompareDebianVersion implémente l'ordre officiel des versions Debian (epoch:upstream-debian).
func CompareDebianVersion(a, b string) int {
	if a == b {
		return 0
	}
	ea, ra := splitEpoch(a)
	eb, rb := splitEpoch(b)
	if ea != eb {
		if ea < eb {
			return -1
		}
		return 1
	}
	ua, da := splitRev(ra)
	ub, db := splitRev(rb)
	if cmp := compareDebPart(ua, ub); cmp != 0 {
		return cmp
	}
	return compareDebPart(da, db)
}

func splitEpoch(v string) (int, string) {
	if i := strings.IndexByte(v, ':'); i > 0 {
		if e, err := strconv.Atoi(v[:i]); err == nil {
			return e, v[i+1:]
		}
	}
	return 0, v
}

func splitRev(v string) (string, string) {
	if i := strings.LastIndexByte(v, '-'); i >= 0 {
		return v[:i], v[i+1:]
	}
	return v, ""
}

func debCharOrder(c byte) int {
	if c == '~' {
		return -1
	}
	if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
		return int(c)
	}
	return int(c) + 256
}

func compareDebPart(a, b string) int {
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		// 1) Partie non numérique
		for (i < len(a) && !isDigit(a[i])) || (j < len(b) && !isDigit(b[j])) {
			var ca, cb int
			if i < len(a) && !isDigit(a[i]) {
				ca = debCharOrder(a[i])
				i++
			}
			if j < len(b) && !isDigit(b[j]) {
				cb = debCharOrder(b[j])
				j++
			}
			if ca != cb {
				if ca < cb {
					return -1
				}
				return 1
			}
		}
		// 2) Partie numérique (ignore zéros en tête)
		for i < len(a) && a[i] == '0' {
			i++
		}
		for j < len(b) && b[j] == '0' {
			j++
		}
		si, sj := i, j
		for i < len(a) && isDigit(a[i]) {
			i++
		}
		for j < len(b) && isDigit(b[j]) {
			j++
		}
		na, nb := a[si:i], b[sj:j]
		if len(na) != len(nb) {
			if len(na) < len(nb) {
				return -1
			}
			return 1
		}
		if na != nb {
			if na < nb {
				return -1
			}
			return 1
		}
	}
	return 0
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if fileExists(p) {
			return p
		}
	}
	return ""
}

func firstExistingDir(paths ...string) string {
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return ""
}
