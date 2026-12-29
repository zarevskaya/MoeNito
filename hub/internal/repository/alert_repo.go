package repository

import (
	"context"
	"database/sql"
	"strings"

	"moenito/hub/internal/domain"
)

type AlertEventFilter struct {
	State   string
	AgentID string
	Metric  string
	Query   string
	Limit   int
	Offset  int
}

type AlertEventCounts struct {
	Total    int `json:"total"`
	Firing   int `json:"firing"`
	Resolved int `json:"resolved"`
}

type AlertRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewAlertRepo(db *sql.DB) *AlertRepo { return &AlertRepo{db: db, readDB: db} }

func (r *AlertRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

func (r *AlertRepo) ListRules(ctx context.Context) ([]domain.AlertRule, error) {
	rows, err := r.readDB.QueryContext(ctx, `SELECT id, agent_id, probe_id, target_tag, metric, operator, threshold, for_seconds, severity, enabled, created_at, updated_at FROM alert_rules ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.AlertRule{}
	for rows.Next() {
		var ru domain.AlertRule
		var agentID, probeID sql.NullString
		var en int
		if err := rows.Scan(&ru.ID, &agentID, &probeID, &ru.TargetTag, &ru.Metric, &ru.Operator, &ru.Threshold, &ru.ForSeconds, &ru.Severity, &en, &ru.CreatedAt, &ru.UpdatedAt); err != nil {
			return nil, err
		}
		if agentID.Valid {
			v := agentID.String
			ru.AgentID = &v
		}
		if probeID.Valid {
			v := probeID.String
			ru.ProbeID = &v
		}
		if ru.Severity == "" {
			ru.Severity = "auto"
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
	if ru.Severity == "" {
		ru.Severity = "auto"
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO alert_rules (id, agent_id, probe_id, target_tag, metric, operator, threshold, for_seconds, severity, enabled, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ru.ID, ru.AgentID, ru.ProbeID, ru.TargetTag, ru.Metric, ru.Operator, ru.Threshold, ru.ForSeconds, ru.Severity, en, ru.CreatedAt, ru.UpdatedAt)
	return err
}

func (r *AlertRepo) UpsertRule(ctx context.Context, ru domain.AlertRule) error {
	en := 0
	if ru.Enabled {
		en = 1
	}
	if ru.Severity == "" {
		ru.Severity = "auto"
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO alert_rules (id, agent_id, probe_id, target_tag, metric, operator, threshold, for_seconds, severity, enabled, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   agent_id=excluded.agent_id,
		   probe_id=excluded.probe_id,
		   target_tag=excluded.target_tag,
		   metric=excluded.metric,
		   operator=excluded.operator,
		   threshold=excluded.threshold,
		   for_seconds=excluded.for_seconds,
		   severity=excluded.severity,
		   enabled=excluded.enabled,
		   updated_at=excluded.updated_at`,
		ru.ID, ru.AgentID, ru.ProbeID, ru.TargetTag, ru.Metric, ru.Operator, ru.Threshold, ru.ForSeconds, ru.Severity, en, ru.CreatedAt, ru.UpdatedAt)
	return err
}

func (r *AlertRepo) GetRuleByID(ctx context.Context, id string) (*domain.AlertRule, error) {
	var ru domain.AlertRule
	var agentID, probeID sql.NullString
	var en int
	err := r.readDB.QueryRowContext(ctx,
		`SELECT id, agent_id, probe_id, target_tag, metric, operator, threshold, for_seconds, severity, enabled, created_at, updated_at FROM alert_rules WHERE id=?`,
		id).Scan(&ru.ID, &agentID, &probeID, &ru.TargetTag, &ru.Metric, &ru.Operator, &ru.Threshold, &ru.ForSeconds, &ru.Severity, &en, &ru.CreatedAt, &ru.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if agentID.Valid {
		v := agentID.String
		ru.AgentID = &v
	}
	if probeID.Valid {
		v := probeID.String
		ru.ProbeID = &v
	}
	if ru.Severity == "" {
		ru.Severity = "auto"
	}
	ru.Enabled = en == 1
	return &ru, nil
}

func (r *AlertRepo) UpdateRule(ctx context.Context, ru domain.AlertRule) (bool, error) {
	en := 0
	if ru.Enabled {
		en = 1
	}
	if ru.Severity == "" {
		ru.Severity = "auto"
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE alert_rules SET agent_id=?, probe_id=?, target_tag=?, metric=?, operator=?, threshold=?, for_seconds=?, severity=?, enabled=?, updated_at=? WHERE id=?`,
		ru.AgentID, ru.ProbeID, ru.TargetTag, ru.Metric, ru.Operator, ru.Threshold, ru.ForSeconds, ru.Severity, en, ru.UpdatedAt, ru.ID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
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
	var agentID any
	if ev.AgentID != "" {
		agentID = ev.AgentID
	}
	res, err := r.db.ExecContext(ctx,
		`INSERT INTO alert_events (rule_id, agent_id, probe_id, severity, state, metric, value, threshold, message, triggered_at, resolved_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ev.RuleID, agentID, ev.ProbeID, ev.Severity, ev.State, ev.Metric, ev.Value, ev.Threshold, ev.Message, ev.TriggeredAt, ev.ResolvedAt)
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
	err := r.readDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM alert_events WHERE rule_id=? AND agent_id=? AND state='firing'`,
		ruleID, agentID).Scan(&c)
	return c > 0, err
}

func (r *AlertRepo) ResolveOpenProbeEvent(ctx context.Context, ruleID, probeID string, now int64) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE alert_events SET state='resolved', resolved_at=? WHERE rule_id=? AND probe_id=? AND state='firing'`,
		now, ruleID, probeID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *AlertRepo) HasOpenProbeEvent(ctx context.Context, ruleID, probeID string) (bool, error) {
	var c int
	err := r.readDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM alert_events WHERE rule_id=? AND probe_id=? AND state='firing'`,
		ruleID, probeID).Scan(&c)
	return c > 0, err
}

func (r *AlertRepo) ResolveEventByID(ctx context.Context, id int64, now int64) (bool, error) {
	res, err := r.db.ExecContext(ctx,
		`UPDATE alert_events SET state='resolved', resolved_at=? WHERE id=? AND state='firing'`,
		now, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *AlertRepo) DeleteEvent(ctx context.Context, id int64) (bool, error) {
	res, err := r.db.ExecContext(ctx, `DELETE FROM alert_events WHERE id=?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *AlertRepo) PurgeEvents(ctx context.Context, onlyResolved bool) (int64, error) {
	q := `DELETE FROM alert_events`
	if onlyResolved {
		q += ` WHERE state='resolved'`
	}
	res, err := r.db.ExecContext(ctx, q)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

func (r *AlertRepo) PurgeResolvedBefore(ctx context.Context, cutoff int64) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM alert_events WHERE state='resolved' AND COALESCE(resolved_at, triggered_at) < ?`,
		cutoff)
	return err
}

func (r *AlertRepo) ListEvents(ctx context.Context, limit int) ([]domain.AlertEvent, error) {
	events, _, _, err := r.ListEventsFiltered(ctx, AlertEventFilter{Limit: limit})
	return events, err
}

func (r *AlertRepo) ListEventsFiltered(ctx context.Context, f AlertEventFilter) ([]domain.AlertEvent, int, AlertEventCounts, error) {
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	offset := f.Offset
	if offset < 0 {
		offset = 0
	}

	var counts AlertEventCounts
	_ = r.readDB.QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN state='firing' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN state='resolved' THEN 1 ELSE 0 END), 0)
		FROM alert_events`).Scan(&counts.Total, &counts.Firing, &counts.Resolved)

	var conds []string
	var args []any
	if f.State == "firing" || f.State == "resolved" {
		conds = append(conds, "e.state = ?")
		args = append(args, f.State)
	}
	if s := strings.TrimSpace(f.AgentID); s != "" {
		conds = append(conds, "e.agent_id = ?")
		args = append(args, s)
	}
	if s := strings.TrimSpace(f.Metric); s != "" {
		conds = append(conds, "e.metric = ?")
		args = append(args, s)
	}
	if s := strings.TrimSpace(f.Query); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		conds = append(conds, "(LOWER(e.message) LIKE ? OR LOWER(COALESCE(a.name, p.name, e.agent_id, e.probe_id, '')) LIKE ?)")
		args = append(args, like, like)
	}

	where := ""
	if len(conds) > 0 {
		where = " WHERE " + strings.Join(conds, " AND ")
	}

	var filteredTotal int
	if err := r.readDB.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM alert_events e LEFT JOIN agents a ON a.id = e.agent_id LEFT JOIN http_probes p ON p.id = e.probe_id`+where,
		args...).Scan(&filteredTotal); err != nil {
		return nil, 0, counts, err
	}

	queryArgs := append(append([]any(nil), args...), limit, offset)
	rows, err := r.readDB.QueryContext(ctx, `
		SELECT e.id, e.rule_id, COALESCE(e.agent_id, ''), e.probe_id, COALESCE(a.name, p.name, e.agent_id, e.probe_id, ''), e.severity, e.state, e.metric, e.value, e.threshold, e.message, e.triggered_at, e.resolved_at
		FROM alert_events e
		LEFT JOIN agents a ON a.id = e.agent_id
		LEFT JOIN http_probes p ON p.id = e.probe_id`+where+`
		ORDER BY e.triggered_at DESC, e.id DESC
		LIMIT ? OFFSET ?`, queryArgs...)
	if err != nil {
		return nil, 0, counts, err
	}
	defer rows.Close()
	out := []domain.AlertEvent{}
	for rows.Next() {
		var ev domain.AlertEvent
		var ruleID, probeID sql.NullString
		var resolved sql.NullInt64
		if err := rows.Scan(&ev.ID, &ruleID, &ev.AgentID, &probeID, &ev.AgentName, &ev.Severity, &ev.State, &ev.Metric, &ev.Value, &ev.Threshold, &ev.Message, &ev.TriggeredAt, &resolved); err != nil {
			return nil, 0, counts, err
		}
		if ruleID.Valid {
			v := ruleID.String
			ev.RuleID = &v
		}
		if probeID.Valid {
			v := probeID.String
			ev.ProbeID = &v
		}
		if resolved.Valid {
			v := resolved.Int64
			ev.ResolvedAt = &v
		}
		out = append(out, ev)
	}
	return out, filteredTotal, counts, rows.Err()
}
