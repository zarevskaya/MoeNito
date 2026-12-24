package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"

	"moenito/hub/internal/config"
	"moenito/hub/internal/db"
	"moenito/hub/internal/hubstate"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
)

func newTestAgentHandler(t *testing.T) *AgentHandler {
	t.Helper()
	dir := t.TempDir()
	sqlDB, err := db.Open(filepath.Join(dir, "moenito.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatalf("db.Migrate: %v", err)
	}
	agentRepo := repository.NewAgentRepo(sqlDB)
	metricsRepo := repository.NewMetricsRepo(sqlDB)
	agentSvc := service.NewAgentService(agentRepo, metricsRepo, hubstate.NewRegistry())
	return NewAgentHandler(agentSvc, &config.Config{}, "0.8.8")
}

func withChiParam(r *http.Request, key, val string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, val)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

func TestAgentHandlerCRUDAndNoTokenHashLeak(t *testing.T) {
	h := newTestAgentHandler(t)

	// Empty name -> 400
	rec := httptest.NewRecorder()
	h.Create(rec, httptest.NewRequest(http.MethodPost, "/api/v1/agents", strings.NewReader(`{"name":"   "}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for empty name, got %d", rec.Code)
	}

	// Create valid agent
	rec = httptest.NewRecorder()
	h.Create(rec, httptest.NewRequest(http.MethodPost, "/api/v1/agents", strings.NewReader(`{"name":"NAS-Maison"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on create, got %d: %s", rec.Code, rec.Body.String())
	}
	var created struct {
		Agent struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"agent"`
		Token          string `json:"token"`
		ComposeSnippet string `json:"compose_snippet"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode create: %v", err)
	}
	if created.Agent.ID == "" || !strings.HasPrefix(created.Token, "mnt_") || created.ComposeSnippet == "" {
		t.Fatalf("unexpected created response: %+v", created)
	}

	// List must include agent and never leak token_hash
	rec = httptest.NewRecorder()
	h.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/agents", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list status %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "token_hash") {
		t.Fatalf("List leaked token_hash")
	}

	// Rename
	renReq := withChiParam(httptest.NewRequest(http.MethodPatch, "/api/v1/agents/"+created.Agent.ID, strings.NewReader(`{"name":"NAS-Principal"}`)), "id", created.Agent.ID)
	rec = httptest.NewRecorder()
	h.Rename(rec, renReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename status %d: %s", rec.Code, rec.Body.String())
	}

	// Get reflects renamed name
	getReq := withChiParam(httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+created.Agent.ID, nil), "id", created.Agent.ID)
	rec = httptest.NewRecorder()
	h.Get(rec, getReq)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "NAS-Principal") {
		t.Fatalf("get after rename failed: %d %s", rec.Code, rec.Body.String())
	}

	// Metrics & Containers return 200 even when empty
	metReq := withChiParam(httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+created.Agent.ID+"/metrics?range=1h", nil), "id", created.Agent.ID)
	rec = httptest.NewRecorder()
	h.Metrics(rec, metReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics status %d", rec.Code)
	}

	cntReq := withChiParam(httptest.NewRequest(http.MethodGet, "/api/v1/agents/"+created.Agent.ID+"/containers", nil), "id", created.Agent.ID)
	rec = httptest.NewRecorder()
	h.Containers(rec, cntReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("containers status %d", rec.Code)
	}

	// Delete -> subsequent Get returns 404
	delReq := withChiParam(httptest.NewRequest(http.MethodDelete, "/api/v1/agents/"+created.Agent.ID, nil), "id", created.Agent.ID)
	rec = httptest.NewRecorder()
	h.Delete(rec, delReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status %d", rec.Code)
	}

	rec = httptest.NewRecorder()
	h.Get(rec, getReq)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 after delete, got %d", rec.Code)
	}
}
