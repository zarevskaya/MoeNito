package service

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service/notifiers"
	"moenito/shared/model"
)

func TestProbeHTTPKeywordAndEncryptedHeaders(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatal(err)
	}

	cipher, err := notifiers.NewSecretCipher("", "test-master-secret-key")
	if err != nil {
		t.Fatal(err)
	}

	var authMu sync.Mutex
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		authMu.Lock()
		gotAuth = h
		authMu.Unlock()
		if h != "Bearer super-secret-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"healthy"}`))
	}))
	defer srv.Close()

	repo := repository.NewProbeRepo(sqlDB)
	svc := NewProbeService(repo, nil, nil)
	svc.SetCipher(cipher)
	defer svc.Wait()

	// 1. Rejet sécurité : injection CRLF dans un en-tête
	_, err = svc.CreateWithOptions(ctx, ProbeInput{
		Kind:    "http",
		Name:    "CRLF test",
		URL:     srv.URL,
		Headers: map[string]string{"X-Test": "ok\r\nX-Injected: bad"},
	})
	if err == nil {
		t.Fatal("expected CRLF header injection to be rejected")
	}

	// 2. Rejet sécurité : nom d'en-tête interdit (Transfer-Encoding)
	_, err = svc.CreateWithOptions(ctx, ProbeInput{
		Kind:    "http",
		Name:    "Forbidden header",
		URL:     srv.URL,
		Headers: map[string]string{"Transfer-Encoding": "chunked"},
	})
	if err == nil {
		t.Fatal("expected forbidden header Transfer-Encoding to be rejected")
	}

	// 3. Création avec mot-clé + header chiffré
	p, err := svc.CreateWithOptions(ctx, ProbeInput{
		Kind:           "http",
		Name:           "API Auth",
		URL:            srv.URL,
		Keyword:        `"status":"healthy"`,
		Headers:        map[string]string{"Authorization": "Bearer super-secret-token"},
		ExpectedStatus: 200,
	})
	if err != nil {
		t.Fatalf("CreateWithOptions failed: %v", err)
	}
	if !p.HasHeaders || len(p.HeaderKeys) != 1 || p.HeaderKeys[0] != "Authorization" {
		t.Fatalf("unexpected header metadata: has=%v keys=%v", p.HasHeaders, p.HeaderKeys)
	}
	// Vérifie que le secret n'est PAS stocké en clair en base
	if strings.Contains(p.HeadersEnc, "super-secret-token") {
		t.Fatal("header secret leaked in plaintext inside HeadersEnc")
	}

	up, err := svc.CheckOne(ctx, *p)
	authMu.Lock()
	curAuth := gotAuth
	authMu.Unlock()
	if err != nil || !up {
		t.Fatalf("expected HTTP probe with auth + keyword to succeed: up=%v err=%v auth=%q", up, err, curAuth)
	}

	// 4. Mot-clé absent => échec
	p.Keyword = "absent-keyword"
	up, err = svc.CheckOne(ctx, *p)
	if err != nil {
		t.Fatalf("CheckOne unexpected error: %v", err)
	}
	if up {
		t.Fatal("expected HTTP probe with missing keyword to fail")
	}
}

func TestProbeTCPAndDNSValidation(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	repo := repository.NewProbeRepo(sqlDB)
	svc := NewProbeService(repo, nil, nil)
	defer svc.Wait()

	// TCP valide
	p, err := svc.CreateWithOptions(ctx, ProbeInput{
		Kind: "tcp",
		Name: "Local TCP",
		URL:  ln.Addr().String(),
	})
	if err != nil {
		t.Fatalf("TCP create failed: %v", err)
	}
	up, err := svc.CheckOne(ctx, *p)
	if err != nil || !up {
		t.Fatalf("expected local TCP probe to be up: up=%v err=%v", up, err)
	}

	// TCP invalide (port hors plage)
	if _, err := svc.CreateWithOptions(ctx, ProbeInput{Kind: "tcp", Name: "Bad", URL: "127.0.0.1:99999"}); err == nil {
		t.Fatal("expected invalid TCP port to be rejected")
	}

	// DNS type invalide
	if _, err := svc.CreateWithOptions(ctx, ProbeInput{Kind: "dns", Name: "Bad DNS", URL: "localhost", DNSRecordType: "ANY"}); err == nil {
		t.Fatal("expected unsupported DNS record type to be rejected")
	}

	// ICMP injection d'URL / caractères invalides
	if _, err := svc.CreateWithOptions(ctx, ProbeInput{Kind: "icmp", Name: "Bad ICMP", URL: "127.0.0.1; rm -rf /"}); err == nil {
		t.Fatal("expected unsafe ICMP target to be rejected")
	}
}

func TestAlertSmartFailedAndServiceDown(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatal(err)
	}

	agentRepo := repository.NewAgentRepo(sqlDB)
	alertRepo := repository.NewAlertRepo(sqlDB)
	alertSvc := NewAlertService(alertRepo, agentRepo, nil)

	now := time.Now().Unix()
	ag := domain.Agent{
		ID:          "ag-smart-1",
		Name:        "NAS",
		TokenHash:   "hash-smart-1",
		TokenPrefix: "mnt_smt",
		Status:      "online",
		AlertExclusions: domain.AlertExclusions{
			Services: []string{"cron"},
		},
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := agentRepo.Create(ctx, ag); err != nil {
		t.Fatal(err)
	}
	if err := agentRepo.UpdateProfile(ctx, ag.ID, nil, nil, nil, &ag.AlertExclusions, now); err != nil {
		t.Fatal(err)
	}

	if _, err := alertSvc.CreateRuleFull(ctx, &ag.ID, nil, "", "smart_failed", "gt", 0, 0, "auto"); err != nil {
		t.Fatalf("create smart_failed rule: %v", err)
	}
	if _, err := alertSvc.CreateRuleFull(ctx, &ag.ID, nil, "", "service_down", "gt", 0, 0, "warning"); err != nil {
		t.Fatalf("create service_down rule: %v", err)
	}

	insightsJSON, _ := json.Marshal(map[string]any{
		"smart": []map[string]any{
			{"device": "/dev/sda", "health": "PASSED", "reallocated": 0},
			{"device": "/dev/sdb", "health": "FAILED", "reallocated": 12},
		},
		"services": []map[string]any{
			{"name": "cron", "label": "Cron", "active": false},  // exclu !
			{"name": "nginx", "label": "Nginx", "active": false}, // actif -> alerte !
		},
	})
	exts := map[string]json.RawMessage{"insights": insightsJSON}
	alertSvc.EvaluateMetrics(ctx, ag, model.SystemMetrics{}, nil, exts, now)

	events, err := alertSvc.ListEvents(ctx, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("expected 2 firing events (smart_failed + service_down), got %d: %+v", len(events), events)
	}
	var gotSmart, gotService bool
	for _, ev := range events {
		if ev.Metric == "smart_failed" && ev.Severity == "critical" && ev.Value == 1 {
			gotSmart = true
		}
		if ev.Metric == "service_down" && ev.Value == 1 {
			gotService = true
		}
	}
	if !gotSmart || !gotService {
		t.Fatalf("unexpected alert events: %+v", events)
	}
}
