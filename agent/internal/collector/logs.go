package collector

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"moenito/shared/protocol"
)

const (
	defaultLogLines  = 300
	maxLogLines      = 1000
	maxReadBytes     = 768 * 1024
	maxPayloadBudget = 750 * 1024
	maxLineLength    = 2048
)

type fileLogDef struct {
	ID          string
	Name        string
	Category    string
	RelPath     string
	Description string
	ForOverview bool
}

var knownFileLogs = []fileLogDef{
	// Système & Noyau
	{ID: "file:syslog", Name: "Syslog", Category: "system", RelPath: "syslog", Description: "Journal système principal (rsyslog)", ForOverview: true},
	{ID: "file:messages", Name: "Messages", Category: "system", RelPath: "messages", Description: "Journal système général", ForOverview: true},
	{ID: "file:kern", Name: "Noyau (kern.log)", Category: "system", RelPath: "kern.log", Description: "Messages du noyau Linux et matériel", ForOverview: true},
	{ID: "file:daemon", Name: "Daemons (daemon.log)", Category: "system", RelPath: "daemon.log", Description: "Services et démons en arrière-plan", ForOverview: true},
	{ID: "file:boot", Name: "Démarrage (boot.log)", Category: "system", RelPath: "boot.log", Description: "Séquence de démarrage du système"},
	{ID: "file:dmesg", Name: "Dmesg", Category: "system", RelPath: "dmesg", Description: "Tampon de démarrage du noyau"},

	// Sécurité & Accès
	{ID: "file:auth", Name: "Authentification (auth.log)", Category: "security", RelPath: "auth.log", Description: "Connexions SSH, sudo, PAM et comptes", ForOverview: true},
	{ID: "file:secure", Name: "Sécurité (secure)", Category: "security", RelPath: "secure", Description: "Authentification et accès système", ForOverview: true},
	{ID: "file:fail2ban", Name: "Fail2ban", Category: "security", RelPath: "fail2ban.log", Description: "Bannissements et détections anti-bruteforce", ForOverview: true},
	{ID: "file:ufw", Name: "Pare-feu (ufw.log)", Category: "security", RelPath: "ufw.log", Description: "Paquets bloqués ou autorisés par UFW"},
	{ID: "file:audit", Name: "Audit (audit.log)", Category: "security", RelPath: "audit/audit.log", Description: "Journal d'audit noyau Linux"},

	// Paquets & Mises à jour
	{ID: "file:apt-history", Name: "APT Historique", Category: "packages", RelPath: "apt/history.log", Description: "Installations et mises à jour APT"},
	{ID: "file:apt-term", Name: "APT Terminal", Category: "packages", RelPath: "apt/term.log", Description: "Sortie détaillée des opérations APT"},
	{ID: "file:dpkg", Name: "DPKG", Category: "packages", RelPath: "dpkg.log", Description: "Actions bas niveau sur les paquets Debian"},
	{ID: "file:unattended", Name: "Mises à jour auto", Category: "packages", RelPath: "unattended-upgrades/unattended-upgrades.log", Description: "Mises à jour de sécurité automatiques"},
	{ID: "file:dnf", Name: "DNF", Category: "packages", RelPath: "dnf.log", Description: "Gestionnaire de paquets DNF"},
	{ID: "file:yum", Name: "YUM", Category: "packages", RelPath: "yum.log", Description: "Gestionnaire de paquets YUM"},

	// Services & Web
	{ID: "file:cron", Name: "Cron", Category: "services", RelPath: "cron.log", Description: "Exécution des tâches planifiées"},
	{ID: "file:mail", Name: "Mail (mail.log)", Category: "services", RelPath: "mail.log", Description: "Activité du serveur de messagerie"},
	{ID: "file:mail-err", Name: "Mail Erreurs", Category: "services", RelPath: "mail.err", Description: "Erreurs de messagerie"},
	{ID: "file:nginx-err", Name: "Nginx Erreurs", Category: "services", RelPath: "nginx/error.log", Description: "Erreurs du serveur web Nginx"},
	{ID: "file:nginx-acc", Name: "Nginx Accès", Category: "services", RelPath: "nginx/access.log", Description: "Requêtes HTTP entrantes Nginx"},
	{ID: "file:apache-err", Name: "Apache Erreurs", Category: "services", RelPath: "apache2/error.log", Description: "Erreurs du serveur web Apache"},
	{ID: "file:apache-acc", Name: "Apache Accès", Category: "services", RelPath: "apache2/access.log", Description: "Requêtes HTTP entrantes Apache"},
	{ID: "file:mysql-err", Name: "MySQL Erreurs", Category: "services", RelPath: "mysql/error.log", Description: "Journal d'erreurs MySQL"},
	{ID: "file:mariadb-err", Name: "MariaDB Erreurs", Category: "services", RelPath: "mariadb/error.log", Description: "Journal d'erreurs MariaDB"},
	{ID: "file:redis", Name: "Redis", Category: "services", RelPath: "redis/redis-server.log", Description: "Journal du serveur Redis"},
}

