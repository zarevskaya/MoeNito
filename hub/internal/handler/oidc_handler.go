package handler

import (
	"crypto/subtle"
	"net/http"
	"net/url"
	"strings"

	"moenito/hub/internal/config"
	"moenito/hub/internal/service"
)

const oidcStateCookieName = "moenito_oidc_state"

type OIDCHandler struct {
	oidc *service.OIDCService
	auth *service.AuthService
	cfg  *config.Config
}

func NewOIDCHandler(oidc *service.OIDCService, auth *service.AuthService, cfg *config.Config) *OIDCHandler {
	return &OIDCHandler{oidc: oidc, auth: auth, cfg: cfg}
}

func (h *OIDCHandler) callbackURL(r *http.Request) string {
	scheme := "http"
	if isHTTPS(r, h.cfg) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/api/v1/auth/oidc/callback"
}

func (h *OIDCHandler) GetConfig(w http.ResponseWriter, r *http.Request) {
	cfg, _ := h.oidc.GetConfig(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"config":       cfg,
		"redirect_uri": h.callbackURL(r),
	})
}

func (h *OIDCHandler) UpdateConfig(w http.ResponseWriter, r *http.Request) {
	var body service.OIDCConfigInput
	if err := decodeJSON(r, &body, 8<<10); err != nil {
		writeErr(w, http.StatusBadRequest, "Requête JSON invalide")
		return
	}
	cfg, err := h.oidc.SaveConfig(r.Context(), body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"config":       cfg,
		"redirect_uri": h.callbackURL(r),
	})
}

func (h *OIDCHandler) Login(w http.ResponseWriter, r *http.Request) {
	authURL, state, err := h.oidc.BeginLogin(r.Context(), h.callbackURL(r))
	if err != nil {
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(err.Error()), http.StatusFound)
		return
	}
	secure := h.cfg.CookieSecure || isHTTPS(r, h.cfg)
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookieName,
		Value:    state,
		Path:     "/api/v1/auth/oidc/callback",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   600,
	})
	http.Redirect(w, r, authURL, http.StatusFound)
}

func (h *OIDCHandler) Callback(w http.ResponseWriter, r *http.Request) {
	secure := h.cfg.CookieSecure || isHTTPS(r, h.cfg)
	// Efface toujours le cookie state immédiatement
	http.SetCookie(w, &http.Cookie{
		Name:     oidcStateCookieName,
		Value:    "",
		Path:     "/api/v1/auth/oidc/callback",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})

	if errParam := strings.TrimSpace(r.URL.Query().Get("error")); errParam != "" {
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("Authentification SSO annulée ou refusée ("+errParam+")"), http.StatusFound)
		return
	}
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	c, err := r.Cookie(oidcStateCookieName)
	if err != nil || state == "" || code == "" || subtle.ConstantTimeCompare([]byte(c.Value), []byte(state)) != 1 {
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("État OIDC invalide (CSRF)"), http.StatusFound)
		return
	}

	if _, err := h.oidc.CompleteLogin(r.Context(), state, code); err != nil {
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape(err.Error()), http.StatusFound)
		return
	}

	ip := clientIP(r, h.cfg.TrustProxy)
	_, token, err := h.auth.CreateAdminSession(r.Context(), ip, r.UserAgent())
	if err != nil {
		http.Redirect(w, r, "/?oidc_error="+url.QueryEscape("Impossible de créer la session admin"), http.StatusFound)
		return
	}
	setSessionCookie(w, r, h.cfg, token)
	http.Redirect(w, r, "/", http.StatusFound)
}
