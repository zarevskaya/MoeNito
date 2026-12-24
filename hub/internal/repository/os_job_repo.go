package repository

import (
	"context"
	"database/sql"
	"time"
)

type OSUpdateJob struct {
	ID         string `json:"id"`
	AgentID    string `json:"agent_id"`
	Action     string `json:"action"`
	Status     string `json:"status"`
	Logs       string `json:"logs"`
	Error      string `json:"error"`
	StartedAt  int64  `json:"started_at"`
	FinishedAt *int64 `json:"finished_at,omitempty"`
}

type OSJobRepo struct {
	db *sql.DB
}

func NewOSJobRepo(db *sql.DB) *OSJobRepo {
	return &OSJobRepo{db: db}
}

func (r *OSJobRepo) Create(ctx context.Context, j OSUpdateJob) error {
	_, err := r.db.ExecContext(ctx, `INSERT INTO os_update_jobs (id, agent_id, action, status, logs, error, started_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		j.ID, j.AgentID, j.Action, j.Status, j.Logs, j.Error, j.StartedAt,
	)
	return err
}

func (r *OSJobRepo) FinishWithLogs(ctx context.Context, id, status, errMsg, logs string) error {
	now := time.Now().Unix()
	_, err := r.db.ExecContext(ctx, `UPDATE os_update_jobs SET status = ?, error = ?, logs = ?, finished_at = ? WHERE id = ?`,
		status, errMsg, logs, now, id)
	return err
}

func (r *OSJobRepo) MarkOrphansInterrupted(ctx context.Context) error {
	now := time.Now().Unix()
	_, err := r.db.ExecContext(ctx,
		`UPDATE os_update_jobs SET status = 'error', error = 'interrupted', finished_at = ? WHERE status = 'running'`,
		now)
	return err
}

func (r *OSJobRepo) PurgeOlderThan(ctx context.Context, cutoff int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM os_update_jobs WHERE started_at < ?`, cutoff)
	return err
}

func (r *OSJobRepo) ListByAgent(ctx context.Context, agentID string, limit int) ([]OSUpdateJob, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, agent_id, action, status, logs, error, started_at, finished_at
		FROM os_update_jobs WHERE agent_id = ? ORDER BY started_at DESC LIMIT ?`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []OSUpdateJob{}
	for rows.Next() {
		var j OSUpdateJob
		var fin sql.NullInt64
		if err := rows.Scan(&j.ID, &j.AgentID, &j.Action, &j.Status, &j.Logs, &j.Error, &j.StartedAt, &fin); err != nil {
			return nil, err
		}
		if fin.Valid {
			v := fin.Int64
			j.FinishedAt = &v
		}
		out = append(out, j)
	}
	return out, rows.Err()
}