type journalLogDef struct {
	ID          string
	Scope       string
	Name        string
	Category    string
	Description string
}

var journalSources = []journalLogDef{
	{ID: "journal:errors", Scope: "errors", Name: "Erreurs & Alertes (journald)", Category: "overview", Description: "Toutes les erreurs et avertissements système (emerg à warning)"},
	{ID: "journal:system", Scope: "system", Name: "Journal système (journald)", Category: "system", Description: "Flux complet systemd-journald"},
	{ID: "journal:kernel", Scope: "kernel", Name: "Noyau & matériel (kernel)", Category: "system", Description: "Messages noyau Linux (journalctl -k)"},
	{ID: "journal:auth", Scope: "auth", Name: "Authentification & SSH (journald)", Category: "security", Description: "SSH, sudo, PAM et connexions système"},
	{ID: "journal:packages", Scope: "packages", Name: "Mises à jour systemd (journald)", Category: "packages", Description: "Services apt-daily et unattended-upgrades"},
	{ID: "journal:cron", Scope: "cron", Name: "Tâches planifiées (journald)", Category: "services", Description: "Exécutions cron via systemd-journald"},
}

// LogsCollector lit les logs système en lecture seule (/host/root/var/log et/ou journalctl via moenito-updater).
type LogsCollector struct {
	logRoot string
	updater *UpdaterClient

	mu             sync.Mutex
	journalChecked time.Time
	journalOK      bool
}

func NewLogsCollector(updater *UpdaterClient) *LogsCollector {
	root := "/host/root/var/log"
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		root = "/var/log"
	}
	return &LogsCollector{
		logRoot: root,
		updater: updater,
	}
}

func NewLogsCollectorWithRoot(logRoot string, updater *UpdaterClient) *LogsCollector {
	return &LogsCollector{
		logRoot: logRoot,
		updater: updater,
	}
}

func (c *LogsCollector) hasJournal(ctx context.Context) bool {
	if c.updater == nil {
		return false
	}
	c.mu.Lock()
	if !c.journalChecked.IsZero() && time.Since(c.journalChecked) < 5*time.Minute {
		ok := c.journalOK
		c.mu.Unlock()
		return ok
	}
	c.mu.Unlock()

	ok := c.updater.JournalAvailable(ctx)
	c.mu.Lock()
	c.journalOK = ok
	c.journalChecked = time.Now()
	c.mu.Unlock()
	return ok
}

func (c *LogsCollector) HandleRequest(ctx context.Context, req protocol.LogsRequestPayload) protocol.LogsResponsePayload {
	resp := protocol.LogsResponsePayload{
		RequestID:   req.RequestID,
		CollectedAt: time.Now().Unix(),
	}
	switch req.Action {
	case "list":
		sources, journalOK := c.ListSources(ctx)
		resp.OK = true
		resp.JournalEnabled = journalOK
		resp.Sources = sources
		return resp
	case "read":
		entries, total, truncated, journalOK, err := c.ReadSource(ctx, req.SourceID, req.Lines, req.Level, req.Query)
		resp.JournalEnabled = journalOK
		resp.SourceID = req.SourceID
		if err != nil {
			resp.OK = false
			resp.Error = err.Error()
			return resp
		}
		resp.OK = true
		resp.Entries = entries
		resp.TotalMatched = total
		resp.Truncated = truncated
		return resp
	default:
		resp.OK = false
		resp.Error = "action logs non supportée"
		return resp
	}
}

