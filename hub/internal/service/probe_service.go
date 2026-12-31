package service

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service/notifiers"
)

type ProbeInput struct {
	Kind           string
	Name           string
	URL            string
	Keyword        string
	DNSRecordType  string
	Headers        map[string]string // nil = conserver existant lors d'un Update ; map vide = effacer
	IntervalSec    int
	TimeoutSec     int
	ExpectedStatus int
	TLSWarnDays    int
	Enabled        *bool
}

type ProbeService struct {
	repo   *repository.ProbeRepo
	bus    *EventBus
	alerts *AlertService
	cipher *notifiers.SecretCipher
	log    *slog.Logger

	mu          sync.Mutex
	tlsWarnedAt map[string]int64 // probeID -> unix ts du dernier avertissement SSL
	bgWG        sync.WaitGroup
}

// Wait attend la fin des vérifications initiales lancées en arrière-plan (utile pour l'arrêt propre et les tests).
func (s *ProbeService) Wait() {
	s.bgWG.Wait()
}

func (s *ProbeService) SetAlerts(a *AlertService) {
	s.alerts = a
}

func (s *ProbeService) SetCipher(c *notifiers.SecretCipher) {
	s.cipher = c
}

func NewProbeService(repo *repository.ProbeRepo, bus *EventBus, log *slog.Logger) *ProbeService {
	if log == nil {
		log = slog.Default()
	}
	return &ProbeService{
		repo:        repo,
		bus:         bus,
		log:         log,
		tlsWarnedAt: make(map[string]int64),
	}
}

func isValidHeaderName(name string) bool {
	if len(name) == 0 || len(name) > 128 {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			continue
		}
		switch c {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		default:
			return false
		}
	}
	return true
}

func validateProbeHeaders(headers map[string]string) (map[string]string, []string, error) {
	if len(headers) == 0 {
		return nil, nil, nil
	}
	if len(headers) > 16 {
		return nil, nil, errors.New("maximum 16 en-têtes HTTP personnalisés autorisés")
	}
	clean := make(map[string]string, len(headers))
	keys := make([]string, 0, len(headers))
	for rawK, rawV := range headers {
		k := strings.TrimSpace(rawK)
		if !isValidHeaderName(k) {
			return nil, nil, fmt.Errorf("nom d'en-tête HTTP invalide : %q", k)
		}
		lower := strings.ToLower(k)
		if lower == "content-length" || lower == "transfer-encoding" {
			return nil, nil, fmt.Errorf("en-tête HTTP non autorisé : %s", k)
		}
		if strings.ContainsAny(rawV, "\r\n\x00") {
			return nil, nil, fmt.Errorf("valeur d'en-tête HTTP invalide pour %s (caractères de contrôle interdits)", k)
		}
		v := strings.TrimSpace(rawV)
		if len(v) > 2048 {
			return nil, nil, fmt.Errorf("valeur d'en-tête HTTP trop longue pour %s (max 2048)", k)
		}
		clean[k] = v
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return clean, keys, nil
}

func isSafeHostString(s string) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}
	if strings.Contains(s, "://") || strings.ContainsAny(s, " \t\r\n/\\@?#") {
		return false
	}
	return true
}

