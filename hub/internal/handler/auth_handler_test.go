package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"moenito/hub/internal/config"
	"moenito/hub/internal/db"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service"
	"moenito/hub/internal/service/notifiers"
)

func newTestAuthHandler(t *testing.T) (*AuthHandler, *service.AuthService) {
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
	userRepo := repository.NewUserRepo(sqlDB)
	sessionRepo := repository.NewSessionRepo(sqlDB)
	settingsRepo := repository.NewSettingsRepo(sqlDB)
	cipher, err := notifiers.NewSecretCipher(dir, "")
	if err != nil {
		t.Fatalf("NewSecretCipher: %v", err)
	}
	authSvc := service.NewAuthService(userRepo, sessionRepo, 24*time.Hour, settingsRepo, cipher)
	cfg := &config.Config{DataDir: dir}
	return NewAuthHandler(authSvc, cfg, "test-1.0"), authSvc
}

func TestAuthLifecycleSetupLoginChangePasswordLogout(t *testing.T) {
	h, _ := newTestAuthHandler(t)

	// 1. Status before setup
	rec := httptest.NewRecorder()
	h.Status(rec, httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status code %d", rec.Code)
	}
	var st struct {
		NeedsSetup    bool   `json:"needs_setup"`
		Authenticated bool   `json:"authenticated"`
		Version       string `json:"version"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if !st.NeedsSetup || st.Authenticated || st.Version != "test-1.0" {
		t.Fatalf("unexpected initial status: %+v", st)
	}

	// 2. Weak password rejected
	rec = httptest.NewRecorder()
	h.Setup(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"username":"admin","password":"short"}`)))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on weak password, got %d", rec.Code)
	}

	// 3. Valid setup
	rec = httptest.NewRecorder()
	h.Setup(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"username":"admin","password":"StrongPassword!2026"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 on setup, got %d: %s", rec.Code, rec.Body.String())
	}
	cookies := rec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatalf("expected session cookie after setup")
	}
	sessionCookie := cookies[0]

	// 4. Duplicate setup rejected with 409
	rec = httptest.NewRecorder()
	h.Setup(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"username":"admin2","password":"StrongPassword!2026"}`)))
	if rec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on duplicate setup, got %d", rec.Code)
	}

	// 5. Status with cookie is authenticated
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
	req.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	h.Status(rec, req)
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.NeedsSetup || !st.Authenticated {
		t.Fatalf("expected authenticated status, got %+v", st)
	}

	// 6. Login with wrong password -> 401
	rec = httptest.NewRecorder()
	h.Login(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"WrongPassword!"}`)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on wrong password, got %d", rec.Code)
	}

	// 7. Change password with valid current password
	chgReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/password", strings.NewReader(`{"current_password":"StrongPassword!2026","new_password":"NewStrongPassword!2027"}`))
	chgReq.AddCookie(sessionCookie)
	rec = httptest.NewRecorder()
	h.ChangePassword(rec, chgReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on password change, got %d: %s", rec.Code, rec.Body.String())
	}

	// 8. Login with new password succeeds
	rec = httptest.NewRecorder()
	h.Login(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"username":"admin","password":"NewStrongPassword!2027"}`)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login with new password, got %d", rec.Code)
	}
	newCookie := rec.Result().Cookies()[0]

	// 9. Logout invalidates session
	logOutReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/logout", nil)
	logOutReq.AddCookie(newCookie)
	rec = httptest.NewRecorder()
	h.Logout(rec, logOutReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on logout, got %d", rec.Code)
	}

	checkReq := httptest.NewRequest(http.MethodGet, "/api/v1/auth/status", nil)
	checkReq.AddCookie(newCookie)
	rec = httptest.NewRecorder()
	h.Status(rec, checkReq)
	_ = json.Unmarshal(rec.Body.Bytes(), &st)
	if st.Authenticated {
		t.Fatalf("expected session to be invalidated after logout")
	}
}

func TestAuthCSRFMiddleware(t *testing.T) {
	cfg := &config.Config{}
	mw := csrfCheck(cfg)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// POST without X-Requested-With or Origin -> 403
	rec := httptest.NewRecorder()
	mw.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewReader([]byte(`{}`))))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF header, got %d", rec.Code)
	}

	// POST with X-Requested-With: MoeNito -> 200
	req := httptest.NewRequest(http.MethodPost, "/api/v1/settings", bytes.NewReader([]byte(`{}`)))
	req.Header.Set("X-Requested-With", "MoeNito")
	rec = httptest.NewRecorder()
	mw.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with X-Requested-With, got %d", rec.Code)
	}
}

func TestSetupCodeAndTOTPBackupCodes(t *testing.T) {
	h, authSvc := newTestAuthHandler(t)
	code, err := authSvc.InitSetupCode(httptest.NewRequest(http.MethodGet, "/", nil).Context())
	if err != nil || code == "" {
		t.Fatalf("InitSetupCode failed: %q err=%v", code, err)
	}

	// Wrong setup code -> 403
	rec := httptest.NewRecorder()
	h.Setup(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", strings.NewReader(`{"username":"admin","password":"StrongPassword!2026","setup_code":"WRONG-CODE"}`)))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for wrong setup code, got %d", rec.Code)
	}

	// Valid setup code -> 201
	body, _ := json.Marshal(map[string]string{
		"username":   "admin",
		"password":   "StrongPassword!2026",
		"setup_code": code,
	})
	rec = httptest.NewRecorder()
	h.Setup(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/setup", bytes.NewReader(body)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("expected 201 with valid setup code, got %d: %s", rec.Code, rec.Body.String())
	}

	// Enable 2FA & retrieve 10 backup codes
	rec = httptest.NewRecorder()
	h.TOTPSetup(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/totp/setup", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("totp setup failed: %d", rec.Code)
	}
	var setupRes struct {
		Secret string `json:"secret"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &setupRes)
	totpNow, err := service.GenerateTOTPCode(setupRes.Secret, time.Now())
	if err != nil {
		t.Fatalf("GenerateTOTPCode: %v", err)
	}

	enBody, _ := json.Marshal(map[string]string{"code": totpNow})
	rec = httptest.NewRecorder()
	h.TOTPEnable(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/totp/enable", bytes.NewReader(enBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("totp enable failed: %d %s", rec.Code, rec.Body.String())
	}
	var enRes struct {
		OK          bool     `json:"ok"`
		BackupCodes []string `json:"backup_codes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &enRes)
	if !enRes.OK || len(enRes.BackupCodes) != 10 {
		t.Fatalf("expected 10 backup codes, got %+v", enRes)
	}

	// Login with backup code succeeds once, then fails on replay
	loginBody, _ := json.Marshal(map[string]string{
		"username":  "admin",
		"password":  "StrongPassword!2026",
		"totp_code": enRes.BackupCodes[0],
	})
	rec = httptest.NewRecorder()
	h.Login(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 with backup code, got %d: %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	h.Login(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on replayed backup code, got %d", rec.Code)
	}
}
