package handler

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/config"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

const sessionCookieName = "moenito_session"

type ctxKey string

const userCtxKey ctxKey = "user"

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any, maxBytes int64) error {
	if maxBytes <= 0 {
		maxBytes = 64 << 10
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, maxBytes))
	return dec.Decode(dst)
}

func clientIP(r *http.Request, trustProxy bool) string {
	if trustProxy {
		// X-Real-IP est généralement écrasé par le reverse proxy de confiance.
		if xr := strings.TrimSpace(r.Header.Get("X-Real-IP")); xr != "" {
			return xr
		}
		// Sur X-Forwarded-For, prendre la dernière entrée (ajoutée par le proxy de confiance),
		// jamais la première qui est librement forgeable par le client.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				if ip := strings.TrimSpace(parts[i]); ip != "" {
					return ip
				}
			}
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func securityHeaders(cfg *config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Content-Type-Options", "nosniff")
			w.Header().Set("X-Frame-Options", "DENY")
			w.Header().Set("Referrer-Policy", "no-referrer")
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'")
			if isHTTPS(r, cfg) {
				w.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
			}
			next.ServeHTTP(w, r)
		})
	}
}

func csrfCheck(cfg *config.Config) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
				next.ServeHTTP(w, r)
				return
			}
			secFetch := strings.TrimSpace(r.Header.Get("Sec-Fetch-Site"))
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				origin = strings.TrimSpace(r.Header.Get("Referer"))
			}
			if origin != "" {
				u, err := url.Parse(origin)
				if err != nil {
					writeErr(w, http.StatusForbidden, "Origine invalide")
					return
				}
				if cfg.AllowedOrigin != "" && strings.EqualFold(u.Scheme+"://"+u.Host, strings.TrimRight(cfg.AllowedOrigin, "/")) {
					next.ServeHTTP(w, r)
					return
				}
				if strings.EqualFold(secFetch, "cross-site") {
					writeErr(w, http.StatusForbidden, "Requête cross-site refusée")
					return
				}
				expectedScheme := "http"
				if isHTTPS(r, cfg) {
					expectedScheme = "https"
				}
				if !strings.EqualFold(u.Scheme, expectedScheme) || !strings.EqualFold(u.Host, r.Host) {
					writeErr(w, http.StatusForbidden, "Origine refusée")
					return
				}
				next.ServeHTTP(w, r)
				return
			}
			if strings.EqualFold(secFetch, "cross-site") {
				writeErr(w, http.StatusForbidden, "Requête cross-site refusée")
				return
			}
			if strings.EqualFold(secFetch, "same-origin") || strings.EqualFold(r.Header.Get("X-Requested-With"), "MoeNito") {
				next.ServeHTTP(w, r)
				return
			}
			writeErr(w, http.StatusForbidden, "En-tête d'origine CSRF manquant")
			return
		})
	}
}

func requireAuth(auth *service.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, err := r.Cookie(sessionCookieName)
			if err != nil || c.Value == "" {
				writeErr(w, http.StatusUnauthorized, "Authentification requise")
				return
			}
			u, err := auth.Authenticate(r.Context(), c.Value)
			if err != nil || u == nil {
				writeErr(w, http.StatusUnauthorized, "Session expirée")
				return
			}
			ctx := context.WithValue(r.Context(), userCtxKey, u)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// requireAuthOrReadOnlyToken autorise soit une session admin, soit un token API lecture seule (GET/HEAD uniquement) avec le scope requis.
func requireAuthOrReadOnlyToken(auth *service.AuthService, tokens *repository.APITokenRepo, requiredScope string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if auth != nil {
				if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
					if u, err := auth.Authenticate(r.Context(), c.Value); err == nil && u != nil {
						ctx := context.WithValue(r.Context(), userCtxKey, u)
						next.ServeHTTP(w, r.WithContext(ctx))
						return
					}
				}
			}
			if (r.Method == http.MethodGet || r.Method == http.MethodHead) && tokens != nil {
				raw := ""
				if ah := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(ah), "bearer ") {
					raw = strings.TrimSpace(ah[7:])
				} else if xk := strings.TrimSpace(r.Header.Get("X-API-Key")); xk != "" {
					raw = xk
				}
				if raw != "" {
					if tok, err := tokens.FindByRawToken(r.Context(), raw); err == nil && tok != nil && repository.TokenHasScope(tok.Scopes, requiredScope) {
						now := time.Now().Unix()
						if now-tok.LastUsedAt >= 60 {
							tokens.TouchLastUsed(r.Context(), tok.ID, now)
						}
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			writeErr(w, http.StatusUnauthorized, "Authentification ou token API lecture seule requis")
		})
	}
}

func isHTTPS(r *http.Request, cfg *config.Config) bool {
	if r.TLS != nil {
		return true
	}
	return cfg != nil && cfg.TrustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, cfg *config.Config, token string) {
	secure := cfg.CookieSecure || isHTTPS(r, cfg)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(cfg.SessionTTL.Seconds()),
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request, cfg *config.Config) {
	secure := cfg.CookieSecure || isHTTPS(r, cfg)
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
}

// loginLimiter limite les tentatives d'authentification par IP (10 essais / 15 min, borné en mémoire).
type loginLimiter struct {
	mu       sync.Mutex
	attempts map[string][]time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{attempts: make(map[string][]time.Time)}
}

const maxTrackedLimiterIPs = 5000

func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	cut := now.Add(-15 * time.Minute)
	if len(l.attempts) > maxTrackedLimiterIPs {
		for k, times := range l.attempts {
			if len(times) == 0 || !times[len(times)-1].After(cut) {
				delete(l.attempts, k)
			}
		}
		// Plafond strict en cas de flood d'IPs distinctes dans la fenêtre de 15 min.
		if len(l.attempts) > maxTrackedLimiterIPs {
			for k := range l.attempts {
				if k != ip {
					delete(l.attempts, k)
					if len(l.attempts) <= maxTrackedLimiterIPs {
						break
					}
				}
			}
		}
	}
	var kept []time.Time
	for _, t := range l.attempts[ip] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.attempts, ip)
		return true
	}
	l.attempts[ip] = kept
	return len(kept) < 10
}

func (l *loginLimiter) fail(ip string) {
	l.mu.Lock()
	if _, exists := l.attempts[ip]; !exists && len(l.attempts) >= maxTrackedLimiterIPs {
		for k := range l.attempts {
			delete(l.attempts, k)
			break
		}
	}
	l.attempts[ip] = append(l.attempts[ip], time.Now())
	l.mu.Unlock()
}

func (l *loginLimiter) reset(ip string) {
	l.mu.Lock()
	delete(l.attempts, ip)
	l.mu.Unlock()
}

func (l *loginLimiter) resetAll() {
	l.mu.Lock()
	clear(l.attempts)
	l.mu.Unlock()
}
