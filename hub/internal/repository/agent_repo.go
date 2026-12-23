package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"moenito/hub/internal/domain"
)

type AgentRepo struct{ db *sql.DB }

func NewAgentRepo(db *sql.DB) *AgentRepo { return &AgentRepo{db: db} }

func scanAgent(row interface{ Scan(dest ...any) error }) (*domain.Agent, error) {
	var a domain.Agent
	var capsRaw string
	var lastSeen sql.NullInt64
	err := row.Scan(
		&a.ID, &a.Name, &a.TokenHash, &a.TokenPrefix,
		&a.Hostname, &a.OS, &a.Arch, &a.Kernel,
		&a.CPUCores, &a.MemTotal, &a.AgentVersion, &capsRaw,
		&a.Status, &lastSeen, &a.CreatedAt, &a.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if lastSeen.Valid {
		a.LastSeenAt = lastSeen.Int64
	}
	_ = json.Unmarshal([]byte(capsRaw), &a.Capabilities)
	if a.Capabilities == nil {
		a.Capabilities = []string{}
	}
	return &a, nil
}

const agentCols = `id, name, token_hash, token_prefix, hostname, os, arch, kernel, cpu_cores, mem_total, agent_version, capabilities, status, last_seen_at, created_at, updated_at`

func (r *AgentRepo) Create(ctx context.Context, a domain.Agent) error {
	caps, _ := json.Marshal(a.Capabilities)
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO agents (`+agentCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Name, a.TokenHash, a.TokenPrefix,
		a.Hostname, a.OS, a.Arch, a.Kernel,
		a.CPUCores, a.MemTotal, a.AgentVersion, string(caps),
		a.Status, nil, a.CreatedAt, a.UpdatedAt)
	return err
}

func (r *AgentRepo) List(ctx context.Context) ([]domain.Agent, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT `+agentCols+` FROM agents ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Agent
	for rows.Next() {
		a, err := scanAgent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (r *AgentRepo) GetByID(ctx context.Context, id string) (*domain.Agent, error) {
	a, err := scanAgent(r.db.QueryRowContext(ctx, `SELECT `+agentCols+` FROM agents WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func (r *AgentRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*domain.Agent, error) {
	a, err := scanAgent(r.db.QueryRowContext(ctx, `SELECT `+agentCols+` FROM agents WHERE token_hash = ?`, tokenHash))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func (r *AgentRepo) UpdateMeta(ctx context.Context, a domain.Agent) error {
	caps, _ := json.Marshal(a.Capabilities)
	_, err := r.db.ExecContext(ctx,
		`UPDATE agents SET hostname=?, os=?, arch=?, kernel=?, cpu_cores=?, mem_total=?, agent_version=?, capabilities=?, status=?, last_seen_at=?, updated_at=? WHERE id=?`,
		a.Hostname, a.OS, a.Arch, a.Kernel, a.CPUCores, a.MemTotal, a.AgentVersion, string(caps), a.Status, a.LastSeenAt, a.UpdatedAt, a.ID)
	return err
}

func (r *AgentRepo) SetStatus(ctx context.Context, id, status string, lastSeen int64) error {
	if lastSeen > 0 {
		_, err := r.db.ExecContext(ctx, `UPDATE agents SET status=?, last_seen_at=?, updated_at=? WHERE id=?`, status, lastSeen, lastSeen, id)
		return err
	}
	_, err := r.db.ExecContext(ctx, `UPDATE agents SET status=? WHERE id=?`, status, id)
	return err
}

func (r *AgentRepo) Rename(ctx context.Context, id, name string, now int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE agents SET name=?, updated_at=? WHERE id=?`, name, now, id)
	return err
}

func (r *AgentRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM agents WHERE id=?`, id)
	return err
}

func (r *AgentRepo) MarkAllOffline(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `UPDATE agents SET status='offline' WHERE status='online'`)
	return err
}
