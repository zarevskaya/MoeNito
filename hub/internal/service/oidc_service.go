package service

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"moenito/hub/internal/repository"
	"moenito/hub/internal/service/notifiers"
)

type OIDCConfig struct {
	Enabled       bool   `json:"enabled"`
	ProviderName  string `json:"provider_name"`
	IssuerURL     string `json:"issuer_url"`
	ClientID      string `json:"client_id"`
	HasSecret     bool   `json:"has_secret"`
	AllowedEmails string `json:"allowed_emails"` // liste séparée par virgules d'emails ou de "sub"
	Scopes        string `json:"scopes"`
}

type OIDCConfigInput struct {
	Enabled       bool   `json:"enabled"`
	ProviderName  string `json:"provider_name"`
	IssuerURL     string `json:"issuer_url"`
	ClientID      string `json:"client_id"`
	ClientSecret  string `json:"client_secret"`
	AllowedEmails string `json:"allowed_emails"`
	Scopes        string `json:"scopes"`
}

type oidcDiscovery struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	JWKSURI               string `json:"jwks_uri"`
}

type oidcPending struct {
	Nonce        string
	CodeVerifier string
	RedirectURI  string
	ExpiresAt    time.Time
}

type jwkKey struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type OIDCService struct {
	settings *repository.SettingsRepo
	cipher   *notifiers.SecretCipher
	client   *http.Client

	mu           sync.Mutex
	pending      map[string]oidcPending
	discCache    map[string]cachedDisc
	jwksCache    map[string]cachedJWKS
}

type cachedDisc struct {
	doc oidcDiscovery
	at  time.Time
}

type cachedJWKS struct {
	keys []jwkKey
	at   time.Time
}

func NewOIDCService(settings *repository.SettingsRepo, cipher *notifiers.SecretCipher) *OIDCService {
	return &OIDCService{
		settings:  settings,
		cipher:    cipher,
		client:    &http.Client{Timeout: 10 * time.Second},
		pending:   make(map[string]oidcPending),
		discCache: make(map[string]cachedDisc),
		jwksCache: make(map[string]cachedJWKS),
	}
}

func (s *OIDCService) GetConfig(ctx context.Context) (OIDCConfig, string) {
	all, _ := s.settings.GetAll(ctx)
	cfg := OIDCConfig{
		ProviderName: "SSO",
		Scopes:       "openid email profile",
	}
	if raw, ok := all["oidc_enabled"]; ok {
		_ = json.Unmarshal(raw, &cfg.Enabled)
	}
	if raw, ok := all["oidc_provider_name"]; ok {
		var v string
		if _ = json.Unmarshal(raw, &v); v != "" {
			cfg.ProviderName = v
		}
	}
	if raw, ok := all["oidc_issuer_url"]; ok {
		_ = json.Unmarshal(raw, &cfg.IssuerURL)
	}
	if raw, ok := all["oidc_client_id"]; ok {
		_ = json.Unmarshal(raw, &cfg.ClientID)
	}
	if raw, ok := all["oidc_allowed_emails"]; ok {
		_ = json.Unmarshal(raw, &cfg.AllowedEmails)
	}
	if raw, ok := all["oidc_scopes"]; ok {
		var v string
		if _ = json.Unmarshal(raw, &v); v != "" {
			cfg.Scopes = v
		}
	}
	var secretEnc string
	if raw, ok := all["oidc_client_secret_enc"]; ok {
		_ = json.Unmarshal(raw, &secretEnc)
	}
	cfg.HasSecret = secretEnc != ""
	return cfg, secretEnc
}

