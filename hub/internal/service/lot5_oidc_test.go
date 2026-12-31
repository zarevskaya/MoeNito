package service

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"moenito/hub/internal/db"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service/notifiers"
)

func signTestRS256(t *testing.T, priv *rsa.PrivateKey, alg, kid string, claims map[string]any) string {
	t.Helper()
	hdrJSON, _ := json.Marshal(map[string]string{"alg": alg, "typ": "JWT", "kid": kid})
	payJSON, _ := json.Marshal(claims)
	h64 := base64.RawURLEncoding.EncodeToString(hdrJSON)
	p64 := base64.RawURLEncoding.EncodeToString(payJSON)
	input := h64 + "." + p64
	if alg == "none" {
		return input + "."
	}
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(sig)
}

func TestOIDCAuthorizationFlowAndSecurity(t *testing.T) {
	ctx := context.Background()
	sqlDB, err := db.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	if err := db.Migrate(sqlDB); err != nil {
		t.Fatal(err)
	}

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	var tokMu sync.Mutex
	var nextToken string
	setToken := func(tok string) {
		tokMu.Lock()
		nextToken = tok
		tokMu.Unlock()
	}
	var idpURL string
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/.well-known/openid-configuration":
			_ = json.NewEncoder(w).Encode(map[string]string{
				"issuer":                 idpURL,
				"authorization_endpoint": idpURL + "/authorize",
				"token_endpoint":         idpURL + "/token",
				"jwks_uri":               idpURL + "/jwks",
			})
		case "/jwks":
			eBytes := big.NewInt(int64(priv.PublicKey.E)).Bytes()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"keys": []map[string]string{{
					"kty": "RSA",
					"kid": "k1",
					"use": "sig",
					"alg": "RS256",
					"n":   base64.RawURLEncoding.EncodeToString(priv.PublicKey.N.Bytes()),
					"e":   base64.RawURLEncoding.EncodeToString(eBytes),
				}},
			})
		case "/token":
			tokMu.Lock()
			tok := nextToken
			tokMu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]string{"id_token": tok})
		default:
			http.NotFound(w, r)
		}
	}))
	defer idp.Close()
	idpURL = idp.URL

	settingsRepo := repository.NewSettingsRepo(sqlDB)
	cipher, err := notifiers.NewSecretCipher("", "oidc-master-key")
	if err != nil {
		t.Fatal(err)
	}
	svc := NewOIDCService(settingsRepo, cipher)

	// Rejet sécurité : OIDC activé sans allowlist d'emails/sub
	if _, err := svc.SaveConfig(ctx, OIDCConfigInput{
		Enabled:   true,
		IssuerURL: idpURL,
		ClientID:  "moenito-client",
	}); err == nil {
		t.Fatal("expected OIDC without allowed_emails to be rejected")
	}

	// Configuration valide
	_, err = svc.SaveConfig(ctx, OIDCConfigInput{
		Enabled:       true,
		ProviderName:  "Authelia",
		IssuerURL:     idpURL,
		ClientID:      "moenito-client",
		ClientSecret:  "top-secret",
		AllowedEmails: "admin@example.com",
	})
	if err != nil {
		t.Fatalf("SaveConfig failed: %v", err)
	}

	// Helper pour initier un flow et extraire nonce + state
	begin := func() (string, string) {
		authURL, state, err := svc.BeginLogin(ctx, "https://moenito.local/api/v1/auth/oidc/callback")
		if err != nil {
			t.Fatalf("BeginLogin failed: %v", err)
		}
		u, _ := url.Parse(authURL)
		return state, u.Query().Get("nonce")
	}

	// 1. Cas nominal valide => succès
	state, nonce := begin()
	setToken(signTestRS256(t, priv, "RS256", "k1", map[string]any{
		"iss": idpURL, "sub": "user-1", "aud": "moenito-client",
		"exp": time.Now().Add(5 * time.Minute).Unix(), "nonce": nonce,
		"email": "admin@example.com", "email_verified": true,
	}))
	who, err := svc.CompleteLogin(ctx, state, "code-ok")
	if err != nil || who != "admin@example.com" {
		t.Fatalf("expected valid OIDC login, got who=%q err=%v", who, err)
	}

	// 2. Rejeu du même state => refusé
	if _, err := svc.CompleteLogin(ctx, state, "code-ok"); err == nil {
		t.Fatal("expected state replay to be rejected")
	}

	// 3. Email non autorisé => refusé
	state, nonce = begin()
	setToken(signTestRS256(t, priv, "RS256", "k1", map[string]any{
		"iss": idpURL, "sub": "user-2", "aud": "moenito-client",
		"exp": time.Now().Add(5 * time.Minute).Unix(), "nonce": nonce,
		"email": "intruder@example.com", "email_verified": true,
	}))
	if _, err := svc.CompleteLogin(ctx, state, "code-bad-user"); err == nil {
		t.Fatal("expected unauthorized email to be rejected")
	}

	// 4. alg=none => refusé
	state, nonce = begin()
	setToken(signTestRS256(t, priv, "none", "k1", map[string]any{
		"iss": idpURL, "sub": "user-1", "aud": "moenito-client",
		"exp": time.Now().Add(5 * time.Minute).Unix(), "nonce": nonce,
		"email": "admin@example.com", "email_verified": true,
	}))
	if _, err := svc.CompleteLogin(ctx, state, "code-none"); err == nil {
		t.Fatal("expected alg=none JWT to be rejected")
	}

	// 5. Mauvais nonce => refusé
	state, _ = begin()
	setToken(signTestRS256(t, priv, "RS256", "k1", map[string]any{
		"iss": idpURL, "sub": "user-1", "aud": "moenito-client",
		"exp": time.Now().Add(5 * time.Minute).Unix(), "nonce": "wrong-nonce",
		"email": "admin@example.com", "email_verified": true,
	}))
	if _, err := svc.CompleteLogin(ctx, state, "code-nonce"); err == nil {
		t.Fatal("expected wrong nonce to be rejected")
	}

	// 6. Token expiré => refusé
	state, nonce = begin()
	setToken(signTestRS256(t, priv, "RS256", "k1", map[string]any{
		"iss": idpURL, "sub": "user-1", "aud": "moenito-client",
		"exp": time.Now().Add(-5 * time.Minute).Unix(), "nonce": nonce,
		"email": "admin@example.com", "email_verified": true,
	}))
	if _, err := svc.CompleteLogin(ctx, state, "code-exp"); err == nil {
		t.Fatal("expected expired id_token to be rejected")
	}
}
