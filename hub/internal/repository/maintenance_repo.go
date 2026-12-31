package repository

import (
	"context"
	"database/sql"
	"errors"

	"moenito/hub/internal/domain"
)

type MaintenanceRepo struct {
	db     *sql.DB
	readDB *sql.DB
}

func NewMaintenanceRepo(db *sql.DB) *MaintenanceRepo {
	return &MaintenanceRepo{db: db, readDB: db}
}

func (r *MaintenanceRepo) SetReadDB(rd *sql.DB) {
	if rd != nil {
		r.readDB = rd
	}
}

const maintCols = `id, name, agent_id, target_tag, days_of_week, start_time, end_time, timezone, enabled, created_at, updated_at`

func scanMaint(row interface{ Scan(dest ...any) error }) (*domain.MaintenanceWindow, error) {
	var m domain.MaintenanceWindow
	var agID sql.NullString
	var en int
	if err := row.Scan(&m.ID, &m.Name, &agID, &m.TargetTag, &m.DaysOfWeek, &m.StartTime, &m.EndTime, &m.Timezone, &en, &m.CreatedAt, &m.UpdatedAt); err != nil {
		return nil, err
	}
	if agID.Valid {
		s := agID.String
		m.AgentID = &s
	}
	m.Enabled = en == 1
	return &m, nil
}

func (r *MaintenanceRepo) List(ctx context.Context) ([]domain.MaintenanceWindow, error) {
	rows, err := r.readDB.QueryContext(ctx, `SELECT `+maintCols+` FROM maintenance_windows ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MaintenanceWindow{}
	for rows.Next() {
		m, err := scanMaint(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

func (r *MaintenanceRepo) GetByID(ctx context.Context, id string) (*domain.MaintenanceWindow, error) {
	m, err := scanMaint(r.readDB.QueryRowContext(ctx, `SELECT `+maintCols+` FROM maintenance_windows WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return m, err
}

func (r *MaintenanceRepo) Create(ctx context.Context, m domain.MaintenanceWindow) error {
	en := 0
	if m.Enabled {
		en = 1
	}
	_, err := r.db.ExecContext(ctx,
		`INSERT INTO maintenance_windows (`+maintCols+`) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		m.ID, m.Name, m.AgentID, m.TargetTag, m.DaysOfWeek, m.StartTime, m.EndTime, m.Timezone, en, m.CreatedAt, m.UpdatedAt)
	return err
}

func (r *MaintenanceRepo) Update(ctx context.Context, m domain.MaintenanceWindow) (bool, error) {
	en := 0
	if m.Enabled {
		en = 1
	}
	res, err := r.db.ExecContext(ctx,
		`UPDATE maintenance_windows SET name=?, agent_id=?, target_tag=?, days_of_week=?, start_time=?, end_time=?, timezone=?, enabled=?, updated_at=? WHERE id=?`,
		m.Name, m.AgentID, m.TargetTag, m.DaysOfWeek, m.StartTime, m.EndTime, m.Timezone, en, m.UpdatedAt, m.ID)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

func (r *MaintenanceRepo) Delete(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM maintenance_windows WHERE id=?`, id)
	return err
}