func (s *OIDCService) SaveConfig(ctx context.Context, in OIDCConfigInput) (OIDCConfig, error) {
	in.ProviderName = strings.TrimSpace(in.ProviderName)
	if in.ProviderName == "" {
		in.ProviderName = "SSO"
	}
	if len(in.ProviderName) > 40 {
		in.ProviderName = in.ProviderName[:40]
	}
	in.IssuerURL = strings.TrimRight(strings.TrimSpace(in.IssuerURL), "/")
	in.ClientID = strings.TrimSpace(in.ClientID)
	in.AllowedEmails = strings.TrimSpace(in.AllowedEmails)
	in.Scopes = strings.TrimSpace(in.Scopes)
	if in.Scopes == "" {
		in.Scopes = "openid email profile"
	}

	if in.Enabled {
		u, err := url.Parse(in.IssuerURL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return OIDCConfig{}, errors.New("URL Issuer OIDC invalide (https://... requis)")
		}
		if in.ClientID == "" {
			return OIDCConfig{}, errors.New("Client ID OIDC requis")
		}
		if in.AllowedEmails == "" {
			return OIDCConfig{}, errors.New("vous devez indiquer au moins un email ou identifiant (sub) autorisé pour l'accès administrateur")
		}
	}

	_, existingSecretEnc := s.GetConfig(ctx)
	secretEnc := existingSecretEnc
	if strings.TrimSpace(in.ClientSecret) != "" {
		if s.cipher != nil {
			enc, err := s.cipher.Encrypt("oidc-secret", strings.TrimSpace(in.ClientSecret))
			if err != nil {
				return OIDCConfig{}, errors.New("chiffrement du secret OIDC impossible")
			}
			secretEnc = enc
		} else {
			secretEnc = "plain:" + strings.TrimSpace(in.ClientSecret)
		}
	}

	now := time.Now().Unix()
	_ = s.settings.Set(ctx, "oidc_enabled", in.Enabled, now)
	_ = s.settings.Set(ctx, "oidc_provider_name", in.ProviderName, now)
	_ = s.settings.Set(ctx, "oidc_issuer_url", in.IssuerURL, now)
	_ = s.settings.Set(ctx, "oidc_client_id", in.ClientID, now)
	_ = s.settings.Set(ctx, "oidc_allowed_emails", in.AllowedEmails, now)
	_ = s.settings.Set(ctx, "oidc_scopes", in.Scopes, now)
	_ = s.settings.Set(ctx, "oidc_client_secret_enc", secretEnc, now)

	s.mu.Lock()
	clear(s.discCache)
	clear(s.jwksCache)
	s.mu.Unlock()

	cfg, _ := s.GetConfig(ctx)
	return cfg, nil
}

func (s *OIDCService) decryptSecret(enc string) string {
	if enc == "" {
		return ""
	}
	if strings.HasPrefix(enc, "plain:") {
		return strings.TrimPrefix(enc, "plain:")
	}
	if s.cipher == nil {
		return ""
	}
	dec, err := s.cipher.Decrypt("oidc-secret", enc)
	if err != nil {
		return ""
	}
	return dec
}

func (s *OIDCService) discover(ctx context.Context, issuer string) (oidcDiscovery, error) {
	s.mu.Lock()
	if c, ok := s.discCache[issuer]; ok && time.Since(c.at) < 15*time.Minute {
		s.mu.Unlock()
		return c.doc, nil
	}
	s.mu.Unlock()

	discURL := strings.TrimRight(issuer, "/") + "/.well-known/openid-configuration"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, discURL, nil)
	if err != nil {
		return oidcDiscovery{}, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return oidcDiscovery{}, fmt.Errorf("découverte OIDC impossible : %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return oidcDiscovery{}, fmt.Errorf("découverte OIDC HTTP %d", resp.StatusCode)
	}
	var doc oidcDiscovery
	if err := json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&doc); err != nil {
		return oidcDiscovery{}, err
	}
	if doc.AuthorizationEndpoint == "" || doc.TokenEndpoint == "" || doc.JWKSURI == "" {
		return oidcDiscovery{}, errors.New("document de découverte OIDC incomplet")
	}
	s.mu.Lock()
	s.discCache[issuer] = cachedDisc{doc: doc, at: time.Now()}
	s.mu.Unlock()
	return doc, nil
}

func randomBase64URL(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *OIDCService) BeginLogin(ctx context.Context, redirectURI string) (authURL string, state string, err error) {
	cfg, _ := s.GetConfig(ctx)
	if !cfg.Enabled || cfg.IssuerURL == "" || cfg.ClientID == "" {
		return "", "", errors.New("SSO OIDC non activé")
	}
	doc, err := s.discover(ctx, cfg.IssuerURL)
	if err != nil {
		return "", "", err
	}

	state, err = randomBase64URL(24)
	if err != nil {
		return "", "", err
	}
	nonce, err := randomBase64URL(24)
	if err != nil {
		return "", "", err
	}
	verifier, err := randomBase64URL(32)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])

	s.mu.Lock()
	now := time.Now()
	for k, v := range s.pending {
		if now.After(v.ExpiresAt) {
			delete(s.pending, k)
		}
	}
	if len(s.pending) > 500 {
		clear(s.pending)
	}
	s.pending[state] = oidcPending{
		Nonce:        nonce,
		CodeVerifier: verifier,
		RedirectURI:  redirectURI,
		ExpiresAt:    now.Add(10 * time.Minute),
	}
	s.mu.Unlock()

	u, err := url.Parse(doc.AuthorizationEndpoint)
	if err != nil {
		return "", "", err
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", cfg.ClientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", cfg.Scopes)
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), state, nil
}

