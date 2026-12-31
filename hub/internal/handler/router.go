package handler

import (
	"io/fs"
	"net/http"
	"path"
	"strings"

	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"moenito/hub/internal/config"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

type RouterDeps struct {
	Cfg          *config.Config
	AuthSvc      *service.AuthService
	APITokenRepo *repository.APITokenRepo
	AuthH        *AuthHandler
	OIDCH        *OIDCHandler
	AgentH       *AgentHandler
	AlertH       *AlertHandler
	OSUpdateH    *OSUpdateHandler
	LogsH        *LogsHandler
	ProbeH       *ProbeHandler
	MaintH       *MaintenanceHandler
	IntegrationH *IntegrationHandler
	StatusPageH  *StatusPageHandler
	SettingsH    *SettingsHandler
	WSAgentH     *WSAgentHandler
	WebFS        fs.FS
}

func NewRouter(d RouterDeps) http.Handler {
	r := chi.NewRouter()
	r.Use(chimw.Recoverer)
	r.Use(securityHeaders(d.Cfg))

	healthHandler := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		if r.Method != http.MethodHead {
			_, _ = w.Write([]byte("ok"))
		}
	}
	r.Get("/healthz", healthHandler)
	r.Head("/healthz", healthHandler)

	// Script d'installation autonome du micro-service systemd moenito-updater
	if d.OSUpdateH != nil {
		r.Get("/install-updater.sh", d.OSUpdateH.InstallScript)
	}

	// Endpoint WebSocket dédié aux agents (authentifié par token dans le handshake hello)
	r.Get("/ws/agent", d.WSAgentH.Handle)

	// Endpoint Prometheus /metrics (protégé par session admin ou token API lecture seule scope "metrics")
	if d.IntegrationH != nil {
		r.With(requireAuthOrReadOnlyToken(d.AuthSvc, d.APITokenRepo, "metrics")).Get("/metrics", d.IntegrationH.PrometheusMetrics)
	}

	// API REST v1
	r.Route("/api/v1", func(api chi.Router) {
		api.Use(csrfCheck(d.Cfg))

		// Routes publiques auth (compressées)
		api.Group(func(pub chi.Router) {
			pub.Use(chimw.Compress(5))
			pub.Get("/auth/status", d.AuthH.Status)
			pub.Post("/auth/setup", d.AuthH.Setup)
			pub.Post("/auth/login", d.AuthH.Login)
			pub.Post("/auth/logout", d.AuthH.Logout)
			if d.OIDCH != nil {
				pub.Get("/auth/oidc/login", d.OIDCH.Login)
				pub.Get("/auth/oidc/callback", d.OIDCH.Callback)
			}
			if d.StatusPageH != nil {
				pub.Get("/public/status", d.StatusPageH.PublicStatus)
			}
		})

		// Routes lecture seule (session admin ou token API scope "read") pour widgets Homepage/Dashy
		if d.IntegrationH != nil {
			api.Group(func(ro chi.Router) {
				ro.Use(requireAuthOrReadOnlyToken(d.AuthSvc, d.APITokenRepo, "read"))
				ro.Use(chimw.Compress(5))
				ro.Get("/readonly/summary", d.IntegrationH.ReadOnlySummary)
			})
		}

		// Routes protégées sans compression (SSE temps réel & backup binaire SQLite)
		api.Group(func(privRaw chi.Router) {
			privRaw.Use(requireAuth(d.AuthSvc))
			privRaw.Get("/stream", d.SettingsH.StreamSSE)
			privRaw.Post("/settings/backup", d.SettingsH.BackupDB)
		})

		// Routes protégées JSON (compressées)
		api.Group(func(priv chi.Router) {
			priv.Use(requireAuth(d.AuthSvc))
			priv.Use(chimw.Compress(5))

			priv.Get("/agents", d.AgentH.List)
			priv.Post("/agents", d.AgentH.Create)
			priv.Get("/agents/{id}", d.AgentH.Get)
			priv.Patch("/agents/{id}", d.AgentH.Rename)
			priv.Post("/agents/{id}/maintenance", d.AgentH.SetMaintenance)
			priv.Delete("/agents/{id}", d.AgentH.Delete)
			priv.Get("/agents/{id}/metrics", d.AgentH.Metrics)
			priv.Get("/agents/{id}/containers", d.AgentH.Containers)
			if d.OSUpdateH != nil {
				priv.Post("/agents/{id}/os/check", d.OSUpdateH.Check)
				priv.Post("/agents/{id}/os/upgrade", d.OSUpdateH.Upgrade)
				priv.Post("/agents/{id}/os/autoremove", d.OSUpdateH.Autoremove)
				priv.Post("/agents/{id}/os/reboot", d.OSUpdateH.Reboot)
				priv.Post("/agents/{id}/security/fail2ban", d.OSUpdateH.ConfigureFail2ban)
				priv.Get("/agents/{id}/os/jobs", d.OSUpdateH.ListJobs)
			}
			if d.LogsH != nil {
				priv.Get("/agents/{id}/logs/sources", d.LogsH.ListSources)
				priv.Get("/agents/{id}/logs", d.LogsH.ReadLogs)
			}

			priv.Get("/alerts/rules", d.AlertH.ListRules)
			priv.Post("/alerts/rules", d.AlertH.CreateRule)
			priv.Put("/alerts/rules/{id}", d.AlertH.UpdateRule)
			priv.Patch("/alerts/rules/{id}", d.AlertH.ToggleRule)
			priv.Delete("/alerts/rules/{id}", d.AlertH.DeleteRule)
			priv.Get("/alerts/events", d.AlertH.ListEvents)
			priv.Post("/alerts/events/{id}/resolve", d.AlertH.ResolveEvent)
			priv.Delete("/alerts/events/{id}", d.AlertH.DeleteEvent)
			priv.Delete("/alerts/events", d.AlertH.PurgeEvents)

			if d.ProbeH != nil {
				priv.Get("/probes", d.ProbeH.List)
				priv.Post("/probes", d.ProbeH.Create)
				priv.Put("/probes/{id}", d.ProbeH.Update)
				priv.Delete("/probes/{id}", d.ProbeH.Delete)
				priv.Post("/probes/{id}/check", d.ProbeH.CheckNow)
			}
			if d.MaintH != nil {
				priv.Get("/maintenance", d.MaintH.List)
				priv.Post("/maintenance", d.MaintH.Create)
				priv.Put("/maintenance/{id}", d.MaintH.Update)
				priv.Delete("/maintenance/{id}", d.MaintH.Delete)
			}
			if d.IntegrationH != nil {
				priv.Get("/tokens", d.IntegrationH.ListTokens)
				priv.Post("/tokens", d.IntegrationH.CreateToken)
				priv.Delete("/tokens/{id}", d.IntegrationH.DeleteToken)
			}
			if d.StatusPageH != nil {
				priv.Get("/status-page/config", d.StatusPageH.GetConfig)
				priv.Put("/status-page/config", d.StatusPageH.UpdateConfig)
			}

			priv.Get("/settings", d.SettingsH.Get)
			priv.Put("/settings", d.SettingsH.Update)
			priv.Post("/settings/export", d.SettingsH.ExportConfig)
			priv.Post("/settings/import", d.SettingsH.ImportConfig)
			priv.Post("/auth/password", d.AuthH.ChangePassword)
			priv.Get("/auth/totp/status", d.AuthH.TOTPStatus)
			priv.Post("/auth/totp/setup", d.AuthH.TOTPSetup)
			priv.Post("/auth/totp/enable", d.AuthH.TOTPEnable)
			priv.Post("/auth/totp/disable", d.AuthH.TOTPDisable)
			if d.OIDCH != nil {
				priv.Get("/auth/oidc/config", d.OIDCH.GetConfig)
				priv.Put("/auth/oidc/config", d.OIDCH.UpdateConfig)
			}
			priv.Post("/notifications/channels", d.SettingsH.SaveChannel)
			priv.Post("/notifications/channels/{id}/test", d.SettingsH.TestChannel)
			priv.Delete("/notifications/channels/{id}", d.SettingsH.DeleteChannel)
		})
	})

	// Frontend React embarqué (SPA fallback + gzip + cache long sur /assets/*)
	if d.WebFS != nil {
		fileServer := http.FileServer(http.FS(d.WebFS))
		spaHandler := chimw.Compress(5)(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			if strings.HasPrefix(req.URL.Path, "/api/") {
				writeErr(w, http.StatusNotFound, "Route introuvable")
				return
			}
			clean := strings.TrimPrefix(path.Clean(req.URL.Path), "/")
			if clean != "" {
				if f, err := d.WebFS.Open(clean); err == nil {
					_ = f.Close()
					if strings.HasPrefix(clean, "assets/") {
						w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
					}
					fileServer.ServeHTTP(w, req)
					return
				}
			}
			indexBytes, err := fs.ReadFile(d.WebFS, "index.html")
			if err != nil {
				http.NotFound(w, req)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(indexBytes)
		}))
		r.NotFound(spaHandler.ServeHTTP)
	}

	return r
}