func validateProbeInputFull(in ProbeInput) (ProbeInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	if len(in.Name) < 1 || len(in.Name) > 64 {
		return in, errors.New("le nom de la sonde doit contenir entre 1 et 64 caractères")
	}
	in.Kind = strings.ToLower(strings.TrimSpace(in.Kind))
	if in.Kind == "" {
		in.Kind = "http"
	}
	in.URL = strings.TrimSpace(in.URL)
	in.Keyword = strings.TrimSpace(in.Keyword)
	if len(in.Keyword) > 256 {
		return in, errors.New("le mot-clé ne doit pas dépasser 256 caractères")
	}
	in.DNSRecordType = strings.ToUpper(strings.TrimSpace(in.DNSRecordType))
	if in.DNSRecordType == "" {
		in.DNSRecordType = "A"
	}

	switch in.Kind {
	case "http":
		u, err := url.Parse(in.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return in, errors.New("URL invalide (http:// ou https:// requis)")
		}
	case "tcp":
		host, portStr, err := net.SplitHostPort(in.URL)
		if err != nil || !isSafeHostString(host) {
			return in, errors.New("cible TCP invalide (format hôte:port requis, ex. 192.168.1.10:5432)")
		}
		port, err := strconv.Atoi(portStr)
		if err != nil || port < 1 || port > 65535 {
			return in, errors.New("port TCP invalide (1-65535)")
		}
	case "icmp":
		if !isSafeHostString(in.URL) {
			return in, errors.New("hôte ou IP invalide pour la sonde ICMP")
		}
	case "dns":
		if !isSafeHostString(in.URL) {
			return in, errors.New("nom de domaine invalide pour la sonde DNS")
		}
		switch in.DNSRecordType {
		case "A", "AAAA", "CNAME", "MX", "TXT", "NS":
		default:
			return in, errors.New("type d'enregistrement DNS non supporté (A, AAAA, CNAME, MX, TXT, NS)")
		}
	default:
		return in, errors.New("type de sonde non supporté (http, tcp, icmp, dns)")
	}

	if in.IntervalSec < 15 {
		in.IntervalSec = 60
	}
	if in.IntervalSec > 86400 {
		in.IntervalSec = 86400
	}
	if in.TimeoutSec < 2 || in.TimeoutSec > 60 {
		in.TimeoutSec = 10
	}
	if in.ExpectedStatus < 0 || in.ExpectedStatus > 599 {
		in.ExpectedStatus = 200
	}
	if in.TLSWarnDays < 0 || in.TLSWarnDays > 365 {
		in.TLSWarnDays = 14
	}
	return in, nil
}

func (s *ProbeService) encryptHeaders(headers map[string]string) (string, []string, error) {
	clean, keys, err := validateProbeHeaders(headers)
	if err != nil {
		return "", nil, err
	}
	if len(clean) == 0 {
		return "", nil, nil
	}
	raw, err := json.Marshal(clean)
	if err != nil {
		return "", nil, err
	}
	if s.cipher != nil {
		enc, err := s.cipher.Encrypt("probe-headers", string(raw))
		if err != nil {
			return "", nil, fmt.Errorf("chiffrement des en-têtes impossible : %w", err)
		}
		return enc, keys, nil
	}
	// Fallback sans cipher (tests unitaires uniquement)
	return "plain:" + string(raw), keys, nil
}

func (s *ProbeService) decryptHeaders(enc string) map[string]string {
	if enc == "" {
		return nil
	}
	var raw string
	if strings.HasPrefix(enc, "plain:") {
		raw = strings.TrimPrefix(enc, "plain:")
	} else if s.cipher != nil {
		dec, err := s.cipher.Decrypt("probe-headers", enc)
		if err != nil {
			return nil
		}
		raw = dec
	} else {
		return nil
	}
	var m map[string]string
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		return nil
	}
	return m
}

func (s *ProbeService) List(ctx context.Context) ([]domain.HTTPProbe, error) {
	list, err := s.repo.List(ctx)
	if err != nil {
		return nil, err
	}
	uptimes, _ := s.repo.UptimeSinceBatch(ctx, time.Now().Unix()-86400)
	for i := range list {
		if u, ok := uptimes[list[i].ID]; ok {
			val := u
			list[i].Uptime24h = &val
		}
		if checks, err := s.repo.ListRecentChecks(ctx, list[i].ID, 30); err == nil {
			list[i].RecentChecks = checks
		}
	}
	return list, nil
}

func (s *ProbeService) Create(ctx context.Context, name, rawURL string, intervalSec, timeoutSec, expectedStatus, tlsWarnDays int) (*domain.HTTPProbe, error) {
	return s.CreateWithOptions(ctx, ProbeInput{
		Kind:           "http",
		Name:           name,
		URL:            rawURL,
		IntervalSec:    intervalSec,
		TimeoutSec:     timeoutSec,
		ExpectedStatus: expectedStatus,
		TLSWarnDays:    tlsWarnDays,
	})
}