func (s *OIDCService) CompleteLogin(ctx context.Context, state, code string) (string, error) {
	cfg, secretEnc := s.GetConfig(ctx)
	if !cfg.Enabled {
		return "", errors.New("SSO OIDC non activé")
	}

	s.mu.Lock()
	pend, ok := s.pending[state]
	delete(s.pending, state) // usage unique strict anti-rejeu
	s.mu.Unlock()
	if !ok || time.Now().After(pend.ExpiresAt) {
		return "", errors.New("session OIDC expirée ou invalide")
	}

	doc, err := s.discover(ctx, cfg.IssuerURL)
	if err != nil {
		return "", err
	}

	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", code)
	form.Set("redirect_uri", pend.RedirectURI)
	form.Set("client_id", cfg.ClientID)
	form.Set("code_verifier", pend.CodeVerifier)
	if sec := s.decryptSecret(secretEnc); sec != "" {
		form.Set("client_secret", sec)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, doc.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("échange de token OIDC échoué : %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token endpoint OIDC HTTP %d", resp.StatusCode)
	}
	var tokResp struct {
		IDToken string `json:"id_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&tokResp); err != nil {
		return "", err
	}
	if tokResp.IDToken == "" {
		return "", errors.New("id_token absent de la réponse OIDC")
	}

	claims, err := s.verifyIDToken(ctx, doc, cfg.ClientID, pend.Nonce, tokResp.IDToken)
	if err != nil {
		return "", err
	}

	if !isOIDCUserAllowed(cfg.AllowedEmails, claims.Email, claims.EmailVerified, claims.Sub) {
		return "", errors.New("utilisateur OIDC non autorisé sur cette instance")
	}
	if claims.Email != "" {
		return claims.Email, nil
	}
	return claims.Sub, nil
}

type idTokenClaims struct {
	Iss           string `json:"iss"`
	Sub           string `json:"sub"`
	Aud           any    `json:"aud"`
	Exp           int64  `json:"exp"`
	Nonce         string `json:"nonce"`
	Email         string `json:"email"`
	EmailVerified *bool  `json:"email_verified"`
}

func (s *OIDCService) fetchJWKS(ctx context.Context, jwksURI string, force bool) ([]jwkKey, error) {
	if !force {
		s.mu.Lock()
		if c, ok := s.jwksCache[jwksURI]; ok && time.Since(c.at) < 15*time.Minute {
			s.mu.Unlock()
			return c.keys, nil
		}
		s.mu.Unlock()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, jwksURI, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JWKS HTTP %d", resp.StatusCode)
	}
	var doc struct {
		Keys []jwkKey `json:"keys"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&doc); err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.jwksCache[jwksURI] = cachedJWKS{keys: doc.Keys, at: time.Now()}
	s.mu.Unlock()
	return doc.Keys, nil
}

