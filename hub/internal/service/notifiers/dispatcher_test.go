package notifiers

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"moenito/hub/internal/db"
	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
)

func TestSecretCipherAndGotifyDispatch(t *testing.T) {
	cipher, err := NewSecretCipher(t.TempDir(), "test-master-secret-key")
	if err != nil {
		t.Fatalf("NewSecretCipher: %v", err)
	}
	if err := ValidateChannelURL("http://169.254.169.254/latest/meta-data"); err == nil {
		t.Fatal("expected metadata link-local IP to be rejected")
	}
	if err := ValidateChannelURL("http://127.0.0.1:8080/hook"); err == nil {
		t.Fatal("expected loopback IPv4 to be rejected")
	}
	if err := ValidateChannelURL("http://[::1]:8080/hook"); err == nil {
		t.Fatal("expected loopback IPv6 to be rejected")
	}
	if err := ValidateChannelURL("file:///etc/passwd"); err == nil {
		t.Fatal("expected non-http scheme to be rejected")
	}
	enc, err := cipher.Encrypt("ch1", "Atoken123456")
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}
	dec, err := cipher.Decrypt("ch1", enc)
	if err != nil || dec != "Atoken123456" {
		t.Fatalf("Decrypt: got %q err=%v", dec, err)
	}
	// AAD mismatch must fail
	if _, err := cipher.Decrypt("ch2", enc); err == nil {
		t.Fatal("expected AAD mismatch error")
	}

	var gotKey string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/message" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		gotKey = r.Header.Get("X-Gotify-Key")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	sqlDB, err := db.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatal(err)
	}
	repo := repository.NewSettingsRepo(sqlDB)
	ch := domain.NotificationChannel{
		ID:      "ch1",
		Kind:    "gotify",
		Name:    "Mon Gotify",
		Enabled: true,
		Config:  `{"url":"` + srv.URL + `","priority":7}`,
		Events:  []string{"alert.triggered", "agent.offline"},
	}
	if err := repo.SaveChannel(context.Background(), ch, enc); err != nil {
		t.Fatal(err)
	}

	disp := NewChannelDispatcher(repo, cipher, slog.New(slog.NewTextHandler(io.Discard, nil)))
	disp.allowLoopback = true
	if err := disp.Notify(context.Background(), domain.Event{
		Type:      domain.EventAgentOffline,
		Severity:  "critical",
		AgentName: "igwanmm",
		Title:     "Serveur hors ligne",
		Message:   "igwanmm ne répond plus",
	}); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	if gotKey != "Atoken123456" {
		t.Fatalf("X-Gotify-Key = %q, want Atoken123456", gotKey)
	}
	if gotBody["priority"] != float64(7) {
		t.Fatalf("priority = %v, want 7", gotBody["priority"])
	}
}
