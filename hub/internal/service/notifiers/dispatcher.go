package notifiers

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
)

// ChannelConfig représente les options stockées dans config_json.
type ChannelConfig struct {
	URL         string `json:"url,omitempty"`
	Priority    int    `json:"priority,omitempty"`
	ChatID      string `json:"chat_id,omitempty"`
	MinSeverity string `json:"min_severity,omitempty"` // "" | "warning" | "critical"
	SMTPHost    string `json:"smtp_host,omitempty"`
	SMTPPort    int    `json:"smtp_port,omitempty"`
	SMTPUser    string `json:"smtp_user,omitempty"`
	SMTPFrom    string `json:"smtp_from,omitempty"`
	SMTPTo      string `json:"smtp_to,omitempty"`
	SMTPTLS     string `json:"smtp_tls,omitempty"` // "starttls" | "tls" | "none"
}

func severityRank(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return 3
	case "warning":
		return 2
	default:
		return 1
	}
}

func channelSeverityMatches(cfgJSON, evSeverity string) bool {
	var cfg ChannelConfig
	if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil || cfg.MinSeverity == "" {
		return true
	}
	return severityRank(evSeverity) >= severityRank(cfg.MinSeverity)
}

// SecretCipher chiffre/déchiffre les jetons des canaux de notification (AES-256-GCM).
type SecretCipher struct {
	key []byte
}