func (s *ProbeService) CreateWithOptions(ctx context.Context, in ProbeInput) (*domain.HTTPProbe, error) {
	in, err := validateProbeInputFull(in)
	if err != nil {
		return nil, err
	}
	var headersEnc string
	var headerKeys []string
	if in.Kind == "http" && len(in.Headers) > 0 {
		headersEnc, headerKeys, err = s.encryptHeaders(in.Headers)
		if err != nil {
			return nil, err
		}
	}
	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	now := time.Now().Unix()
	p := domain.HTTPProbe{
		ID:             hex.EncodeToString(idBytes),
		Name:           in.Name,
		Kind:           in.Kind,
		URL:            in.URL,
		Keyword:        in.Keyword,
		DNSRecordType:  in.DNSRecordType,
		HeadersEnc:     headersEnc,
		HeaderKeys:     headerKeys,
		HasHeaders:     headersEnc != "" && len(headerKeys) > 0,
		IntervalSec:    in.IntervalSec,
		TimeoutSec:     in.TimeoutSec,
		ExpectedStatus: in.ExpectedStatus,
		TLSWarnDays:    in.TLSWarnDays,
		Enabled:        true,
		LastStatus:     "pending",
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	if err := s.repo.Create(ctx, p); err != nil {
		return nil, err
	}
	// Exécute un premier check immédiat en arrière-plan pour un retour instantané
	s.bgWG.Add(1)
	go func(probe domain.HTTPProbe) {
		defer s.bgWG.Done()
		cctx, cancel := context.WithTimeout(context.Background(), time.Duration(probe.TimeoutSec+5)*time.Second)
		defer cancel()
		_, _ = s.CheckOne(cctx, probe)
	}(p)
	return &p, nil
}

func (s *ProbeService) Update(ctx context.Context, id, name, rawURL string, intervalSec, timeoutSec, expectedStatus, tlsWarnDays int, enabled *bool) (*domain.HTTPProbe, error) {
	return s.UpdateWithOptions(ctx, id, ProbeInput{
		Kind:           "http",
		Name:           name,
		URL:            rawURL,
		IntervalSec:    intervalSec,
		TimeoutSec:     timeoutSec,
		ExpectedStatus: expectedStatus,
		TLSWarnDays:    tlsWarnDays,
		Enabled:        enabled,
	})
}

func (s *ProbeService) UpdateWithOptions(ctx context.Context, id string, in ProbeInput) (*domain.HTTPProbe, error) {
	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if existing == nil {
		return nil, errors.New("sonde introuvable")
	}
	if in.Kind == "" {
		in.Kind = existing.Kind
	}
	in, err = validateProbeInputFull(in)
	if err != nil {
		return nil, err
	}
	en := existing.Enabled
	if in.Enabled != nil {
		en = *in.Enabled
	}
	headersEnc := existing.HeadersEnc
	headerKeys := existing.HeaderKeys
	if in.Kind != "http" {
		headersEnc = ""
		headerKeys = nil
	} else if in.Headers != nil {
		headersEnc, headerKeys, err = s.encryptHeaders(in.Headers)
		if err != nil {
			return nil, err
		}
	}

	existing.Name = in.Name
	existing.Kind = in.Kind
	existing.URL = in.URL
	existing.Keyword = in.Keyword
	existing.DNSRecordType = in.DNSRecordType
	existing.HeadersEnc = headersEnc
	existing.HeaderKeys = headerKeys
	existing.HasHeaders = headersEnc != "" && len(headerKeys) > 0
	existing.IntervalSec = in.IntervalSec
	existing.TimeoutSec = in.TimeoutSec
	existing.ExpectedStatus = in.ExpectedStatus
	existing.TLSWarnDays = in.TLSWarnDays
	existing.Enabled = en
	existing.UpdatedAt = time.Now().Unix()
	ok, err := s.repo.Update(ctx, *existing)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("sonde introuvable")
	}
	return existing, nil
}

func (s *ProbeService) Delete(ctx context.Context, id string) error {
	s.mu.Lock()
	delete(s.tlsWarnedAt, id)
	s.mu.Unlock()
	return s.repo.Delete(ctx, id)
}

func (s *ProbeService) CheckNow(ctx context.Context, id string) (*domain.HTTPProbe, error) {
	p, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if p == nil {
		return nil, errors.New("sonde introuvable")
	}
	if _, err := s.CheckOne(ctx, *p); err != nil {
		return nil, err
	}
	updated, err := s.repo.GetByID(ctx, id)
	if err != nil || updated == nil {
		return updated, err
	}
	if checks, err := s.repo.ListRecentChecks(ctx, id, 30); err == nil {
		updated.RecentChecks = checks
	}
	return updated, nil
}

func (s *ProbeService) Run(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.runDueChecks(ctx)
		}
	}
}

