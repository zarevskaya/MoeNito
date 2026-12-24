package service

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// GenerateTOTPSecret génère une clé secrète Base32 (160 bits, standard RFC 6238).
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b), nil
}

// FormatTOTPURI génère l'URI otpauth:// compatible Authy, Aegis, Google Authenticator, Bitwarden, etc.
func FormatTOTPURI(username, secret string) string {
	label := url.PathEscape("MoeNito:" + username)
	return fmt.Sprintf("otpauth://totp/%s?secret=%s&issuer=MoeNito&algorithm=SHA1&digits=6&period=30", label, secret)
}

// GenerateTOTPCode calcule le code TOTP 6 chiffres à un instant donné.
func GenerateTOTPCode(secret string, now time.Time) (string, error) {
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) == 0 {
		return "", fmt.Errorf("invalid totp secret")
	}
	return computeTOTP(key, uint64(now.Unix()/30)), nil
}

// VerifyTOTPCode valide un code 6 chiffres avec tolérance ±1 fenêtre de 30 s.
func VerifyTOTPCode(secret, code string, now time.Time) bool {
	_, ok := VerifyTOTPCodeWithStep(secret, code, now)
	return ok
}

// VerifyTOTPCodeWithStep valide un code 6 chiffres et retourne le pas temporel (step) correspondant
// afin de permettre la détection de rejeu (replay protection).
func VerifyTOTPCodeWithStep(secret, code string, now time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(code) != 6 {
		return 0, false
	}
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(strings.TrimSpace(secret)))
	if err != nil || len(key) == 0 {
		return 0, false
	}
	step := now.Unix() / 30
	for offset := int64(-1); offset <= 1; offset++ {
		s := step + offset
		expected := computeTOTP(key, uint64(s))
		if subtle.ConstantTimeCompare([]byte(code), []byte(expected)) == 1 {
			return s, true
		}
	}
	return 0, false
}

func computeTOTP(key []byte, counter uint64) string {
	var buf [8]byte
	binary.BigEndian.PutUint64(buf[:], counter)
	mac := hmac.New(sha1.New, key)
	_, _ = mac.Write(buf[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := (uint32(sum[off]&0x7f) << 24) |
		(uint32(sum[off+1]) << 16) |
		(uint32(sum[off+2]) << 8) |
		uint32(sum[off+3])
	return fmt.Sprintf("%06d", bin%1000000)
}