// NewSecretCipher utilise MOENITO_SECRET_KEY si définie, sinon charge/génère une clé aléatoire
// persistée dans <dataDir>/.secret.key (0600). Aucune clé hardcodée dans le binaire.
func NewSecretCipher(dataDir, secretKey string) (*SecretCipher, error) {
	if seed := strings.TrimSpace(secretKey); seed != "" {
		sum := sha256.Sum256([]byte("moenito-notif-v1:" + seed))
		return &SecretCipher{key: sum[:]}, nil
	}
	if strings.TrimSpace(dataDir) == "" {
		k := make([]byte, 32)
		if _, err := rand.Read(k); err != nil {
			return nil, err
		}
		return &SecretCipher{key: k}, nil
	}
	keyPath := filepath.Join(dataDir, ".secret.key")
	raw, err := os.ReadFile(keyPath)
	if err == nil {
		key, decErr := base64.RawStdEncoding.DecodeString(strings.TrimSpace(string(raw)))
		if decErr != nil || len(key) != 32 {
			return nil, fmt.Errorf("fichier %s invalide ou corrompu (refus d'écrasement)", keyPath)
		}
		return &SecretCipher{key: key}, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("lecture %s impossible: %w", keyPath, err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, err
	}
	tmp := keyPath + ".tmp"
	if err := os.WriteFile(tmp, []byte(base64.RawStdEncoding.EncodeToString(key)+"\n"), 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(tmp, keyPath); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return &SecretCipher{key: key}, nil
}

// ValidateChannelURL valide une URL de notification et bloque les schémas dangereux / IP metadata cloud.
func ValidateChannelURL(rawURL string) error {
	return validateChannelURL(rawURL, false)
}

func validateChannelURL(rawURL string, allowLoopback bool) error {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("URL invalide (http:// ou https:// requis)")
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if isBlockedIPFor(ip, allowLoopback) {
			return errors.New("adresse IP interdite pour un canal de notification")
		}
	}
	return nil
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsMulticast() {
		return true
	}
	return false
}

func isBlockedIPFor(ip net.IP, allowLoopback bool) bool {
	if allowLoopback && ip != nil && ip.IsLoopback() {
		return false
	}
	return isBlockedIP(ip)
}

func (c *SecretCipher) Encrypt(channelID, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	ct := gcm.Seal(nil, nonce, []byte(plaintext), []byte("chan:"+channelID))
	return "v1:" + base64.RawStdEncoding.EncodeToString(nonce) + ":" + base64.RawStdEncoding.EncodeToString(ct), nil
}

func (c *SecretCipher) Decrypt(channelID, encoded string) (string, error) {
	if encoded == "" {
		return "", nil
	}
	parts := strings.Split(encoded, ":")
	if len(parts) != 3 || parts[0] != "v1" {
		return "", errors.New("format de secret invalide")
	}
	nonce, err := base64.RawStdEncoding.DecodeString(parts[1])
	if err != nil {
		return "", err
	}
	ct, err := base64.RawStdEncoding.DecodeString(parts[2])
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(c.key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(nonce) != gcm.NonceSize() {
		return "", errors.New("nonce invalide")
	}
	pt, err := gcm.Open(nil, nonce, ct, []byte("chan:"+channelID))
	if err != nil {
		return "", errors.New("déchiffrement du jeton impossible (vérifiez MOENITO_SECRET_KEY)")
	}
	return string(pt), nil
}

// ChannelDispatcher envoie les événements vers les canaux actifs configurés en base (Gotify, ntfy, Webhook).
type ChannelDispatcher struct {
	repo          *repository.SettingsRepo
	cipher        *SecretCipher
	client        *http.Client
	log           *slog.Logger
	allowLoopback bool
}

func NewChannelDispatcher(repo *repository.SettingsRepo, cipher *SecretCipher, log *slog.Logger) *ChannelDispatcher {
	d := &ChannelDispatcher{
		repo:   repo,
		cipher: cipher,
		log:    log,
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	tr := &http.Transport{
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, port, err := net.SplitHostPort(addr)
			if err != nil {
				return nil, err
			}
			ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
			if err != nil || len(ips) == 0 {
				return nil, errors.New("résolution DNS impossible")
			}
			for _, ipAddr := range ips {
				if isBlockedIPFor(ipAddr.IP, d.allowLoopback) {
					return nil, errors.New("connexion refusée vers une adresse IP réservée")
				}
			}
			return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
		},
	}
	d.client = &http.Client{
		Timeout:   8 * time.Second,
		Transport: tr,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return errors.New("redirections HTTP désactivées pour les notifications")
		},
	}
	return d
}

func (d *ChannelDispatcher) Name() string { return "channels" }

func (d *ChannelDispatcher) Notify(ctx context.Context, ev domain.Event) error {
	list, err := d.repo.ListChannelsWithSecrets(ctx)
	if err != nil {
		return err
	}
	var firstErr error
	for _, item := range list {
		if !item.Channel.Enabled || item.Channel.Kind == "log" {
			continue
		}
		if !eventMatches(item.Channel.Events, ev.Type) {
			continue
		}
		if !channelSeverityMatches(item.Channel.Config, ev.Severity) {
			continue
		}
		secret, decErr := d.cipher.Decrypt(item.Channel.ID, item.SecretEnc)
		if decErr != nil {
			d.log.Warn("decrypt channel secret failed", "channel", item.Channel.Name, "error", decErr)
			if firstErr == nil {
				firstErr = decErr
			}
			continue
		}
		if err := d.sendOne(ctx, item.Channel, secret, ev); err != nil {
			d.log.Warn("notification delivery failed", "kind", item.Channel.Kind, "channel", item.Channel.Name, "error", err)
			if firstErr == nil {
				firstErr = err
			}
		}
	}
	return firstErr
}

// TestChannel envoie une notification de test immédiate sur un canal précis.
func (d *ChannelDispatcher) TestChannel(ctx context.Context, channelID string) error {
	item, err := d.repo.GetChannelWithSecret(ctx, channelID)
	if err != nil {
		return errors.New("canal introuvable")
	}
	secret, err := d.cipher.Decrypt(item.Channel.ID, item.SecretEnc)
	if err != nil {
		return err
	}
	ev := domain.Event{
		Type:      domain.EventAlertTriggered,
		Severity:  "info",
		AgentName: "MoeNito",
		Title:     "Test de notification MoeNito",
		Message:   fmt.Sprintf("Le canal « %s » (%s) est correctement configuré !", item.Channel.Name, item.Channel.Kind),
		Timestamp: time.Now().Unix(),
	}
	return d.sendOne(ctx, item.Channel, secret, ev)
}

func (d *ChannelDispatcher) sendOne(ctx context.Context, ch domain.NotificationChannel, secret string, ev domain.Event) error {
	var cfg ChannelConfig
	_ = json.Unmarshal([]byte(ch.Config), &cfg)
	targetURL := strings.TrimRight(strings.TrimSpace(cfg.URL), "/")

	switch ch.Kind {
	case "gotify":
		if err := validateChannelURL(targetURL, d.allowLoopback); err != nil {
			return fmt.Errorf("Gotify : %w", err)
		}
		if strings.TrimSpace(secret) == "" {
			return errors.New("jeton d'application Gotify manquant")
		}
		prio := cfg.Priority
		if prio <= 0 {
			prio = 5
			if ev.Severity == "critical" || ev.Type == domain.EventAgentOffline {
				prio = 8
			}
		}
		title := ev.Title
		if title == "" {
			title = "MoeNito"
		}
		if ev.AgentName != "" && !strings.Contains(title, ev.AgentName) {
			title = fmt.Sprintf("[%s] %s", ev.AgentName, title)
		}
		payload, _ := json.Marshal(map[string]any{
			"title":    title,
			"message":  ev.Message,
			"priority": prio,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL+"/message", bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Gotify-Key", strings.TrimSpace(secret))
		return d.doReq(req, "Gotify")

	case "ntfy":
		if err := validateChannelURL(targetURL, d.allowLoopback); err != nil {
			return fmt.Errorf("ntfy : %w", err)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, strings.NewReader(ev.Message))
		if err != nil {
			return err
		}
		title := ev.Title
		if ev.AgentName != "" && !strings.Contains(title, ev.AgentName) {
			title = fmt.Sprintf("[%s] %s", ev.AgentName, title)
		}
		req.Header.Set("Title", title)
		if ev.Severity == "critical" || ev.Type == domain.EventAgentOffline {
			req.Header.Set("Priority", "high")
		}
		if strings.TrimSpace(secret) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(secret))
		}
		return d.doReq(req, "ntfy")

	case "discord":
		if err := validateChannelURL(targetURL, d.allowLoopback); err != nil {
			return fmt.Errorf("Discord : %w", err)
		}
		title := ev.Title
		if title == "" {
			title = "MoeNito"
		}
		if ev.AgentName != "" && !strings.Contains(title, ev.AgentName) {
			title = fmt.Sprintf("[%s] %s", ev.AgentName, title)
		}
		color := 0x7c3aed
		if ev.Severity == "critical" || ev.Type == domain.EventAgentOffline {
			color = 0xef4444
		} else if ev.Type == domain.EventAlertResolved || ev.Type == domain.EventAgentOnline {
			color = 0x10b981
		}
		payload, _ := json.Marshal(map[string]any{
			"embeds": []map[string]any{{
				"title":       title,
				"description": ev.Message,
				"color":       color,
			}},
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		return d.doReq(req, "Discord")

	case "telegram":
		botToken := strings.TrimSpace(secret)
		if botToken == "" {
			return errors.New("jeton de bot Telegram manquant")
		}
		chatID := strings.TrimSpace(cfg.ChatID)
		if chatID == "" {
			return errors.New("identifiant de chat Telegram (chat_id) manquant")
		}
		baseURL := targetURL
		if baseURL == "" {
			baseURL = "https://api.telegram.org"
		}
		if err := validateChannelURL(baseURL, d.allowLoopback); err != nil {
			return fmt.Errorf("Telegram : %w", err)
		}
		title := ev.Title
		if title == "" {
			title = "MoeNito"
		}
		if ev.AgentName != "" && !strings.Contains(title, ev.AgentName) {
			title = fmt.Sprintf("[%s] %s", ev.AgentName, title)
		}
		text := title
		if ev.Message != "" {
			text += "\n" + ev.Message
		}
		payload, _ := json.Marshal(map[string]any{
			"chat_id": chatID,
			"text":    text,
		})
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("%s/bot%s/sendMessage", baseURL, botToken), bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		return d.doReq(req, "Telegram")

	case "webhook":
		if err := validateChannelURL(targetURL, d.allowLoopback); err != nil {
			return fmt.Errorf("Webhook : %w", err)
		}
		payload, _ := json.Marshal(ev)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, targetURL, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		if strings.TrimSpace(secret) != "" {
			req.Header.Set("Authorization", "Bearer "+strings.TrimSpace(secret))
		}
		return d.doReq(req, "Webhook")

	case "smtp":
		return sendSMTPMail(cfg, secret, ev)

	case "log":
		d.log.Info("test log channel", "title", ev.Title, "message", ev.Message)
		return nil

	default:
		return fmt.Errorf("type de canal non supporté : %s", ch.Kind)
	}
}

func (d *ChannelDispatcher) doReq(req *http.Request, label string) error {
	resp, err := d.client.Do(req)
	if err != nil {
		return fmt.Errorf("%s injoignable : %w", label, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s a répondu HTTP %d", label, resp.StatusCode)
	}
	return nil
}

func eventMatches(configured []string, evType domain.EventType) bool {
	if len(configured) == 0 {
		return true
	}
	want := string(evType)
	for _, c := range configured {
		switch c {
		case want, "*":
			return true
		case "firing":
			if evType == domain.EventAlertTriggered {
				return true
			}
		case "resolved":
			if evType == domain.EventAlertResolved {
				return true
			}
		case "offline":
			if evType == domain.EventAgentOffline {
				return true
			}
		case "online":
			if evType == domain.EventAgentOnline {
				return true
			}
		}
	}
	return false
}
