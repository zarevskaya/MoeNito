package repository

import (
	"context"
	"database/sql"
)

type ConnectionEvent struct {
	ID          int64
	AgentID     string
	EventType   string // "connected" | "micro_drop" | "disconnected"
	Level       string // "info" | "warn" | "err"
	ReasonCode  string
	ReasonText  string
	RawError    string
	DurationSec int64
	CreatedAt   int64
}

type ConnEventRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewConnEventRepo(db *sql.DB) *ConnEventRepo {
	return &ConnEventRepo{db: db, readDB: db}
}

func (r *ConnEventRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

func (r *ConnEventRepo) Insert(ctx context.Context, ev ConnectionEvent) error {
	_, err := r.db.ExecContext(ctx, `
		INSERT INTO agent_connection_events (agent_id, event_type, level, reason_code, reason_text, raw_error, duration_sec, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.AgentID, ev.EventType, ev.Level, ev.ReasonCode, ev.ReasonText, ev.RawError, ev.DurationSec, ev.CreatedAt,
	)
	return err
}

// ListByAgent retourne les `limit` derniers événements dans l'ordre chronologique (du plus ancien au plus récent).
func (r *ConnEventRepo) ListByAgent(ctx context.Context, agentID string, limit int) ([]ConnectionEvent, error) {
	if limit <= 0 || limit > 1000 {
		limit = 300
	}
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT id, agent_id, event_type, level, reason_code, reason_text, raw_error, duration_sec, created_at
		FROM agent_connection_events
		WHERE agent_id = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?`, agentID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ConnectionEvent
	for rows.Next() {
		var ev ConnectionEvent
		if err := rows.Scan(&ev.ID, &ev.AgentID, &ev.EventType, &ev.Level, &ev.ReasonCode, &ev.ReasonText, &ev.RawError, &ev.DurationSec, &ev.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, ev)
	}
	// Inverser pour obtenir l'ordre chronologique ascendant (comme un journal classique)
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func (r *ConnEventRepo) PurgeBefore(ctx context.Context, cutoff int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM agent_connection_events WHERE created_at < ?`, cutoff)
	return err
}

type DowntimeInterval struct {
	Start int64
	End   int64
}

// ListDowntimesSince retourne les intervalles d'indisponibilité (start, end) par agent depuis cutoff.
func (r *ConnEventRepo) ListDowntimesSince(ctx context.Context, cutoff int64) (map[string][]DowntimeInterval, error) {
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT agent_id, duration_sec, created_at
		FROM agent_connection_events
		WHERE event_type = 'connected' AND duration_sec > 0 AND created_at >= ?`, cutoff)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string][]DowntimeInterval)
	for rows.Next() {
		var agentID string
		var dur, endTS int64
		if err := rows.Scan(&agentID, &dur, &endTS); err != nil {
			return nil, err
		}
		startTS := endTS - dur
		if startTS < 0 {
			startTS = 0
		}
		out[agentID] = append(out[agentID], DowntimeInterval{Start: startTS, End: endTS})
	}
	return out, rows.Err()
}
