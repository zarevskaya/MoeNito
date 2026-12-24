package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
	"moenito/hub/internal/service/notifiers"
)

var (
	ErrAlreadySetup       = errors.New("admin account already configured")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrWeakPassword       = errors.New("password must be at least 10 characters")
	ErrInvalidUsername    = errors.New("username must be 2 to 48 characters")
	ErrTOTPRequired       = errors.New("totp code required")
	ErrInvalidTOTP        = errors.New("invalid totp code")
	ErrTOTPUnavailable    = errors.New("totp verification unavailable")
)

// Hash factice Argon2id (mêmes paramètres) utilisé lorsque l'utilisateur n'existe pas,
// afin d'éviter toute énumération du nom d'utilisateur par canal temporel.
var dummyArgon2Hash = fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$AAAAAAAAAAAAAAAAAAAAAA$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA",
	argon2.Version, argonMemory, argonTime, argonThreads)

const (
	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
)

type AuthService struct {
	users        *repository.UserRepo
	sessions     *repository.SessionRepo
	settings     *repository.SettingsRepo
	cipher       *notifiers.SecretCipher
	sessionTTL   time.Duration
	totpMu       sync.Mutex
	lastTOTPStep int64
}

func NewAuthService(users *repository.UserRepo, sessions *repository.SessionRepo, ttl time.Duration, settings *repository.SettingsRepo, cipher *notifiers.SecretCipher) *AuthService {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return &AuthService{users: users, sessions: sessions, settings: settings, cipher: cipher, sessionTTL: ttl}
}

func (s *AuthService) NeedsSetup(ctx context.Context) (bool, error) {
	has, err := s.users.HasAny(ctx)
	return !has, err
}

func (s *AuthService) SetupAdmin(ctx context.Context, username, password, ip, ua string) (*domain.User, string, error) {
	has, err := s.users.HasAny(ctx)
	if err != nil {
		return nil, "", err
	}
	if has {
		return nil, "", ErrAlreadySetup
	}
	username = strings.TrimSpace(username)
	if len(username) < 2 || len(username) > 48 {
		return nil, "", ErrInvalidUsername
	}
	if len(password) < 10 || len(password) > 256 {
		return nil, "", ErrWeakPassword
	}
	hash, err := HashPassword(password)
	if err != nil {
		return nil, "", err
	}
	now := time.Now().Unix()
	u, err := s.users.CreateAdmin(ctx, username, hash, now)
	if err != nil {
		return nil, "", err
	}
	token, err := s.createSession(ctx, u.ID, ip, ua, now)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *AuthService) Login(ctx context.Context, username, password, totpCode, ip, ua string) (*domain.User, string, error) {
	u, err := s.users.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return nil, "", err
	}
	if u == nil {
		_ = VerifyPassword(password, dummyArgon2Hash)
		return nil, "", ErrInvalidCredentials
	}
	if !VerifyPassword(password, u.PasswordHash) {
		return nil, "", ErrInvalidCredentials
	}
	secret, enabled, err := s.getTOTPSecret(ctx)
	if err != nil {
		return nil, "", err
	}
	if enabled {
		if strings.TrimSpace(totpCode) == "" {
			return nil, "", ErrTOTPRequired
		}
		if !s.verifyAndConsumeTOTP(ctx, secret, totpCode) {
			return nil, "", ErrInvalidTOTP
		}
	}
	now := time.Now().Unix()
	token, err := s.createSession(ctx, u.ID, ip, ua, now)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
}

func (s *AuthService) ChangePassword(ctx context.Context, currentPassword, newPassword, currentRawToken string) error {
	if len(newPassword) < 10 || len(newPassword) > 256 {
		return ErrWeakPassword
	}
	u, err := s.users.GetAdmin(ctx)
	if err != nil || u == nil {
		return ErrInvalidCredentials
	}
	if !VerifyPassword(currentPassword, u.PasswordHash) {
		return ErrInvalidCredentials
	}
	hash, err := HashPassword(newPassword)
	if err != nil {
		return err
	}
	if err := s.users.UpdatePassword(ctx, u.ID, hash, time.Now().Unix()); err != nil {
		return err
	}
	if strings.TrimSpace(currentRawToken) != "" {
		_ = s.sessions.DeleteOtherSessions(ctx, u.ID, HashToken(currentRawToken))
	}
	return nil
}

func (s *AuthService) TOTPEnabled(ctx context.Context) bool {
	_, enabled, err := s.getTOTPSecret(ctx)
	return err == nil && enabled
}

func (s *AuthService) BeginTOTPSetup(ctx context.Context) (secret, uri string, err error) {
	if s.settings == nil || s.cipher == nil {
		return "", "", errors.New("stockage TOTP indisponible")
	}
	u, err := s.users.GetAdmin(ctx)
	if err != nil || u == nil {
		return "", "", ErrInvalidCredentials
	}
	secret, err = GenerateTOTPSecret()
	if err != nil {
		return "", "", err
	}
	enc, err := s.cipher.Encrypt("admin_totp_pending", secret)
	if err != nil {
		return "", "", err
	}
	if err := s.settings.Set(ctx, "admin_totp_pending", enc, time.Now().Unix()); err != nil {
		return "", "", err
	}
	return secret, FormatTOTPURI(u.Username, secret), nil
}

