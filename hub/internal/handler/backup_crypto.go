package handler

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"

	"golang.org/x/crypto/argon2"
)

const (
	backupEnvelopeFormat = "moenito-backup-v1"
	backupKDFName        = "argon2id"
	backupCipherName     = "aes-256-gcm"
	backupMinPasswordLen = 8

	backupArgonTime    uint32 = 3
	backupArgonMemory  uint32 = 64 * 1024 // 64 MiB
	backupArgonThreads uint8  = 4
	backupKeyLen       uint32 = 32
)

type backupKDFParams struct {
	Time    uint32 `json:"time"`
	Memory  uint32 `json:"memory"`
	Threads uint8  `json:"threads"`
}

type encryptedBackupEnvelope struct {
	Format     string          `json:"format"`
	KDF        string          `json:"kdf"`
	KDFParams  backupKDFParams `json:"kdf_params"`
	Cipher     string          `json:"cipher"`
	Salt       string          `json:"salt"`
	Nonce      string          `json:"nonce"`
	Ciphertext string          `json:"ciphertext"`
}

func encryptBackupPayload(plaintext []byte, password string) (*encryptedBackupEnvelope, error) {
	if len(password) < backupMinPasswordLen {
		return nil, errors.New("le mot de passe doit contenir au moins 8 caractères")
	}
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, err
	}
	key := argon2.IDKey([]byte(password), salt, backupArgonTime, backupArgonMemory, backupArgonThreads, backupKeyLen)
	defer zeroBytes(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	ct := gcm.Seal(nil, nonce, plaintext, []byte(backupEnvelopeFormat))
	return &encryptedBackupEnvelope{
		Format: backupEnvelopeFormat,
		KDF:    backupKDFName,
		KDFParams: backupKDFParams{
			Time:    backupArgonTime,
			Memory:  backupArgonMemory,
			Threads: backupArgonThreads,
		},
		Cipher:     backupCipherName,
		Salt:       base64.StdEncoding.EncodeToString(salt),
		Nonce:      base64.StdEncoding.EncodeToString(nonce),
		Ciphertext: base64.StdEncoding.EncodeToString(ct),
	}, nil
}

func decryptBackupPayload(env *encryptedBackupEnvelope, password string) ([]byte, error) {
	if env == nil || env.Format != backupEnvelopeFormat || env.KDF != backupKDFName || env.Cipher != backupCipherName {
		return nil, errors.New("fichier de sauvegarde chiffré MoeNito invalide")
	}
	if password == "" {
		return nil, errors.New("le mot de passe de déchiffrement est requis")
	}
	// Bornes de sécurité sur les paramètres Argon2id pour éviter tout DoS mémoire/CPU
	if env.KDFParams.Time < 1 || env.KDFParams.Time > 10 ||
		env.KDFParams.Memory < 8*1024 || env.KDFParams.Memory > 256*1024 ||
		env.KDFParams.Threads < 1 || env.KDFParams.Threads > 16 {
		return nil, errors.New("paramètres de chiffrement invalides")
	}
	salt, err := base64.StdEncoding.DecodeString(env.Salt)
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return nil, errors.New("sel cryptographique invalide")
	}
	nonce, err := base64.StdEncoding.DecodeString(env.Nonce)
	if err != nil {
		return nil, errors.New("nonce cryptographique invalide")
	}
	ct, err := base64.StdEncoding.DecodeString(env.Ciphertext)
	if err != nil || len(ct) == 0 {
		return nil, errors.New("contenu chiffré invalide")
	}

	key := argon2.IDKey([]byte(password), salt, env.KDFParams.Time, env.KDFParams.Memory, env.KDFParams.Threads, backupKeyLen)
	defer zeroBytes(key)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	if len(nonce) != gcm.NonceSize() {
		return nil, errors.New("taille de nonce invalide")
	}
	plaintext, err := gcm.Open(nil, nonce, ct, []byte(backupEnvelopeFormat))
	if err != nil {
		return nil, errors.New("mot de passe incorrect ou sauvegarde corrompue")
	}
	return plaintext, nil
}

func zeroBytes(b []byte) {
	for i := range b {
		b[i] = 0
	}
}
