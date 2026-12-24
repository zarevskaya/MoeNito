package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"moenito/hub/internal/domain"
	"moenito/shared/model"
)

type MetricsRepo struct{ db *sql.DB }

func NewMetricsRepo(db *sql.DB) *MetricsRepo { return &MetricsRepo{db: db} }

func (r *MetricsRepo) InsertRaw(ctx context.Context, agentID string, ts int64, s model.SystemMetrics, extensions map[string]json.RawMessage) error {
	extra := map[string]any{"disks": s.Disks}
	if len(extensions) > 0 {
		extra["extensions"] = extensions
	}
	extraRaw, _ := json.Marshal(extra)
	_, err := r.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO metrics_raw
		 (agent_id, ts, cpu_pct, mem_used, mem_total, mem_pct, swap_used, swap_total, load_1, load_5, load_15, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps, disk_used_pct, uptime_sec, extra_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		agentID, ts, s.CPUPct, s.MemUsed, s.MemTotal, s.MemPct, s.SwapUsed, s.SwapTotal,
		s.Load1, s.Load5, s.Load15, s.NetRxBps, s.NetTxBps, s.DiskReadBps, s.DiskWriteBps, s.DiskUsedPct, s.UptimeSec, string(extraRaw))
	return err
}

func (r *MetricsRepo) ReplaceContainers(ctx context.Context, agentID string, list []model.ContainerStat, now int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM agent_containers WHERE agent_id = ?`, agentID); err != nil {
		return err
	}
	stmt, err := tx.PrepareContext(ctx,
		`INSERT INTO agent_containers (agent_id, container_id, name, image, state, status_text, health, cpu_pct, mem_used, mem_limit, net_rx_bps, net_tx_bps, started_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer stmt.Close()
	for _, c := range list {
		if _, err := stmt.ExecContext(ctx, agentID, c.ID, c.Name, c.Image, c.State, c.Status, c.Health, c.CPUPct, c.MemUsed, c.MemLimit, c.NetRxBps, c.NetTxBps, c.StartedAt, now); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *MetricsRepo) ListContainers(ctx context.Context, agentID string) ([]model.ContainerStat, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT container_id, name, image, state, status_text, health, cpu_pct, mem_used, mem_limit, net_rx_bps, net_tx_bps, started_at
		 FROM agent_containers WHERE agent_id = ? ORDER BY CASE WHEN state='running' THEN 0 ELSE 1 END, name ASC`, agentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []model.ContainerStat{}
	for rows.Next() {
		var c model.ContainerStat
		if err := rows.Scan(&c.ID, &c.Name, &c.Image, &c.State, &c.Status, &c.Health, &c.CPUPct, &c.MemUsed, &c.MemLimit, &c.NetRxBps, &c.NetTxBps, &c.StartedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *MetricsRepo) LatestSystem(ctx context.Context, agentID string) (*model.SystemMetrics, map[string]json.RawMessage, error) {
	var s model.SystemMetrics
	var extraRaw string
	err := r.db.QueryRowContext(ctx,
		`SELECT cpu_pct, mem_used, mem_total, mem_pct, swap_used, swap_total, load_1, load_5, load_15, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps, disk_used_pct, uptime_sec, extra_json
		 FROM metrics_raw WHERE agent_id = ? ORDER BY ts DESC LIMIT 1`, agentID).
		Scan(&s.CPUPct, &s.MemUsed, &s.MemTotal, &s.MemPct, &s.SwapUsed, &s.SwapTotal, &s.Load1, &s.Load5, &s.Load15, &s.NetRxBps, &s.NetTxBps, &s.DiskReadBps, &s.DiskWriteBps, &s.DiskUsedPct, &s.UptimeSec, &extraRaw)
	if err == sql.ErrNoRows {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var extra struct {
		Disks      []model.DiskStat           `json:"disks"`
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	_ = json.Unmarshal([]byte(extraRaw), &extra)
	s.Disks = extra.Disks
	return &s, extra.Extensions, nil
}

type LatestAgentSnapshot struct {
	Metrics    *model.SystemMetrics
	Extensions map[string]json.RawMessage
}

// LatestSystemBatch récupère les dernières métriques de plusieurs agents en une seule requête SQL.
func (r *MetricsRepo) LatestSystemBatch(ctx context.Context, agentIDs []string) (map[string]LatestAgentSnapshot, error) {
	out := make(map[string]LatestAgentSnapshot, len(agentIDs))
	if len(agentIDs) == 0 {
		return out, nil
	}
	placeholders := strings.Repeat("?,", len(agentIDs))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(agentIDs))
	for i, id := range agentIDs {
		args[i] = id
	}
	query := `
		SELECT agent_id, cpu_pct, mem_used, mem_total, mem_pct, swap_used, swap_total,
		       load_1, load_5, load_15, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps,
		       disk_used_pct, uptime_sec, extra_json
		FROM (
			SELECT agent_id, cpu_pct, mem_used, mem_total, mem_pct, swap_used, swap_total,
			       load_1, load_5, load_15, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps,
			       disk_used_pct, uptime_sec, extra_json,
			       ROW_NUMBER() OVER (PARTITION BY agent_id ORDER BY ts DESC) AS rn
			FROM metrics_raw
			WHERE agent_id IN (` + placeholders + `)
		)
		WHERE rn = 1`
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var agentID string
		var s model.SystemMetrics
		var extraRaw string
		if err := rows.Scan(&agentID, &s.CPUPct, &s.MemUsed, &s.MemTotal, &s.MemPct, &s.SwapUsed, &s.SwapTotal, &s.Load1, &s.Load5, &s.Load15, &s.NetRxBps, &s.NetTxBps, &s.DiskReadBps, &s.DiskWriteBps, &s.DiskUsedPct, &s.UptimeSec, &extraRaw); err != nil {
			return nil, err
		}
		var extra struct {
			Disks      []model.DiskStat           `json:"disks"`
			Extensions map[string]json.RawMessage `json:"extensions"`
		}
		_ = json.Unmarshal([]byte(extraRaw), &extra)
		s.Disks = extra.Disks
		out[agentID] = LatestAgentSnapshot{Metrics: &s, Extensions: extra.Extensions}
	}
	return out, rows.Err()
}

// QuerySeries lit automatiquement depuis metrics_raw (1h/24h), metrics_5m (7d) ou metrics_1h (30d).
func (r *MetricsRepo) QuerySeries(ctx context.Context, agentID, rangeKey string, now int64) ([]domain.MetricPoint, error) {
	switch rangeKey {
	case "7d":
		since := now - 7*86400
		pts, err := r.queryAgg(ctx, "metrics_5m", agentID, since)
		if err != nil || len(pts) > 0 {
			return pts, err
		}
		return r.queryRaw(ctx, agentID, since)
	case "30d":
		since := now - 30*86400
		pts, err := r.queryAgg(ctx, "metrics_1h", agentID, since)
		if err != nil || len(pts) > 0 {
			return pts, err
		}
		return r.queryRaw(ctx, agentID, since)
	case "24h":
		return r.queryRaw(ctx, agentID, now-86400)
	default: // "1h"
		return r.queryRaw(ctx, agentID, now-3600)
	}
}

func (r *MetricsRepo) queryRaw(ctx context.Context, agentID string, since int64) ([]domain.MetricPoint, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT ts, cpu_pct, mem_pct, mem_used, load_1, net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps, disk_used_pct
		 FROM metrics_raw WHERE agent_id = ? AND ts >= ? ORDER BY ts ASC`, agentID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MetricPoint{}
	for rows.Next() {
		var p domain.MetricPoint
		if err := rows.Scan(&p.TS, &p.CPUPct, &p.MemPct, &p.MemUsed, &p.Load1, &p.NetRxBps, &p.NetTxBps, &p.DiskReadBps, &p.DiskWriteBps, &p.DiskUsedPct); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (r *MetricsRepo) queryAgg(ctx context.Context, table, agentID string, since int64) ([]domain.MetricPoint, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT bucket_ts, cpu_pct_avg, cpu_pct_max, mem_pct_avg, mem_pct_max, mem_used_avg, load_1_avg, net_rx_bps_avg, net_tx_bps_avg, disk_read_avg, disk_write_avg, disk_used_max
		 FROM `+table+` WHERE agent_id = ? AND bucket_ts >= ? ORDER BY bucket_ts ASC`, agentID, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MetricPoint{}
	for rows.Next() {
		var p domain.MetricPoint
		if err := rows.Scan(&p.TS, &p.CPUPct, &p.CPUMax, &p.MemPct, &p.MemMax, &p.MemUsed, &p.Load1, &p.NetRxBps, &p.NetTxBps, &p.DiskReadBps, &p.DiskWriteBps, &p.DiskUsedPct); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// DownsampleAndPurge agrège metrics_raw -> metrics_5m -> metrics_1h puis purge selon la politique de rétention.
func (r *MetricsRepo) DownsampleAndPurge(ctx context.Context, now, rawCutoff, fiveMinCutoff, oneHourCutoff int64) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// 1) Agrégation 5m depuis raw (fenêtre incrémentale des 2 dernières heures)
	fiveEnd := (now / 300) * 300
	fiveStart := fiveEnd - 7200
	if _, err := tx.ExecContext(ctx, `
		INSERT OR REPLACE INTO metrics_5m
		  (agent_id, bucket_ts, samples, cpu_pct_avg, cpu_pct_max, mem_pct_avg, mem_pct_max, mem_used_avg, load_1_avg, net_rx_bps_avg, net_tx_bps_avg, disk_read_avg, disk_write_avg, disk_used_max)
		SELECT
		  agent_id, (ts / 300) * 300 AS b, COUNT(*),
		  AVG(cpu_pct), MAX(cpu_pct), AVG(mem_pct), MAX(mem_pct), CAST(AVG(mem_used) AS INTEGER),
		  AVG(load_1), AVG(net_rx_bps), AVG(net_tx_bps), AVG(disk_read_bps), AVG(disk_write_bps), MAX(disk_used_pct)
		FROM metrics_raw
		WHERE ts >= ? AND ts < ?
		GROUP BY agent_id, b`, fiveStart, fiveEnd); err != nil {
		return err
	}
	// 2) Agrégation 1h depuis 5m (moyennes pondérées par samples)
	hourEnd := (now / 3600) * 3600
	hourStart := hourEnd - 6*3600
	if _, err := tx.ExecContext(ctx, `
		INSERT OR REPLACE INTO metrics_1h
		  (agent_id, bucket_ts, samples, cpu_pct_avg, cpu_pct_max, mem_pct_avg, mem_pct_max, mem_used_avg, load_1_avg, net_rx_bps_avg, net_tx_bps_avg, disk_read_avg, disk_write_avg, disk_used_max)
		SELECT
		  agent_id, (bucket_ts / 3600) * 3600 AS b, SUM(samples),
		  SUM(cpu_pct_avg * samples) / NULLIF(SUM(samples), 0),
		  MAX(cpu_pct_max),
		  SUM(mem_pct_avg * samples) / NULLIF(SUM(samples), 0),
		  MAX(mem_pct_max),
		  CAST(SUM(mem_used_avg * samples) / NULLIF(SUM(samples), 0) AS INTEGER),
		  SUM(load_1_avg * samples) / NULLIF(SUM(samples), 0),
		  SUM(net_rx_bps_avg * samples) / NULLIF(SUM(samples), 0),
		  SUM(net_tx_bps_avg * samples) / NULLIF(SUM(samples), 0),
		  SUM(disk_read_avg * samples) / NULLIF(SUM(samples), 0),
		  SUM(disk_write_avg * samples) / NULLIF(SUM(samples), 0),
		  MAX(disk_used_max)
		FROM metrics_5m
		WHERE bucket_ts >= ? AND bucket_ts < ?
		GROUP BY agent_id, b`, hourStart, hourEnd); err != nil {
		return err
	}
	// 3) Purge des fenêtres expirées
	if _, err := tx.ExecContext(ctx, `DELETE FROM metrics_raw WHERE ts < ?`, rawCutoff); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM metrics_5m WHERE bucket_ts < ?`, fiveMinCutoff); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM metrics_1h WHERE bucket_ts < ?`, oneHourCutoff); err != nil {
		return err
	}
	return tx.Commit()
}