func (c *LogsCollector) ListSources(ctx context.Context) ([]protocol.LogSource, bool) {
	journalOK := c.hasJournal(ctx)
	var sources []protocol.LogSource

	if journalOK {
		for _, j := range journalSources {
			sources = append(sources, protocol.LogSource{
				ID:          j.ID,
				Name:        j.Name,
				Category:    j.Category,
				Kind:        "journal",
				Path:        "journalctl (" + j.Scope + ")",
				Description: j.Description,
			})
		}
	}

	var overviewFiles int
	for _, def := range knownFileLogs {
		fullPath := filepath.Join(c.logRoot, filepath.FromSlash(def.RelPath))
		st, err := os.Stat(fullPath)
		if err != nil || st.IsDir() || st.Size() == 0 {
			continue
		}
		if f, err := os.Open(fullPath); err != nil {
			continue
		} else {
			_ = f.Close()
		}
		if def.ForOverview {
			overviewFiles++
		}
		sources = append(sources, protocol.LogSource{
			ID:          def.ID,
			Name:        def.Name,
			Category:    def.Category,
			Kind:        "file",
			Path:        "/var/log/" + def.RelPath,
			Description: def.Description,
			SizeBytes:   st.Size(),
			ModifiedAt:  st.ModTime().Unix(),
		})
	}

	// Si journald n'est pas dispo mais qu'on a des fichiers système, on propose la vue agrégée "Erreurs récentes".
	if !journalOK && overviewFiles > 0 {
		sources = append([]protocol.LogSource{{
			ID:          "overview:errors",
			Name:        "Erreurs récentes",
			Category:    "overview",
			Kind:        "aggregate",
			Path:        "/var/log/*",
			Description: "Agrégation des erreurs et avertissements récents du serveur",
		}}, sources...)
	}

	return sources, journalOK
}

func (c *LogsCollector) ReadSource(ctx context.Context, sourceID string, lines int, level, query string) ([]protocol.LogEntry, int, bool, bool, error) {
	journalOK := c.hasJournal(ctx)
	if lines <= 0 {
		lines = defaultLogLines
	}
	if lines > maxLogLines {
		lines = maxLogLines
	}
	level = strings.ToLower(strings.TrimSpace(level))
	query = strings.TrimSpace(query)

	var rawEntries []protocol.LogEntry
	var err error

	if strings.HasPrefix(sourceID, "journal:") {
		if !journalOK {
			return nil, 0, false, false, errors.New("journalctl indisponible sur cet agent (mettez à jour moenito-updater)")
		}
		var scope string
		for _, j := range journalSources {
			if j.ID == sourceID {
				scope = j.Scope
				break
			}
		}
		if scope == "" {
			return nil, 0, false, journalOK, errors.New("source journal inconnue")
		}
		fetchLines := lines
		if (level != "" || query != "") && fetchLines < maxLogLines {
			fetchLines = maxLogLines
		}
		rawEntries, err = c.updater.JournalLogs(ctx, scope, fetchLines)
		if err != nil {
			return nil, 0, false, journalOK, err
		}
	} else if sourceID == "overview:errors" {
		rawEntries = c.collectOverviewErrors(lines)
	} else if strings.HasPrefix(sourceID, "file:") {
		def, ok := findFileDef(sourceID)
		if !ok {
			return nil, 0, false, journalOK, errors.New("source de log inconnue")
		}
		fullPath := filepath.Join(c.logRoot, filepath.FromSlash(def.RelPath))
		fetchLines := lines
		if (level != "" || query != "") && fetchLines < maxLogLines*2 {
			fetchLines = maxLogLines * 2
		}
		rawLines, rErr := readFileTailLines(fullPath, fetchLines)
		if rErr != nil {
			return nil, 0, false, journalOK, rErr
		}
		rawEntries = make([]protocol.LogEntry, 0, len(rawLines))
		for _, rl := range rawLines {
			rawEntries = append(rawEntries, parseLogLine(rl, def.Name))
		}
	} else {
		return nil, 0, false, journalOK, errors.New("identifiant de source invalide")
	}

	// Filtrage par niveau et recherche texte
	filtered := filterEntries(rawEntries, level, query)
	totalMatched := len(filtered)
	truncated := false
	if len(filtered) > lines {
		filtered = filtered[len(filtered)-lines:]
		truncated = true
	}
	filtered, budgetCut := capEntriesBudget(filtered, maxPayloadBudget)
	if budgetCut {
		truncated = true
	}
	return filtered, totalMatched, truncated, journalOK, nil
}