func (s *AuthService) ConfirmTOTPEnable(ctx context.Context, code string) error {
	if s.settings == nil || s.cipher == nil {
		return errors.New("stockage TOTP indisponible")
	}
	all, err := s.settings.GetAll(ctx)
	if err != nil {
		return err
	}
	var encPending string
	if raw, ok := all["admin_totp_pending"]; ok {
		_ = json.Unmarshal(raw, &encPending)
	}
	if encPending == "" {
		return errors.New("aucune configuration 2FA en attente")
	}
	secret, err := s.cipher.Decrypt("admin_totp_pending", encPending)
	if err != nil {
		return errors.New("secret 2FA invalide")
	}
	step, ok := VerifyTOTPCodeWithStep(secret, code, time.Now())
	if !ok {
		return ErrInvalidTOTP
	}
	encFinal, err := s.cipher.Encrypt("admin_totp_secret", secret)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	if err := s.settings.Set(ctx, "admin_totp_secret", encFinal, now); err != nil {
		return err
	}
	s.totpMu.Lock()
	if step > s.lastTOTPStep {
		s.lastTOTPStep = step
	}
	s.totpMu.Unlock()
	_ = s.settings.Set(ctx, "admin_totp_last_step", step, now)
	_ = s.settings.Set(ctx, "admin_totp_pending", "", now)
	return nil
}

func (s *AuthService) DisableTOTP(ctx context.Context, password string) error {
	if s.settings == nil {
		return errors.New("stockage TOTP indisponible")
	}
	u, err := s.users.GetAdmin(ctx)
	if err != nil || u == nil || !VerifyPassword(password, u.PasswordHash) {
		return ErrInvalidCredentials
	}
	now := time.Now().Unix()
	s.totpMu.Lock()
	s.lastTOTPStep = 0
	s.totpMu.Unlock()
	_ = s.settings.Set(ctx, "admin_totp_last_step", int64(0), now)
	_ = s.settings.Set(ctx, "admin_totp_pending", "", now)
	return s.settings.Set(ctx, "admin_totp_secret", "", now)
}

func (s *AuthService) verifyAndConsumeTOTP(ctx context.Context, secret, code string) bool {
	s.totpMu.Lock()
	defer s.totpMu.Unlock()

	step, ok := VerifyTOTPCodeWithStep(secret, code, time.Now())
	if !ok {
		return false
	}
	lastStep := s.lastTOTPStep
	if s.settings != nil {
		if all, err := s.settings.GetAll(ctx); err == nil {
			if raw, exists := all["admin_totp_last_step"]; exists {
				var persisted int64
				if json.Unmarshal(raw, &persisted) == nil && persisted > lastStep {
					lastStep = persisted
				}
			}
		}
	}
	if step <= lastStep {
		return false
	}
	s.lastTOTPStep = step
	if s.settings != nil {
		_ = s.settings.Set(ctx, "admin_totp_last_step", step, time.Now().Unix())
	}
	return true
}

func (s *AuthService) getTOTPSecret(ctx context.Context) (string, bool, error) {
	if s.settings == nil || s.cipher == nil {
		return "", false, nil
	}
	all, err := s.settings.GetAll(ctx)
	if err != nil {
		return "", false, fmt.Errorf("%w: %v", ErrTOTPUnavailable, err)
	}
	var enc string
	if raw, ok := all["admin_totp_secret"]; ok {
		if uerr := json.Unmarshal(raw, &enc); uerr != nil {
			return "", false, fmt.Errorf("%w: invalid stored secret", ErrTOTPUnavailable)
		}
	}
	if strings.TrimSpace(enc) == "" {
		return "", false, nil
	}
	secret, err := s.cipher.Decrypt("admin_totp_secret", enc)
	if err != nil || strings.TrimSpace(secret) == "" {
		return "", false, fmt.Errorf("%w: cannot decrypt secret", ErrTOTPUnavailable)
	}
	return secret, true, nil
}

func (s *AuthService) Authenticate(ctx context.Context, rawToken string) (*domain.User, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, nil
	}
	hash := HashToken(rawToken)
	sess, err := s.sessions.Get(ctx, hash)
	if err != nil || sess == nil {
		return nil, err
	}
	now := time.Now().Unix()
	if sess.ExpiresAt < now {
		_ = s.sessions.Delete(ctx, hash)
		return nil, nil
	}
	if now-sess.LastSeenAt > 300 {
		_ = s.sessions.Touch(ctx, hash, now, now+int64(s.sessionTTL.Seconds()))
	}
	return s.users.GetAdmin(ctx)
}

func (s *AuthService) Logout(ctx context.Context, rawToken string) error {
	if strings.TrimSpace(rawToken) == "" {
		return nil
	}
	return s.sessions.Delete(ctx, HashToken(rawToken))
}

func (s *AuthService) createSession(ctx context.Context, userID int64, ip, ua string, now int64) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	raw := base64.RawURLEncoding.EncodeToString(b)
	err := s.sessions.Create(ctx, domain.Session{
		TokenHash:  HashToken(raw),
		UserID:     userID,
		IP:         ip,
		UserAgent:  truncate(ua, 250),
		ExpiresAt:  now + int64(s.sessionTTL.Seconds()),
		LastSeenAt: now,
		CreatedAt:  now,
	})
	return raw, err
}

func HashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func HashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(hash),
	), nil
}

func VerifyPassword(password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != fmt.Sprintf("v=%d", argon2.Version) {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	if m < 1024 || m > 512*1024 || t < 1 || t > 16 || p < 1 || p > 16 {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) == 0 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) == 0 {
		return false
	}
	got := argon2.IDKey([]byte(password), salt, t, m, p, uint32(len(expected)))
	return subtle.ConstantTimeCompare(got, expected) == 1
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max]
}
