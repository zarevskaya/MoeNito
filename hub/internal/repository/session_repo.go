package repository

import (
	"context"
	"database/sql"
	"errors"

	"moenito/hub/internal/domain"
)

type SessionRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewSessionRepo(db *sql.DB) *SessionRepo { return &SessionRepo{db: db, readDB: db} }

func (r *SessionRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

func (r *SessionRepo) Create(ctx context.Context, s domain.Session) error {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO sessions (token_hash, user_id, ip, user_agent, expires_at, last_seen_at, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		s.TokenHash, s.UserID, s.IP, s.UserAgent, s.ExpiresAt, s.LastSeenAt, s.CreatedAt)
	return err
}

func (r *SessionRepo) Get(ctx context.Context, tokenHash string) (*domain.Session, error) {
	var s domain.Session
	err := r.readDB.QueryRowContext(ctx,
		`SELECT token_hash, user_id, ip, user_agent, expires_at, last_seen_at, created_at FROM sessions WHERE token_hash = ?`,
		tokenHash).Scan(&s.TokenHash, &s.UserID, &s.IP, &s.UserAgent, &s.ExpiresAt, &s.LastSeenAt, &s.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *SessionRepo) Touch(ctx context.Context, tokenHash string, now, newExpires int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ?, expires_at = ? WHERE token_hash = ?`, now, newExpires, tokenHash)
	return err
}

func (r *SessionRepo) Delete(ctx context.Context, tokenHash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash)
	return err
}

func (r *SessionRepo) PurgeExpired(ctx context.Context, now int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at < ?`, now)
	return err
}

func (r *SessionRepo) DeleteOtherSessions(ctx context.Context, userID int64, keepTokenHash string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ? AND token_hash <> ?`, userID, keepTokenHash)
	return err
}
