package repository

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"moenito/hub/internal/domain"
)

type APITokenRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewAPITokenRepo(db *sql.DB) *APITokenRepo {
	return &APITokenRepo{db: db, readDB: db}
}

func (r *APITokenRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

func HashAPIToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (r *APITokenRepo) Create(ctx context.Context, name, scopes string) (*domain.APIToken, string, error) {
	name = strings.TrimSpace(name)
	if len(name) < 1 || len(name) > 64 {
		return nil, "", errors.New("le nom du token doit contenir entre 1 et 64 caractères")
	}
	scopes = normalizeTokenScopes(scopes)
	idBytes := make([]byte, 8)
	_, _ = rand.Read(idBytes)
	tokBytes := make([]byte, 24)
	if _, err := rand.Read(tokBytes); err != nil {
		return nil, "", err
	}
	rawToken := "mro_" + hex.EncodeToString(tokBytes)
	hash := HashAPIToken(rawToken)
	prefix := rawToken[:12]
	now := time.Now().Unix()
	t := domain.APIToken{
		ID:          hex.EncodeToString(idBytes),
		Name:        name,
		TokenPrefix: prefix,
		Scopes:      scopes,
		CreatedAt:   now,
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO api_tokens (id, name, token_hash, token_prefix, scopes, last_used_at, created_at) VALUES (?, ?, ?, ?, ?, 0, ?)`,
		t.ID, t.Name, hash, t.TokenPrefix, t.Scopes, t.CreatedAt)
	if err != nil {
		return nil, "", err
	}
	return &t, rawToken, nil
}

func (r *APITokenRepo) List(ctx context.Context) ([]domain.APIToken, error) {
	rows, err := r.readDB.QueryContext(ctx,
		`SELECT id, name, token_prefix, scopes, last_used_at, created_at FROM api_tokens ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.APIToken{}
	for rows.Next() {
		var t domain.APIToken
		if err := rows.Scan(&t.ID, &t.Name, &t.TokenPrefix, &t.Scopes, &t.LastUsedAt, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *APITokenRepo) FindByRawToken(ctx context.Context, raw string) (*domain.APIToken, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, "mro_") || len(raw) < 20 {
		return nil, nil
	}
	hash := HashAPIToken(raw)
	var t domain.APIToken
	err := r.readDB.QueryRowContext(ctx,
		`SELECT id, name, token_prefix, scopes, last_used_at, created_at FROM api_tokens WHERE token_hash=?`,
		hash).Scan(&t.ID, &t.Name, &t.TokenPrefix, &t.Scopes, &t.LastUsedAt, &t.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

func (r *APITokenRepo) TouchLastUsed(ctx context.Context, id string, now int64) {
	_, _ = r.db.ExecContext(ctx, `UPDATE api_tokens SET last_used_at=? WHERE id=?`, now, id)
}

func (r *APITokenRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM api_tokens WHERE id=?`, id)
	return err
}

func normalizeTokenScopes(raw string) string {
	allowed := map[string]bool{"read": true, "metrics": true}
	seen := make(map[string]bool)
	var out []string
	for _, p := range strings.Split(strings.ToLower(raw), ",") {
		p = strings.TrimSpace(p)
		if allowed[p] && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return "read,metrics"
	}
	return strings.Join(out, ",")
}

func TokenHasScope(scopes, required string) bool {
	for _, p := range strings.Split(scopes, ",") {
		if strings.TrimSpace(p) == required {
			return true
		}
	}
	return false
}