func (s *ProbeService) runDueChecks(ctx context.Context) {
	list, err := s.repo.List(ctx)
	if err != nil {
		return
	}
	now := time.Now().Unix()
	sem := make(chan struct{}, 6)
	var wg sync.WaitGroup
	for _, p := range list {
		if !p.Enabled {
			continue
		}
		if p.LastCheckedAt > 0 && now-p.LastCheckedAt < int64(p.IntervalSec) {
			continue
		}
		wg.Add(1)
		sem <- struct{}{}
		go func(probe domain.HTTPProbe) {
			defer wg.Done()
			defer func() { <-sem }()
			cctx, cancel := context.WithTimeout(ctx, time.Duration(probe.TimeoutSec+5)*time.Second)
			defer cancel()
			_, _ = s.CheckOne(cctx, probe)
		}(p)
	}
	wg.Wait()
}

func (s *ProbeService) CheckOne(ctx context.Context, p domain.HTTPProbe) (bool, error) {
	timeout := time.Duration(p.TimeoutSec) * time.Second
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	kind := p.Kind
	if kind == "" {
		kind = "http"
	}

	var up bool
	var code int
	var latencyMs int64
	var errMsg string
	var tlsExpiryAt int64

	switch kind {
	case "tcp":
		up, latencyMs, errMsg = checkTCP(ctx, p.URL, timeout)
	case "icmp":
		up, latencyMs, errMsg = checkICMP(ctx, p.URL, timeout)
	case "dns":
		up, latencyMs, errMsg = checkDNS(ctx, p.URL, p.DNSRecordType, p.Keyword, timeout)
	default:
		headers := s.decryptHeaders(p.HeadersEnc)
		var reqErr error
		up, code, latencyMs, errMsg, tlsExpiryAt, reqErr = checkHTTP(ctx, p, headers, timeout)
		if reqErr != nil {
			return false, reqErr
		}
	}

	if len(errMsg) > 200 {
		errMsg = errMsg[:200]
	}
	now := time.Now().Unix()

	if recErr := s.repo.RecordCheck(ctx, p.ID, up, code, latencyMs, errMsg, tlsExpiryAt, now); recErr != nil {
		return up, recErr
	}

	var handledDown, handledTLS bool
	if s.alerts != nil {
		handledDown, handledTLS = s.alerts.EvaluateProbeCheck(ctx, p, up, code, latencyMs, errMsg, tlsExpiryAt, now)
	}

	if s.bus != nil {
		if !handledDown && !up && p.LastStatus != "down" {
			s.bus.Publish(domain.Event{
				Type:      domain.EventAlertTriggered,
				Severity:  "critical",
				AgentName: p.Name,
				Metric:    "http_probe",
				Title:     fmt.Sprintf("[Sonde %s] Service indisponible", p.Name),
				Message:   fmt.Sprintf("%s (%s) est inaccessible : %s", p.URL, strings.ToUpper(kind), errMsg),
				Timestamp: now,
			})
		} else if !handledDown && up && p.LastStatus == "down" {
			detail := fmt.Sprintf("%d ms", latencyMs)
			if kind == "http" && code > 0 {
				detail = fmt.Sprintf("HTTP %d, %d ms", code, latencyMs)
			}
			s.bus.Publish(domain.Event{
				Type:      domain.EventAlertResolved,
				Severity:  "info",
				AgentName: p.Name,
				Metric:    "http_probe",
				Title:     fmt.Sprintf("[Sonde %s] Service rétabli", p.Name),
				Message:   fmt.Sprintf("%s répond à nouveau (%s)", p.URL, detail),
				Timestamp: now,
			})
		}

		// Alerte expiration certificat TLS par défaut (au plus 1 fois / 24h) si aucune règle probe_tls_expiry n'est définie
		if !handledTLS && up && tlsExpiryAt > 0 && p.TLSWarnDays > 0 {
			daysLeft := int((tlsExpiryAt - now) / 86400)
			if daysLeft <= p.TLSWarnDays {
				s.mu.Lock()
				lastWarn := s.tlsWarnedAt[p.ID]
				shouldWarn := now-lastWarn >= 86400
				if shouldWarn {
					s.tlsWarnedAt[p.ID] = now
				}
				s.mu.Unlock()
				if shouldWarn {
					sev := "warning"
					if daysLeft <= 3 {
						sev = "critical"
					}
					s.bus.Publish(domain.Event{
						Type:      domain.EventAlertTriggered,
						Severity:  sev,
						AgentName: p.Name,
						Metric:    "tls_expiry",
						Title:     fmt.Sprintf("[SSL %s] Certificat expire bientôt", p.Name),
						Message:   fmt.Sprintf("Le certificat TLS de %s expire dans %d jour(s).", p.URL, daysLeft),
						Timestamp: now,
					})
				}
			}
		}
	}

	return up, nil
}

