package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"moenito/hub/internal/domain"
)

type ProbeRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewProbeRepo(db *sql.DB) *ProbeRepo { return &ProbeRepo{db: db, readDB: db} }

func (r *ProbeRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

const probeCols = `id, name, kind, url, keyword, dns_record_type, headers_enc, headers_keys, interval_sec, timeout_sec, expected_status, tls_warn_days, enabled, last_status, last_code, last_latency_ms, last_error, tls_expiry_at, last_checked_at, created_at, updated_at`

func scanProbe(row interface{ Scan(dest ...any) error }) (*domain.HTTPProbe, error) {
	var p domain.HTTPProbe
	var en int
	var keysJSON string
	err := row.Scan(
		&p.ID, &p.Name, &p.Kind, &p.URL, &p.Keyword, &p.DNSRecordType, &p.HeadersEnc, &keysJSON,
		&p.IntervalSec, &p.TimeoutSec, &p.ExpectedStatus, &p.TLSWarnDays, &en,
		&p.LastStatus, &p.LastCode, &p.LastLatencyMs, &p.LastError, &p.TLSExpiryAt, &p.LastCheckedAt,
		&p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	if p.Kind == "" {
		p.Kind = "http"
	}
	if p.DNSRecordType == "" {
		p.DNSRecordType = "A"
	}
	_ = json.Unmarshal([]byte(keysJSON), &p.HeaderKeys)
	p.HasHeaders = p.HeadersEnc != "" && len(p.HeaderKeys) > 0
	p.Enabled = en == 1
	return &p, nil
}

func (r *ProbeRepo) List(ctx context.Context) ([]domain.HTTPProbe, error) {
	rows, err := r.readDB.QueryContext(ctx, `SELECT `+probeCols+` FROM http_probes ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.HTTPProbe{}
	for rows.Next() {
		p, err := scanProbe(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *p)
	}
	return out, rows.Err()
}

func (r *ProbeRepo) GetByID(ctx context.Context, id string) (*domain.HTTPProbe, error) {
	p, err := scanProbe(r.readDB.QueryRowContext(ctx, `SELECT `+probeCols+` FROM http_probes WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return p, err
}

func (r *ProbeRepo) Create(ctx context.Context, p domain.HTTPProbe) error {
	en := 0
	if p.Enabled {
		en = 1
	}
	if p.Kind == "" {
		p.Kind = "http"
	}
	if p.DNSRecordType == "" {
		p.DNSRecordType = "A"
	}
	keysJSON, _ := json.Marshal(p.HeaderKeys)
	if len(p.HeaderKeys) == 0 {
		keysJSON = []byte("[]")
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO http_probes (`+probeCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.ID, p.Name, p.Kind, p.URL, p.Keyword, p.DNSRecordType, p.HeadersEnc, string(keysJSON),
		p.IntervalSec, p.TimeoutSec, p.ExpectedStatus, p.TLSWarnDays, en,
		p.LastStatus, p.LastCode, p.LastLatencyMs, p.LastError, p.TLSExpiryAt, p.LastCheckedAt,
		p.CreatedAt, p.UpdatedAt)
	return err
}

func (r *ProbeRepo) Update(ctx context.Context, p domain.HTTPProbe) (bool, error) {
	en := 0
	if p.Enabled {
		en = 1
	}
	if p.Kind == "" {
		p.Kind = "http"
	}
	if p.DNSRecordType == "" {
		p.DNSRecordType = "A"
	}
	keysJSON, _ := json.Marshal(p.HeaderKeys)
	if len(p.HeaderKeys) == 0 {
		keysJSON = []byte("[]")
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE http_probes SET name=?, kind=?, url=?, keyword=?, dns_record_type=?, headers_enc=?, headers_keys=?, interval_sec=?, timeout_sec=?, expected_status=?, tls_warn_days=?, enabled=?, updated_at=? WHERE id=?`,
		p.Name, p.Kind, p.URL, p.Keyword, p.DNSRecordType, p.HeadersEnc, string(keysJSON),
		p.IntervalSec, p.TimeoutSec, p.ExpectedStatus, p.TLSWarnDays, en, p.UpdatedAt, p.ID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *ProbeRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM http_probes WHERE id=?`, id)
	return err
}

func (r *ProbeRepo) RecordCheck(ctx context.Context, id string, up bool, code int, latencyMs int64, errMsg string, tlsExpiryAt int64, checkedAt int64) error {
	status := "down"
	upInt := 0
	if up {
		status = "up"
		upInt = 1
	}
	if _, err := r.db.ExecContext(ctx,
		`UPDATE http_probes SET last_status=?, last_code=?, last_latency_ms=?, last_error=?, tls_expiry_at=?, last_checked_at=?, updated_at=? WHERE id=?`,
		status, code, latencyMs, errMsg, tlsExpiryAt, checkedAt, checkedAt, id); err != nil {
		return err
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO http_probe_checks (probe_id, up, status_code, latency_ms, error, checked_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, upInt, code, latencyMs, errMsg, checkedAt)
	return err
}

func (r *ProbeRepo) ListRecentChecks(ctx context.Context, probeID string, limit int) ([]domain.HTTPProbeCheck, error) {
	if limit <= 0 || limit > 200 {
		limit = 30
	}
	rows, err := r.readDB.QueryContext(ctx,
		`SELECT id, probe_id, up, status_code, latency_ms, error, checked_at FROM http_probe_checks WHERE probe_id=? ORDER BY checked_at DESC, id DESC LIMIT ?`,
		probeID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.HTTPProbeCheck{}
	for rows.Next() {
		var c domain.HTTPProbeCheck
		var upInt int
		if err := rows.Scan(&c.ID, &c.ProbeID, &upInt, &c.StatusCode, &c.LatencyMs, &c.Error, &c.CheckedAt); err != nil {
			return nil, err
		}
		c.Up = upInt == 1
		out = append(out, c)
	}
	// Ordre chronologique ascendant pour affichage sparkbar gauche -> droite
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out, rows.Err()
}

func (r *ProbeRepo) UptimeSinceBatch(ctx context.Context, since int64) (map[string]float64, error) {
	rows, err := r.readDB.QueryContext(ctx,
		`SELECT probe_id, COUNT(*), COALESCE(SUM(up), 0) FROM http_probe_checks WHERE checked_at >= ? GROUP BY probe_id`,
		since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]float64)
	for rows.Next() {
		var id string
		var total, upCount int64
		if err := rows.Scan(&id, &total, &upCount); err != nil {
			return nil, err
		}
		if total > 0 {
			pct := float64(upCount) * 100.0 / float64(total)
			out[id] = float64(int64(pct*10+0.5)) / 10.0
		}
	}
	return out, rows.Err()
}

func (r *ProbeRepo) PurgeOldChecks(ctx context.Context, cutoff int64) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM http_probe_checks WHERE checked_at < ?`, cutoff)
	return err
}
