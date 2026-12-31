package handler

import (
	"errors"
	"net/http"

	"moenito/hub/internal/config"
	"moenito/hub/internal/service"
)

type AuthHandler struct {
	auth    *service.AuthService
	oidc    *service.OIDCService
	cfg     *config.Config
	version string
	limiter *loginLimiter
}

func NewAuthHandler(auth *service.AuthService, cfg *config.Config, version string) *AuthHandler {
	return &AuthHandler{auth: auth, cfg: cfg, version: version, limiter: newLoginLimiter()}
}

func (h *AuthHandler) SetOIDC(oidc *service.OIDCService) {
	h.oidc = oidc
}

func (h *AuthHandler) Status(w http.ResponseWriter, r *http.Request) {
	needsSetup, err := h.auth.NeedsSetup(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Erreur interne")
		return
	}
	var user any
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		if u, err := h.auth.Authenticate(r.Context(), c.Value); err == nil && u != nil {
			user = u
		}
	}
	var oidcEnabled bool
	var oidcProvider string
	if h.oidc != nil {
		ocfg, _ := h.oidc.GetConfig(r.Context())
		oidcEnabled = ocfg.Enabled && ocfg.IssuerURL != "" && ocfg.ClientID != ""
		oidcProvider = ocfg.ProviderName
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"needs_setup":         needsSetup,
		"setup_code_required": needsSetup && h.auth.SetupCodeRequired(),
		"authenticated":       user != nil,
		"user":                user,
		"version":             h.version,
		"oidc_enabled":        oidcEnabled,
		"oidc_provider_name":  oidcProvider,
	})
}

func (h *AuthHandler) Setup(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, h.cfg.TrustProxy)
	if !h.limiter.allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, réessayez dans 15 minutes")
		return
	}
	var body struct {
		Username  string `json:"username"`
		Password  string `json:"password"`
		SetupCode string `json:"setup_code"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	u, token, err := h.auth.SetupAdmin(r.Context(), body.Username, body.Password, body.SetupCode, ip, r.UserAgent())
	if err != nil {
		switch {
		case errors.Is(err, service.ErrAlreadySetup):
			writeErr(w, http.StatusConflict, "Le compte administrateur existe déjà")
		case errors.Is(err, service.ErrInvalidSetupCode):
			h.limiter.fail(ip)
			writeErr(w, http.StatusForbidden, "Code d'installation incorrect (consultez les logs Docker du Hub)")
		case errors.Is(err, service.ErrWeakPassword):
			writeErr(w, http.StatusBadRequest, "Le mot de passe doit contenir au moins 10 caractères")
		case errors.Is(err, service.ErrInvalidUsername):
			writeErr(w, http.StatusBadRequest, "Nom d'utilisateur invalide (2 à 48 caractères)")
		default:
			writeErr(w, http.StatusInternalServerError, "Création impossible")
		}
		return
	}
	h.limiter.reset(ip)
	setSessionCookie(w, r, h.cfg, token)
	writeJSON(w, http.StatusCreated, map[string]any{"user": u})
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, h.cfg.TrustProxy)
	if !h.limiter.allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, réessayez dans 15 minutes")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		TOTPCode string `json:"totp_code"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	u, token, err := h.auth.Login(r.Context(), body.Username, body.Password, body.TOTPCode, ip, r.UserAgent())
	if err != nil {
		if errors.Is(err, service.ErrTOTPUnavailable) {
			writeErr(w, http.StatusServiceUnavailable, "Vérification 2FA indisponible")
			return
		}
		if errors.Is(err, service.ErrTOTPRequired) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         "Code 2FA requis",
				"totp_required": true,
			})
			return
		}
		h.limiter.fail(ip)
		if errors.Is(err, service.ErrInvalidTOTP) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{
				"error":         "Code 2FA invalide",
				"totp_required": true,
			})
			return
		}
		writeErr(w, http.StatusUnauthorized, "Identifiants incorrects")
		return
	}
	h.limiter.reset(ip)
	setSessionCookie(w, r, h.cfg, token)
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, h.cfg.TrustProxy)
	if !h.limiter.allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, réessayez dans 15 minutes")
		return
	}
	var body struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	rawTok := ""
	if c, err := r.Cookie(sessionCookieName); err == nil {
		rawTok = c.Value
	}
	if err := h.auth.ChangePassword(r.Context(), body.CurrentPassword, body.NewPassword, rawTok); err != nil {
		switch {
		case errors.Is(err, service.ErrWeakPassword):
			writeErr(w, http.StatusBadRequest, "Le nouveau mot de passe doit contenir au moins 10 caractères")
		case errors.Is(err, service.ErrInvalidCredentials):
			h.limiter.fail(ip)
			writeErr(w, http.StatusUnauthorized, "Mot de passe actuel incorrect")
		default:
			writeErr(w, http.StatusInternalServerError, "Modification impossible")
		}
		return
	}
	h.limiter.reset(ip)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AuthHandler) TOTPStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"enabled": h.auth.TOTPEnabled(r.Context())})
}

func (h *AuthHandler) TOTPSetup(w http.ResponseWriter, r *http.Request) {
	secret, uri, err := h.auth.BeginTOTPSetup(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "Configuration 2FA impossible")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": secret, "uri": uri})
}

func (h *AuthHandler) TOTPEnable(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, h.cfg.TrustProxy)
	if !h.limiter.allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, réessayez dans 15 minutes")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	backupCodes, err := h.auth.ConfirmTOTPEnable(r.Context(), body.Code)
	if err != nil {
		h.limiter.fail(ip)
		writeErr(w, http.StatusBadRequest, "Code 2FA invalide")
		return
	}
	h.limiter.reset(ip)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "backup_codes": backupCodes})
}

func (h *AuthHandler) TOTPDisable(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r, h.cfg.TrustProxy)
	if !h.limiter.allow(ip) {
		writeErr(w, http.StatusTooManyRequests, "Trop de tentatives, réessayez dans 15 minutes")
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body, 4<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	if err := h.auth.DisableTOTP(r.Context(), body.Password); err != nil {
		h.limiter.fail(ip)
		writeErr(w, http.StatusUnauthorized, "Mot de passe incorrect")
		return
	}
	h.limiter.reset(ip)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		_ = h.auth.Logout(r.Context(), c.Value)
	}
	clearSessionCookie(w, r, h.cfg)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
