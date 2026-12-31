package handler

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/config"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
	"moenito/hub/internal/service/notifiers"
)

var allowedSettingKeys = map[string]bool{
	"instance_name":      true,
	"ui_theme":           true,
	"ui_bg":              true,
	"ui_accent":          true,
	"ui_density":         true,
	"ui_net_unit":        true,
	"ui_temp_unit":       true,
	"security_enabled":   true,
	"security_fail2ban":  true,
	"security_firewall":  true,
	"security_ports":     true,
	"insights_enabled":   true,
	"insights_temps":     true,
	"insights_processes": true,
	"insights_services":  true,
}

type SettingsHandler struct {
	repo             *repository.SettingsRepo
	agents           *repository.AgentRepo
	alerts           *service.AlertService
	db               *sql.DB
	state            *hubstate.Registry
	cfg              *config.Config
	cipher           *notifiers.SecretCipher
	dispatcher       *notifiers.ChannelDispatcher
	onAgentsImported func()
	backupMu         sync.Mutex
}

func NewSettingsHandler(repo *repository.SettingsRepo, agents *repository.AgentRepo, alerts *service.AlertService, db *sql.DB, state *hubstate.Registry, cfg *config.Config, cipher *notifiers.SecretCipher, dispatcher *notifiers.ChannelDispatcher) *SettingsHandler {
	return &SettingsHandler{repo: repo, agents: agents, alerts: alerts, db: db, state: state, cfg: cfg, cipher: cipher, dispatcher: dispatcher}
}

func (h *SettingsHandler) SetOnAgentsImported(fn func()) {
	h.onAgentsImported = fn
}

type exportedAgent struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	TokenHash    string   `json:"token_hash"`
	TokenPrefix  string   `json:"token_prefix"`
	Hostname     string   `json:"hostname,omitempty"`
	OS           string   `json:"os,omitempty"`
	Arch         string   `json:"arch,omitempty"`
	Kernel       string   `json:"kernel,omitempty"`
	CPUCores     int      `json:"cpu_cores,omitempty"`
	MemTotal     uint64   `json:"mem_total,omitempty"`
	AgentVersion string   `json:"agent_version,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
	CreatedAt    int64    `json:"created_at,omitempty"`
}

type exportedChannel struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	Config    string   `json:"config_json"`
	HasSecret bool     `json:"has_secret"`
	Secret    string   `json:"secret,omitempty"`
	Events    []string `json:"events"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
}

type configBackupPayload struct {
	ExportedAt string                     `json:"exported_at"`
	Settings   map[string]json.RawMessage `json:"settings"`
	Agents     []exportedAgent            `json:"agents"`
	AlertRules []domain.AlertRule         `json:"alert_rules"`
	Channels   []exportedChannel          `json:"channels"`
}

func (h *SettingsHandler) Get(w http.ResponseWriter, r *http.Request) {
	all, err := h.repo.GetAll(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les réglages")
		return
	}
	// Ne jamais exposer les secrets TOTP internes dans /api/v1/settings
	stripInternalSettings(all)

	channels, err := h.repo.ListChannels(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Impossible de lire les canaux")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"settings": all,
		"channels": channels,
		"retention": map[string]any{
			"raw_hours": int(h.cfg.RetentionRaw.Hours()),
			"5m_days":   int(h.cfg.Retention5m.Hours() / 24),
			"1h_days":   int(h.cfg.Retention1h.Hours() / 24),
		},
	})
}

