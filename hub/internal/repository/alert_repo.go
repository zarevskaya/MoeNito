package repository

import (
	"context"
	"database/sql"

	"moenito/hub/internal/domain"
)

type AlertRepo struct{ db *sql.DB }

func NewAlertRepo(db *sql.DB) *AlertRepo { return &AlertRepo{db: db} }

func (r *AlertRepo) ListRules(ctx context.Context) ([]domain.AlertRule, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id, agent_id, metric, operator, threshold, for_seconds, enabled, created_at, updated_at FROM alert_rules ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AlertRule{}
	for rows.Next() {
		var ru domain.AlertRule
		var agentID sql.NullString
		var en int
		if err := rows.Scan(&ru.ID, &agentID, &ru.Metric, &ru.Operator, &ru.Threshold, &ru.ForSeconds, &en, &ru.CreatedAt, &ru.UpdatedAt); err != nil {
			return nil, err
		}
		if agentID.Valid {
			v := agentID.String
			ru.AgentID = &v
		}
		ru.Enabled = en == 1
		out = append(out, ru)
	}
	return out, rows.Err()
}

func (r *AlertRepo) CreateRule(ctx context.Context, ru domain.AlertRule) error {
	en := 0
	if ru.Enabled {
		en = 1
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO alert_rules (id, agent_id, metric, operator, threshold, for_seconds, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ru.ID, ru.AgentID, ru.Metric, ru.Operator, ru.Threshold, ru.ForSeconds, en, ru.CreatedAt, ru.UpdatedAt)
	return err
}

func (r *AlertRepo) UpsertRule(ctx context.Context, ru domain.AlertRule) error {
	en := 0
	if ru.Enabled {
		en = 1
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO alert_rules (id, agent_id, metric, operator, threshold, for_seconds, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   agent_id=excluded.agent_id,
		   metric=excluded.metric,
		   operator=excluded.operator,
		   threshold=excluded.threshold,
		   for_seconds=excluded.for_seconds,
		   enabled=excluded.enabled,
		   updated_at=excluded.updated_at`,
		ru.ID, ru.AgentID, ru.Metric, ru.Operator, ru.Threshold, ru.ForSeconds, en, ru.CreatedAt, ru.UpdatedAt)
	return err
}

func (r *AlertRepo) ToggleRule(ctx context.Context, id string, enabled bool, now int64) error {
	en := 0
	if enabled {
		en = 1
	}
	_, err := r.db.ExecContext(ctx, `UPDATE alert_rules SET enabled=?, updated_at=? WHERE id=?`, en, now, id)
	return err
}

func (r *AlertRepo) DeleteRule(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM alert_rules WHERE id=?`, id)
	return err
}

func (r *AlertRepo) InsertEvent(ctx context.Context, ev domain.AlertEvent) (int64, error) {
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO alert_events (rule_id, agent_id, severity, state, metric, value, threshold, message, triggered_at, resolved_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.RuleID, ev.AgentID, ev.Severity, ev.State, ev.Metric, ev.Value, ev.Threshold, ev.Message, ev.TriggeredAt, ev.ResolvedAt)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (r *AlertRepo) ResolveOpenEvent(ctx context.Context, ruleID, agentID string, now int64) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE alert_events SET state='resolved', resolved_at=? WHERE rule_id=? AND agent_id=? AND state='firing'`,
		now, ruleID, agentID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *AlertRepo) HasOpenEvent(ctx context.Context, ruleID, agentID string) (bool, error) {
	var c int
	err := r.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM alert_events WHERE rule_id=? AND agent_id=? AND state='firing'`,
		ruleID, agentID).Scan(&c)
	return c > 0, err
}

func (r *AlertRepo) ListEvents(ctx context.Context, limit int) ([]domain.AlertEvent, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT e.id, e.rule_id, e.agent_id, COALESCE(a.name, e.agent_id), e.severity, e.state, e.metric, e.value, e.threshold, e.message, e.triggered_at, e.resolved_at
		FROM alert_events e
		LEFT JOIN agents a ON a.id = e.agent_id
		ORDER BY e.triggered_at DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AlertEvent{}
	for rows.Next() {
		var ev domain.AlertEvent
		var ruleID sql.NullString
		var resolved sql.NullInt64
		if err := rows.Scan(&ev.ID, &ruleID, &ev.AgentID, &ev.AgentName, &ev.Severity, &ev.State, &ev.Metric, &ev.Value, &ev.Threshold, &ev.Message, &ev.TriggeredAt, &resolved); err != nil {
			return nil, err
		}
		if ruleID.Valid {
			v := ruleID.String
			ev.RuleID = &v
		}
		if resolved.Valid {
			v := resolved.Int64
			ev.ResolvedAt = &v
		}
		out = append(out, ev)
	}
	return out, rows.Err()
}
