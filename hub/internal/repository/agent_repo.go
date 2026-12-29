package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"moenito/hub/internal/domain"
)

type AgentRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewAgentRepo(db *sql.DB) *AgentRepo { return &AgentRepo{db: db, readDB: db} }

func (r *AgentRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

func scanAgent(row interface{ Scan(dest ...any) error }) (*domain.Agent, error) {
	var a domain.Agent
	var capsRaw, tagsRaw, exclRaw string
	var lastSeen sql.NullInt64
	err := row.Scan(
		&a.ID, &a.Name, &a.TokenHash, &a.TokenPrefix,
		&a.Hostname, &a.OS, &a.Arch, &a.Kernel,
		&a.CPUCores, &a.MemTotal, &a.AgentVersion, &capsRaw,
		&a.Status, &lastSeen, &a.MaintenanceUntil, &a.Notes, &tagsRaw, &exclRaw,
		&a.CreatedAt, &a.UpdatedAt,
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
	_ = json.Unmarshal([]byte(tagsRaw), &a.Tags)
	if a.Tags == nil {
		a.Tags = []string{}
	}
	_ = json.Unmarshal([]byte(exclRaw), &a.AlertExclusions)
	return &a, nil
}

const agentCols = `id, name, token_hash, token_prefix, hostname, os, arch, kernel, cpu_cores, mem_total, agent_version, capabilities, status, last_seen_at, maintenance_until, notes, tags, alert_exclusions, created_at, updated_at`

func (r *AgentRepo) Create(ctx context.Context, a domain.Agent) error {
	caps, _ := json.Marshal(a.Capabilities)
	tags := a.Tags
	if tags == nil {
		tags = []string{}
	}
	tagsJSON, _ := json.Marshal(tags)
	exclJSON, _ := json.Marshal(a.AlertExclusions)
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO agents (`+agentCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, a.Name, a.TokenHash, a.TokenPrefix,
		a.Hostname, a.OS, a.Arch, a.Kernel,
		a.CPUCores, a.MemTotal, a.AgentVersion, string(caps),
		a.Status, nil, a.MaintenanceUntil, a.Notes, string(tagsJSON), string(exclJSON),
		a.CreatedAt, a.UpdatedAt)
	return err
}

func (r *AgentRepo) List(ctx context.Context) ([]domain.Agent, error) {
	rows, err := r.readDB.QueryContext(ctx, `SELECT `+agentCols+` FROM agents ORDER BY name ASC`)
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
	a, err := scanAgent(r.readDB.QueryRowContext(ctx, `SELECT `+agentCols+` FROM agents WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return a, err
}

func (r *AgentRepo) GetByTokenHash(ctx context.Context, tokenHash string) (*domain.Agent, error) {
	a, err := scanAgent(r.readDB.QueryRowContext(ctx, `SELECT `+agentCols+` FROM agents WHERE token_hash = ?`, tokenHash))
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

func (r *AgentRepo) UpdateProfile(ctx context.Context, id string, name *string, notes *string, tags *[]string, excl *domain.AlertExclusions, now int64) error {
	if name != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE agents SET name=?, updated_at=? WHERE id=?`, *name, now, id); err != nil {
			return err
		}
	}
	if notes != nil {
		if _, err := r.db.ExecContext(ctx, `UPDATE agents SET notes=?, updated_at=? WHERE id=?`, *notes, now, id); err != nil {
			return err
		}
	}
	if tags != nil {
		b, _ := json.Marshal(*tags)
		if _, err := r.db.ExecContext(ctx, `UPDATE agents SET tags=?, updated_at=? WHERE id=?`, string(b), now, id); err != nil {
			return err
		}
	}
	if excl != nil {
		b, _ := json.Marshal(*excl)
		if _, err := r.db.ExecContext(ctx, `UPDATE agents SET alert_exclusions=?, updated_at=? WHERE id=?`, string(b), now, id); err != nil {
			return err
		}
	}
	return nil
}

type AgentAlertContext struct {
	MaintenanceUntil int64
	Tags             []string
	Exclusions       domain.AlertExclusions
}

func (r *AgentRepo) GetAlertContext(ctx context.Context, id string) (AgentAlertContext, error) {
	var out AgentAlertContext
	var tagsRaw, exclRaw string
	err := r.readDB.QueryRowContext(ctx,
		`SELECT maintenance_until, tags, alert_exclusions FROM agents WHERE id=?`, id).
		Scan(&out.MaintenanceUntil, &tagsRaw, &exclRaw)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	_ = json.Unmarshal([]byte(tagsRaw), &out.Tags)
	_ = json.Unmarshal([]byte(exclRaw), &out.Exclusions)
	return out, nil
}

func (r *AgentRepo) SetMaintenance(ctx context.Context, id string, until, now int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE agents SET maintenance_until=?, updated_at=? WHERE id=?`, until, now, id)
	return err
}

func (r *AgentRepo) GetMaintenanceUntil(ctx context.Context, id string) (int64, error) {
	var until int64
	err := r.readDB.QueryRowContext(ctx, `SELECT maintenance_until FROM agents WHERE id=?`, id).Scan(&until)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return until, err
}

func (r *AgentRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM agents WHERE id=?`, id)
	return err
}

func (r *AgentRepo) MarkAllOffline(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `UPDATE agents SET status='offline' WHERE status='online'`)
	return err
}
