package repository

import (
	"context"
	"database/sql"
	"errors"

	"moenito/hub/internal/domain"
)

type UserRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewUserRepo(db *sql.DB) *UserRepo { return &UserRepo{db: db, readDB: db} }

func (r *UserRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

func (r *UserRepo) HasAny(ctx context.Context) (bool, error) {
	var c int
	if err := r.readDB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users`).Scan(&c); err != nil {
		return false, err
	}
	return c > 0, nil
}

func (r *UserRepo) CreateAdmin(ctx context.Context, username, passwordHash string, now int64) (*domain.User, error) {
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO users (id, username, password_hash, created_at, updated_at) VALUES (1, ?, ?, ?, ?)`,
		username, passwordHash, now, now)
	if err != nil {
		return nil, err
	}
	return &domain.User{ID: 1, Username: username, PasswordHash: passwordHash, CreatedAt: now, UpdatedAt: now}, nil
}

func (r *UserRepo) GetByUsername(ctx context.Context, username string) (*domain.User, error) {
	var u domain.User
	err := r.readDB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, created_at, updated_at FROM users WHERE username = ?`,
		username).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepo) GetAdmin(ctx context.Context) (*domain.User, error) {
	var u domain.User
	err := r.readDB.QueryRowContext(ctx,
		`SELECT id, username, password_hash, created_at, updated_at FROM users WHERE id = 1`,
	).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

func (r *UserRepo) UpdatePassword(ctx context.Context, userID int64, passwordHash string, now int64) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE users SET password_hash = ?, updated_at = ? WHERE id = ?`,
		passwordHash, now, userID)
	return err
}