func (h *SettingsHandler) Update(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decodeJSON(r, &body, 32<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	now := time.Now().Unix()
	for k, v := range body {
		if !allowedSettingKeys[k] {
			continue
		}
		if err := h.repo.Set(r.Context(), k, v, now); err != nil {
			writeErr(w, http.StatusInternalServerError, "Enregistrement impossible")
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *SettingsHandler) ExportConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &req, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if len(req.Password) < backupMinPasswordLen {
		writeErr(w, http.StatusBadRequest, "Le mot de passe de sauvegarde doit contenir au moins 8 caractères")
		return
	}

	all, err := h.repo.GetAll(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Export impossible")
		return
	}
	stripInternalSettings(all)

	channelsWithSec, _ := h.repo.ListChannelsWithSecrets(r.Context())
	exportedChannels := make([]exportedChannel, 0, len(channelsWithSec))
	for _, item := range channelsWithSec {
		ec := exportedChannel{
			ID:        item.Channel.ID,
			Kind:      item.Channel.Kind,
			Name:      item.Channel.Name,
			Enabled:   item.Channel.Enabled,
			Config:    item.Channel.Config,
			HasSecret: item.Channel.HasSecret,
			Events:    item.Channel.Events,
			CreatedAt: item.Channel.CreatedAt,
			UpdatedAt: item.Channel.UpdatedAt,
		}
		if item.SecretEnc != "" && h.cipher != nil {
			if plain, err := h.cipher.Decrypt(item.Channel.ID, item.SecretEnc); err == nil {
				ec.Secret = plain
			} else {
				slog.Warn("config export channel secret decrypt failed", "id", item.Channel.ID, "error", err)
			}
		}
		exportedChannels = append(exportedChannels, ec)
	}

	var rules []domain.AlertRule
	if h.alerts != nil {
		rules, _ = h.alerts.ListRules(r.Context())
	}
	exportedAgents := make([]exportedAgent, 0)
	if h.agents != nil {
		if list, err := h.agents.List(r.Context()); err == nil {
			for _, a := range list {
				exportedAgents = append(exportedAgents, exportedAgent{
					ID:           a.ID,
					Name:         a.Name,
					TokenHash:    a.TokenHash,
					TokenPrefix:  a.TokenPrefix,
					Hostname:     a.Hostname,
					OS:           a.OS,
					Arch:         a.Arch,
					Kernel:       a.Kernel,
					CPUCores:     a.CPUCores,
					MemTotal:     a.MemTotal,
					AgentVersion: a.AgentVersion,
					Capabilities: a.Capabilities,
					CreatedAt:    a.CreatedAt,
				})
			}
		}
	}

	payload := configBackupPayload{
		ExportedAt: time.Now().UTC().Format(time.RFC3339),
		Settings:   all,
		Agents:     exportedAgents,
		AlertRules: rules,
		Channels:   exportedChannels,
	}
	plainJSON, err := json.Marshal(payload)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Sérialisation impossible")
		return
	}
	defer zeroBytes(plainJSON)

	env, err := encryptBackupPayload(plainJSON, req.Password)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="moenito-backup-%s.moenito"`, time.Now().Format("20060102-150405")))
	w.WriteHeader(http.StatusOK)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(env)
}

func (h *SettingsHandler) ImportConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string                   `json:"password"`
		Backup   *encryptedBackupEnvelope `json:"backup"`
	}
	if err := decodeJSON(r, &req, 2<<20); err != nil {
		writeErr(w, http.StatusBadRequest, "Fichier de sauvegarde JSON invalide")
		return
	}
	plainJSON, err := decryptBackupPayload(req.Backup, req.Password)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	defer zeroBytes(plainJSON)

	var payload struct {
		ExportedAt string             `json:"exported_at"`
		Settings   map[string]any     `json:"settings"`
		Agents     []exportedAgent    `json:"agents"`
		AlertRules []domain.AlertRule `json:"alert_rules"`
		Channels   []exportedChannel  `json:"channels"`
	}
	if err := json.Unmarshal(plainJSON, &payload); err != nil {
		writeErr(w, http.StatusBadRequest, "Contenu de sauvegarde invalide")
		return
	}
	if payload.Settings == nil && payload.Agents == nil && payload.AlertRules == nil && payload.Channels == nil {
		writeErr(w, http.StatusBadRequest, "Le fichier ne contient aucune configuration MoeNito")
		return
	}

	now := time.Now().Unix()
	settingsImported := 0
	for k, v := range payload.Settings {
		if !allowedSettingKeys[k] {
			continue
		}
		if err := h.repo.Set(r.Context(), k, v, now); err != nil {
			slog.Error("config import setting failed", "key", k, "error", err)
			writeErr(w, http.StatusInternalServerError, "Impossible de restaurer les réglages")
			return
		}
		settingsImported++
	}

	agentsImported := 0
	agentsSkipped := 0
	if h.agents != nil {
		for _, ag := range payload.Agents {
			id := strings.TrimSpace(ag.ID)
			name := strings.TrimSpace(ag.Name)
			tokenHash := strings.TrimSpace(ag.TokenHash)
			if id == "" || len(id) > 64 || name == "" || len(name) > 64 || len(tokenHash) != 64 {
				agentsSkipped++
				continue
			}
			if _, err := hex.DecodeString(tokenHash); err != nil {
				agentsSkipped++
				continue
			}
			if existing, err := h.agents.GetByID(r.Context(), id); err != nil || existing != nil {
				agentsSkipped++
				continue
			}
			if existing, err := h.agents.GetByTokenHash(r.Context(), tokenHash); err != nil || existing != nil {
				agentsSkipped++
				continue
			}
			tokenPrefix := strings.TrimSpace(ag.TokenPrefix)
			if tokenPrefix == "" {
				tokenPrefix = "mnt_…"
			}
			caps := ag.Capabilities
			if caps == nil {
				caps = []string{}
			}
			createdAt := ag.CreatedAt
			if createdAt <= 0 {
				createdAt = now
			}
			status := "pending"
			if strings.TrimSpace(ag.Hostname) != "" {
				status = "offline"
			}
			if err := h.agents.Create(r.Context(), domain.Agent{
				ID:           id,
				Name:         name,
				TokenHash:    tokenHash,
				TokenPrefix:  tokenPrefix,
				Hostname:     strings.TrimSpace(ag.Hostname),
				OS:           strings.TrimSpace(ag.OS),
				Arch:         strings.TrimSpace(ag.Arch),
				Kernel:       strings.TrimSpace(ag.Kernel),
				CPUCores:     ag.CPUCores,
				MemTotal:     ag.MemTotal,
				AgentVersion: strings.TrimSpace(ag.AgentVersion),
				Capabilities: caps,
				Status:       status,
				CreatedAt:    createdAt,
				UpdatedAt:    now,
			}); err != nil {
				slog.Error("config import agent failed", "id", id, "error", err)
				agentsSkipped++
				continue
			}
			agentsImported++
		}
	}
	if agentsImported > 0 && h.onAgentsImported != nil {
		h.onAgentsImported()
	}

	rulesImported := 0
	rulesSkipped := 0
	if h.alerts != nil {
		for _, ru := range payload.AlertRules {
			ok, err := h.alerts.ImportRule(r.Context(), ru)
			if err != nil {
				rulesSkipped++
				continue
			}
			if ok {
				rulesImported++
			} else {
				rulesSkipped++
			}
		}
	}

	channelsImported := 0
	channelsSkipped := 0
	channelsNeedSecret := 0
	for _, ch := range payload.Channels {
		switch ch.Kind {
		case "log", "gotify", "ntfy", "discord", "telegram", "webhook", "smtp":
		default:
			channelsSkipped++
			continue
		}
		ch.Name = strings.TrimSpace(ch.Name)
		if ch.Name == "" || len(ch.Name) > 64 {
			channelsSkipped++
			continue
		}
		if ch.Config == "" {
			ch.Config = "{}"
		}
		if ch.Kind != "log" {
			var chCfg notifiers.ChannelConfig
			if err := json.Unmarshal([]byte(ch.Config), &chCfg); err != nil {
				channelsSkipped++
				continue
			}
			if ch.Kind == "telegram" {
				if strings.TrimSpace(chCfg.ChatID) == "" {
					channelsSkipped++
					continue
				}
				if strings.TrimSpace(chCfg.URL) != "" {
					if err := notifiers.ValidateChannelURL(chCfg.URL); err != nil {
						channelsSkipped++
						continue
					}
				}
			} else if ch.Kind == "smtp" {
				if _, err := notifiers.ValidateSMTPConfig(chCfg); err != nil {
					channelsSkipped++
					continue
				}
			} else if err := notifiers.ValidateChannelURL(chCfg.URL); err != nil {
				channelsSkipped++
				continue
			}
		}
		ch.ID = strings.TrimSpace(ch.ID)
		var existingSecretEnc string
		var createdAt int64
		if ch.ID != "" {
			if prev, err := h.repo.GetChannelWithSecret(r.Context(), ch.ID); err == nil && prev != nil {
				existingSecretEnc = prev.SecretEnc
				createdAt = prev.Channel.CreatedAt
			}
		} else {
			b := make([]byte, 8)
			_, _ = rand.Read(b)
			ch.ID = hex.EncodeToString(b)
		}
		if len(ch.Events) == 0 {
			ch.Events = []string{"alert.triggered", "alert.resolved", "agent.offline", "agent.online"}
		}
		if createdAt == 0 {
			if ch.CreatedAt > 0 {
				createdAt = ch.CreatedAt
			} else {
				createdAt = now
			}
		}
		secretEnc := existingSecretEnc
		if plainSecret := strings.TrimSpace(ch.Secret); plainSecret != "" && h.cipher != nil {
			if enc, err := h.cipher.Encrypt(ch.ID, plainSecret); err == nil {
				secretEnc = enc
			} else {
				slog.Error("config import channel secret encrypt failed", "id", ch.ID, "error", err)
			}
		}
		needSecret := (ch.HasSecret || ch.Kind == "gotify" || ch.Kind == "telegram") && secretEnc == ""
		if needSecret {
			channelsNeedSecret++
			if ch.Kind == "gotify" || ch.Kind == "telegram" {
				ch.Enabled = false
			}
		}
		domCh := domain.NotificationChannel{
			ID:        ch.ID,
			Kind:      ch.Kind,
			Name:      ch.Name,
			Enabled:   ch.Enabled,
			Config:    ch.Config,
			HasSecret: secretEnc != "",
			Events:    ch.Events,
			CreatedAt: createdAt,
			UpdatedAt: now,
		}
		if err := h.repo.SaveChannel(r.Context(), domCh, secretEnc); err != nil {
			slog.Error("config import channel failed", "id", ch.ID, "error", err)
			channelsSkipped++
			continue
		}
		channelsImported++
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                   true,
		"settings_imported":    settingsImported,
		"agents_imported":      agentsImported,
		"agents_skipped":       agentsSkipped,
		"rules_imported":       rulesImported,
		"rules_skipped":        rulesSkipped,
		"channels_imported":    channelsImported,
		"channels_skipped":     channelsSkipped,
		"channels_need_secret": channelsNeedSecret,
	})
}

func stripInternalSettings(all map[string]json.RawMessage) {
	delete(all, "admin_totp_secret")
	delete(all, "admin_totp_pending")
	delete(all, "admin_totp_last_step")
	delete(all, "admin_totp_backup_codes")
}

func (h *SettingsHandler) BackupDB(w http.ResponseWriter, r *http.Request) {
	if h.db == nil {
		writeErr(w, http.StatusInternalServerError, "Base de données indisponible")
		return
	}
	if !h.backupMu.TryLock() {
		writeErr(w, http.StatusTooManyRequests, "Une sauvegarde est déjà en cours")
		return
	}
	defer h.backupMu.Unlock()

	b := make([]byte, 8)
	_, _ = rand.Read(b)
	backupDir := os.TempDir()
	if h.cfg != nil && strings.TrimSpace(h.cfg.DataDir) != "" {
		if info, err := os.Stat(h.cfg.DataDir); err == nil && info.IsDir() {
			backupDir = h.cfg.DataDir
		}
	}
	tmpPath := filepath.Join(backupDir, ".moenito-backup-"+hex.EncodeToString(b)+".db")
	defer os.Remove(tmpPath)

	if _, err := h.db.ExecContext(r.Context(), `VACUUM INTO ?`, tmpPath); err != nil {
		slog.Error("sqlite backup failed", "path", tmpPath, "error", err)
		writeErr(w, http.StatusInternalServerError, "Impossible de créer la sauvegarde SQLite")
		return
	}
	f, err := os.Open(tmpPath)
	if err != nil {
		slog.Error("sqlite backup open failed", "path", tmpPath, "error", err)
		writeErr(w, http.StatusInternalServerError, "Lecture de la sauvegarde impossible")
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/x-sqlite3")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="moenito-backup-%s.db"`, time.Now().Format("20060102-150405")))
	w.WriteHeader(http.StatusOK)
	_, _ = io.Copy(w, f)
}