func (s *OIDCService) verifyIDToken(ctx context.Context, doc oidcDiscovery, clientID, expectedNonce, rawJWT string) (*idTokenClaims, error) {
	parts := strings.Split(rawJWT, ".")
	if len(parts) != 3 {
		return nil, errors.New("format JWT id_token invalide")
	}
	hdrBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, errors.New("en-tête JWT invalide")
	}
	var hdr struct {
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil {
		return nil, errors.New("en-tête JWT mal formé")
	}
	switch hdr.Alg {
	case "RS256", "RS384", "RS512", "ES256", "ES384":
	default:
		return nil, fmt.Errorf("algorithme JWT non autorisé : %s", hdr.Alg)
	}

	sigBytes, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return nil, errors.New("signature JWT invalide")
	}
	signingInput := []byte(parts[0] + "." + parts[1])

	keys, err := s.fetchJWKS(ctx, doc.JWKSURI, false)
	if err != nil {
		return nil, fmt.Errorf("récupération JWKS impossible : %w", err)
	}
	if !verifyWithJWKS(keys, hdr.Alg, hdr.Kid, signingInput, sigBytes) {
		// Force un rafraîchissement JWKS une fois en cas de rotation de clés
		keys, err = s.fetchJWKS(ctx, doc.JWKSURI, true)
		if err != nil || !verifyWithJWKS(keys, hdr.Alg, hdr.Kid, signingInput, sigBytes) {
			return nil, errors.New("signature JWT id_token invalide")
		}
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, errors.New("payload JWT invalide")
	}
	var claims idTokenClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, errors.New("claims JWT invalides")
	}

	expectedIss := strings.TrimRight(doc.Issuer, "/")
	if strings.TrimRight(claims.Iss, "/") != expectedIss {
		return nil, errors.New("issuer (iss) id_token invalide")
	}
	if !audContains(claims.Aud, clientID) {
		return nil, errors.New("audience (aud) id_token invalide")
	}
	if claims.Exp <= time.Now().Unix()-30 {
		return nil, errors.New("id_token expiré")
	}
	if subtle.ConstantTimeCompare([]byte(claims.Nonce), []byte(expectedNonce)) != 1 {
		return nil, errors.New("nonce id_token invalide")
	}
	return &claims, nil
}

func audContains(aud any, clientID string) bool {
	switch v := aud.(type) {
	case string:
		return v == clientID
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == clientID {
				return true
			}
		}
	}
	return false
}

func verifyWithJWKS(keys []jwkKey, alg, kid string, signingInput, sig []byte) bool {
	for _, k := range keys {
		if kid != "" && k.Kid != "" && k.Kid != kid {
			continue
		}
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		if verifyJWKSignature(k, alg, signingInput, sig) {
			return true
		}
	}
	return false
}

func verifyJWKSignature(k jwkKey, alg string, signingInput, sig []byte) bool {
	switch k.Kty {
	case "RSA":
		nBytes, err1 := base64.RawURLEncoding.DecodeString(k.N)
		eBytes, err2 := base64.RawURLEncoding.DecodeString(k.E)
		if err1 != nil || err2 != nil || len(nBytes) == 0 || len(eBytes) == 0 {
			return false
		}
		var e int
		for _, b := range eBytes {
			e = e<<8 | int(b)
		}
		if e < 3 {
			return false
		}
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(nBytes), E: e}
		var hFunc crypto.Hash
		var h hash.Hash
		switch alg {
		case "RS256":
			hFunc, h = crypto.SHA256, sha256.New()
		case "RS384":
			hFunc, h = crypto.SHA384, sha512.New384()
		case "RS512":
			hFunc, h = crypto.SHA512, sha512.New()
		default:
			return false
		}
		h.Write(signingInput)
		return rsa.VerifyPKCS1v15(pub, hFunc, h.Sum(nil), sig) == nil

	case "EC":
		xBytes, err1 := base64.RawURLEncoding.DecodeString(k.X)
		yBytes, err2 := base64.RawURLEncoding.DecodeString(k.Y)
		if err1 != nil || err2 != nil {
			return false
		}
		var curve elliptic.Curve
		var h hash.Hash
		var keySize int
		switch alg {
		case "ES256":
			if k.Crv != "P-256" {
				return false
			}
			curve, h, keySize = elliptic.P256(), sha256.New(), 32
		case "ES384":
			if k.Crv != "P-384" {
				return false
			}
			curve, h, keySize = elliptic.P384(), sha512.New384(), 48
		default:
			return false
		}
		if len(sig) != 2*keySize {
			return false
		}
		pub := &ecdsa.PublicKey{
			Curve: curve,
			X:     new(big.Int).SetBytes(xBytes),
			Y:     new(big.Int).SetBytes(yBytes),
		}
		h.Write(signingInput)
		r := new(big.Int).SetBytes(sig[:keySize])
		s := new(big.Int).SetBytes(sig[keySize:])
		return ecdsa.Verify(pub, h.Sum(nil), r, s)
	}
	return false
}

func isOIDCUserAllowed(allowedRaw, email string, emailVerified *bool, sub string) bool {
	email = strings.TrimSpace(email)
	sub = strings.TrimSpace(sub)
	emailOK := email != "" && (emailVerified == nil || *emailVerified)
	for _, entry := range strings.Split(allowedRaw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if emailOK && strings.EqualFold(entry, email) {
			return true
		}
		if sub != "" && entry == sub {
			return true
		}
	}
	return false
}