func (c *LogsCollector) collectOverviewErrors(maxEntries int) []protocol.LogEntry {
	var all []protocol.LogEntry
	for _, def := range knownFileLogs {
		if !def.ForOverview {
			continue
		}
		fullPath := filepath.Join(c.logRoot, filepath.FromSlash(def.RelPath))
		lines, err := readFileTailLines(fullPath, 400)
		if err != nil {
			continue
		}
		for _, rl := range lines {
			entry := parseLogLine(rl, def.Name)
			if entry.Level == "crit" || entry.Level == "err" || entry.Level == "warn" {
				entry.Source = def.Name
				all = append(all, entry)
			}
		}
	}
	// Tri stable par timestamp lexicographique (fonctionne bien pour ISO/YYYY-MM-DD ; garde l'ordre relatif sinon)
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Timestamp == "" || all[j].Timestamp == "" {
			return false
		}
		return all[i].Timestamp < all[j].Timestamp
	})
	if len(all) > maxEntries {
		all = all[len(all)-maxEntries:]
	}
	return all
}

func findFileDef(id string) (fileLogDef, bool) {
	for _, def := range knownFileLogs {
		if def.ID == id {
			return def, true
		}
	}
	return fileLogDef{}, false
}

// readFileTailLines lit efficacement les dernières `maxLines` lignes d'un fichier texte sans charger tout le fichier.
func readFileTailLines(path string, maxLines int) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	st, err := f.Stat()
	if err != nil {
		return nil, err
	}
	size := st.Size()
	if size == 0 {
		return nil, nil
	}

	var offset int64
	if size > maxReadBytes {
		offset = size - maxReadBytes
	}
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return nil, err
		}
	}

	data, err := io.ReadAll(io.LimitReader(f, maxReadBytes))
	if err != nil {
		return nil, err
	}
	// Si on a cherché au milieu du fichier, on ignore la première ligne potentiellement tronquée
	if offset > 0 {
		if idx := bytes.IndexByte(data, '\n'); idx >= 0 {
			data = data[idx+1:]
		}
	}

	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(make([]byte, 0, 16*1024), 64*1024)
	var lines []string
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		lines = append(lines, line)
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
	}
	return lines, nil
}