func (h *SettingsHandler) SaveChannel(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ID      string   `json:"id"`
		Kind    string   `json:"kind"`
		Name    string   `json:"name"`
		Enabled bool     `json:"enabled"`
		Config  string   `json:"config_json"`
		Secret  string   `json:"secret"`
		Events  []string `json:"events"`
	}
	if err := decodeJSON(r, &body, 16<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	switch body.Kind {
	case "log", "gotify", "ntfy", "discord", "telegram", "webhook", "smtp":
	default:
		writeErr(w, http.StatusBadRequest, "Type de canal non supporté")
		return
	}
	name := strings.TrimSpace(body.Name)
	if name == "" || len(name) > 64 {
		writeErr(w, http.StatusBadRequest, "Nom du canal invalide")
		return
	}
	id := strings.TrimSpace(body.ID)
	var existingSecretEnc string
	var createdAt int64
	if id != "" {
		if prev, err := h.repo.GetChannelWithSecret(r.Context(), id); err == nil && prev != nil {
			existingSecretEnc = prev.SecretEnc
			createdAt = prev.Channel.CreatedAt
		}
	} else {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		id = hex.EncodeToString(b)
	}
	if body.Config == "" {
		body.Config = "{}"
	}
	if body.Kind != "log" {
		var chCfg notifiers.ChannelConfig
		if err := json.Unmarshal([]byte(body.Config), &chCfg); err != nil {
			writeErr(w, http.StatusBadRequest, "Configuration JSON invalide")
			return
		}
		if body.Kind == "telegram" {
			if strings.TrimSpace(chCfg.ChatID) == "" {
				writeErr(w, http.StatusBadRequest, "L'identifiant de chat Telegram (chat_id) est requis")
				return
			}
			if strings.TrimSpace(chCfg.URL) != "" {
				if err := notifiers.ValidateChannelURL(chCfg.URL); err != nil {
					writeErr(w, http.StatusBadRequest, err.Error())
					return
				}
			}
		} else if body.Kind == "smtp" {
			if _, err := notifiers.ValidateSMTPConfig(chCfg); err != nil {
				writeErr(w, http.StatusBadRequest, err.Error())
				return
			}
		} else if err := notifiers.ValidateChannelURL(chCfg.URL); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	if len(body.Events) == 0 {
		body.Events = []string{"alert.triggered", "alert.resolved", "agent.offline", "agent.online"}
	}

	secretEnc := existingSecretEnc
	if strings.TrimSpace(body.Secret) != "" && h.cipher != nil {
		enc, err := h.cipher.Encrypt(id, strings.TrimSpace(body.Secret))
		if err != nil {
			writeErr(w, http.StatusInternalServerError, "Chiffrement du jeton impossible")
			return
		}
		secretEnc = enc
	}
	if body.Kind == "gotify" && secretEnc == "" {
		writeErr(w, http.StatusBadRequest, "Le jeton d'application Gotify est requis")
		return
	}
	if body.Kind == "telegram" && secretEnc == "" {
		writeErr(w, http.StatusBadRequest, "Le jeton de bot Telegram est requis")
		return
	}

	now := time.Now().Unix()
	if createdAt == 0 {
		createdAt = now
	}
	ch := domain.NotificationChannel{
		ID:        id,
		Kind:      body.Kind,
		Name:      name,
		Enabled:   body.Enabled,
		Config:    body.Config,
		HasSecret: secretEnc != "",
		Events:    body.Events,
		CreatedAt: createdAt,
		UpdatedAt: now,
	}
	if err := h.repo.SaveChannel(r.Context(), ch, secretEnc); err != nil {
		writeErr(w, http.StatusInternalServerError, "Enregistrement impossible")
		return
	}
	writeJSON(w, http.StatusOK, ch)
}

func (h *SettingsHandler) TestChannel(w http.ResponseWriter, r *http.Request) {
	if h.dispatcher == nil {
		writeErr(w, http.StatusInternalServerError, "Dispatcher de notifications indisponible")
		return
	}
	id := chi.URLParam(r, "id")
	if err := h.dispatcher.TestChannel(r.Context(), id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *SettingsHandler) DeleteChannel(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if err := h.repo.DeleteChannel(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, "Suppression impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// StreamSSE diffuse les métriques et changements de statut en temps réel au frontend.
func (h *SettingsHandler) StreamSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeErr(w, http.StatusInternalServerError, "SSE non supporté")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(": connected\n\n"))
	flusher.Flush()

	ch := h.state.Subscribe()
	defer h.state.Unsubscribe(ch)

	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case frame, ok := <-ch:
			if !ok {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			flusher.Flush()
		case <-ping.C:
			if _, err := w.Write([]byte(": ping\n\n")); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}
