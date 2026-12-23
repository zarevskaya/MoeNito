package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"golang.org/x/crypto/argon2"

	"moenito/hub/internal/domain"
	"moenito/hub/internal/repository"
)

var (
	ErrAlreadySetup       = errors.New("admin account already configured")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrWeakPassword       = errors.New("password must be at least 10 characters")
	ErrInvalidUsername    = errors.New("username must be 2 to 48 characters")
)

const (
	argonTime    uint32 = 3
	argonMemory  uint32 = 64 * 1024
	argonThreads uint8  = 2
	argonKeyLen  uint32 = 32
)

type AuthService struct {
	users      *repository.UserRepo
	sessions   *repository.SessionRepo
	sessionTTL time.Duration
}

func NewAuthService(users *repository.UserRepo, sessions *repository.SessionRepo, ttl time.Duration) *AuthService {
	if ttl <= 0 {
		ttl = 7 * 24 * time.Hour
	}
	return &AuthService{users: users, sessions: sessions, sessionTTL: ttl}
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

func (s *AuthService) Login(ctx context.Context, username, password, ip, ua string) (*domain.User, string, error) {
	u, err := s.users.GetByUsername(ctx, strings.TrimSpace(username))
	if err != nil {
		return nil, "", err
	}
	if u == nil || !VerifyPassword(password, u.PasswordHash) {
		return nil, "", ErrInvalidCredentials
	}
	now := time.Now().Unix()
	token, err := s.createSession(ctx, u.ID, ip, ua, now)
	if err != nil {
		return nil, "", err
	}
	return u, token, nil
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
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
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