func checkHTTP(ctx context.Context, p domain.HTTPProbe, headers map[string]string, timeout time.Duration) (up bool, code int, latencyMs int64, errMsg string, tlsExpiryAt int64, reqErr error) {
	client := &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12},
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.URL, nil)
	if err != nil {
		return false, 0, 0, "", 0, err
	}
	req.Header.Set("User-Agent", "MoeNito-Probe/1.1")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	start := time.Now()
	resp, err := client.Do(req)
	latencyMs = time.Since(start).Milliseconds()

	if err != nil {
		return false, 0, latencyMs, err.Error(), 0, nil
	}
	defer resp.Body.Close()

	var bodyStr string
	if p.Keyword != "" {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
		bodyStr = string(b)
	} else {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	}

	code = resp.StatusCode
	if p.ExpectedStatus == 0 {
		up = code >= 200 && code < 400
	} else {
		up = code == p.ExpectedStatus
	}
	if !up {
		errMsg = fmt.Sprintf("HTTP %d (attendu %d)", code, p.ExpectedStatus)
	} else if p.Keyword != "" && !strings.Contains(bodyStr, p.Keyword) {
		up = false
		errMsg = fmt.Sprintf("Mot-clé %q introuvable dans la réponse", p.Keyword)
	}

	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		tlsExpiryAt = resp.TLS.PeerCertificates[0].NotAfter.Unix()
	}
	return up, code, latencyMs, errMsg, tlsExpiryAt, nil
}

func checkTCP(ctx context.Context, target string, timeout time.Duration) (bool, int64, string) {
	d := net.Dialer{Timeout: timeout}
	start := time.Now()
	conn, err := d.DialContext(ctx, "tcp", target)
	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		return false, latencyMs, err.Error()
	}
	_ = conn.Close()
	return true, latencyMs, ""
}

func checkICMP(ctx context.Context, target string, timeout time.Duration) (bool, int64, string) {
	ms, err := icmpEchoPing(ctx, target, timeout)
	if err != nil {
		return false, 0, err.Error()
	}
	return true, ms, ""
}

func checkDNS(ctx context.Context, host, recordType, keyword string, timeout time.Duration) (bool, int64, string) {
	dctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	res := &net.Resolver{}
	start := time.Now()

	var values []string
	var err error
	switch strings.ToUpper(recordType) {
	case "AAAA":
		var ips []net.IP
		ips, err = res.LookupIP(dctx, "ip6", host)
		for _, ip := range ips {
			values = append(values, ip.String())
		}
	case "CNAME":
		var cname string
		cname, err = res.LookupCNAME(dctx, host)
		if err == nil && cname != "" {
			values = append(values, cname)
		}
	case "MX":
		var mxs []*net.MX
		mxs, err = res.LookupMX(dctx, host)
		for _, mx := range mxs {
			values = append(values, mx.Host)
		}
	case "TXT":
		values, err = res.LookupTXT(dctx, host)
	case "NS":
		var nss []*net.NS
		nss, err = res.LookupNS(dctx, host)
		for _, ns := range nss {
			values = append(values, ns.Host)
		}
	default: // "A"
		var ips []net.IP
		ips, err = res.LookupIP(dctx, "ip4", host)
		for _, ip := range ips {
			values = append(values, ip.String())
		}
	}

	latencyMs := time.Since(start).Milliseconds()
	if err != nil {
		return false, latencyMs, err.Error()
	}
	if len(values) == 0 {
		return false, latencyMs, fmt.Sprintf("aucun enregistrement DNS %s trouvé", recordType)
	}
	if keyword != "" {
		kw := strings.ToLower(keyword)
		matched := false
		for _, v := range values {
			if strings.Contains(strings.ToLower(v), kw) {
				matched = true
				break
			}
		}
		if !matched {
			return false, latencyMs, fmt.Sprintf("enregistrement %s ne contient pas %q", recordType, keyword)
		}
	}
	return true, latencyMs, ""
}

func (s *ProbeService) PurgeOldChecks(ctx context.Context, cutoff int64) error {
	return s.repo.PurgeOldChecks(ctx, cutoff)
}