var (
	// RFC5424 / rsyslog ISO8601 : 2026-12-27T13:30:01.123456+01:00 host proc[123]: msg
	reISO = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})[T ](\d{2}:\d{2}:\d{2})(?:[.,]\d+)?(?:Z|[+-]\d{2}:?\d{2})?\s+(\S+)\s+([^\s:\[]+)(?:\[\d+\])?:\s*(.*)$`)
	// Classic syslog : Dec 27 13:30:01 host proc[123]: msg
	reSyslog = regexp.MustCompile(`^([A-Z][a-z]{2}\s+\d{1,2}\s+\d{2}:\d{2}:\d{2})\s+(\S+)\s+([^\s:\[]+)(?:\[\d+\])?:\s*(.*)$`)
	// Fail2ban : 2026-12-27 13:30:01,123 fail2ban.actions [123]: NOTICE  [sshd] Ban ...
	reFail2ban = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})(?:,\d+)?\s+(\S+)\s+\[\d+\]:\s*(\w+)\s+(.*)$`)
	// Nginx error : 2026/12/27 13:30:01 [error] 123#123: *45 msg
	reNginxErr = regexp.MustCompile(`^(\d{4}/\d{2}/\d{2}\s+\d{2}:\d{2}:\d{2})\s+\[(\w+)\]\s+(.*)$`)
	// Generic YYYY-MM-DD HH:MM:SS msg (dpkg, apt, unattended-upgrades)
	reDatePrefix = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2})(?:[.,]\d+)?\s+(.*)$`)
)

func parseLogLine(raw string, defaultService string) protocol.LogEntry {
	orig := raw
	if len(orig) > maxLineLength {
		orig = orig[:maxLineLength-3] + "..."
	}

	var ts, svc, msg, explicitLevel string

	if m := reFail2ban.FindStringSubmatch(raw); m != nil {
		ts = m[1]
		svc = m[2]
		explicitLevel = m[3]
		msg = m[4]
	} else if m := reISO.FindStringSubmatch(raw); m != nil {
		ts = m[1] + " " + m[2]
		svc = m[4]
		msg = m[5]
	} else if m := reSyslog.FindStringSubmatch(raw); m != nil {
		ts = m[1]
		svc = m[3]
		msg = m[4]
	} else if m := reNginxErr.FindStringSubmatch(raw); m != nil {
		ts = strings.ReplaceAll(m[1], "/", "-")
		svc = "nginx"
		explicitLevel = m[2]
		msg = m[3]
	} else if m := reDatePrefix.FindStringSubmatch(raw); m != nil {
		ts = m[1]
		svc = defaultService
		msg = m[2]
	} else {
		svc = defaultService
		msg = raw
	}

	if len(msg) > maxLineLength {
		msg = msg[:maxLineLength-3] + "..."
	}
	if len(svc) > 48 {
		svc = svc[:48]
	}

	level := detectLevel(explicitLevel, msg)
	return protocol.LogEntry{
		Timestamp: ts,
		Level:     level,
		Service:   svc,
		Message:   msg,
		Raw:       orig,
	}
}

func detectLevel(explicit, msg string) string {
	e := strings.ToUpper(strings.TrimSpace(explicit))
	switch e {
	case "EMERG", "ALERT", "CRIT", "CRITICAL", "FATAL", "PANIC":
		return "crit"
	case "ERR", "ERROR":
		return "err"
	case "WARN", "WARNING":
		return "warn"
	case "DEBUG", "TRACE":
		return "debug"
	case "INFO", "NOTICE":
		// Continue to inspect message for fail2ban Ban / SSH failures
	}

	u := strings.ToUpper(msg)
	switch {
	case strings.Contains(u, "PANIC") || strings.Contains(u, "SEGFAULT") || strings.Contains(u, "OOM-KILLER") || strings.Contains(u, "OUT OF MEMORY") || strings.Contains(u, "CRITICAL") || strings.Contains(u, "FATAL"):
		return "crit"
	case strings.Contains(u, "ERROR") || strings.Contains(u, "FAILED") || strings.Contains(u, "FAILURE") || strings.Contains(u, "REFUSED") || strings.Contains(u, "DENIED") || strings.Contains(u, "INVALID USER") || strings.Contains(u, "AUTHENTICATION FAILURE") || strings.Contains(u, "UFW BLOCK"):
		return "err"
	case strings.Contains(u, "WARNING") || strings.Contains(u, "WARN") || strings.Contains(u, "TIMEOUT") || strings.Contains(u, "TIMED OUT") || strings.Contains(u, "BAN ") || strings.Contains(u, "UNBAN ") || strings.Contains(u, "RETRY"):
		return "warn"
	case strings.Contains(u, "DEBUG"):
		return "debug"
	default:
		return "info"
	}
}

func filterEntries(entries []protocol.LogEntry, level, query string) []protocol.LogEntry {
	q := strings.ToLower(query)
	if level == "" && q == "" {
		return entries
	}
	out := make([]protocol.LogEntry, 0, len(entries))
	for _, e := range entries {
		if level != "" {
			switch level {
			case "error", "err":
				if e.Level != "crit" && e.Level != "err" {
					continue
				}
			case "warn", "warning":
				if e.Level != "crit" && e.Level != "err" && e.Level != "warn" {
					continue
				}
			case "info":
				if e.Level != "info" {
					continue
				}
			case "debug":
				if e.Level != "debug" {
					continue
				}
			}
		}
		if q != "" {
			if !strings.Contains(strings.ToLower(e.Message), q) &&
				!strings.Contains(strings.ToLower(e.Service), q) &&
				!strings.Contains(strings.ToLower(e.Source), q) &&
				!strings.Contains(strings.ToLower(e.Timestamp), q) {
				continue
			}
		}
		out = append(out, e)
	}
	return out
}

func capEntriesBudget(entries []protocol.LogEntry, budget int) ([]protocol.LogEntry, bool) {
	total := 0
	for i := len(entries) - 1; i >= 0; i-- {
		e := entries[i]
		est := len(e.Timestamp) + len(e.Level) + len(e.Service) + len(e.Source) + len(e.Message) + len(e.Raw) + 80
		if total+est > budget {
			return entries[i+1:], true
		}
		total += est
	}
	return entries, false
}
