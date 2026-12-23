package repository

import (
	"context"
	"database/sql"
	"encoding/json"

	"moenito/hub/internal/domain"
)

type SettingsRepo struct{ db *sql.DB }

func NewSettingsRepo(db *sql.DB) *SettingsRepo { return &SettingsRepo{db: db} }

func (r *SettingsRepo) GetAll(ctx context.Context) (map[string]json.RawMessage, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT key, value_json FROM settings`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]json.RawMessage)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = json.RawMessage(v)
	}
	return out, rows.Err()
}

func (r *SettingsRepo) Set(ctx context.Context, key string, val any, now int64) error {
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO settings (key, value_json, updated_at) VALUES (?, ?, ?)`,
		key, string(raw), now)
	return err
}

func (r *SettingsRepo) ListChannels(ctx context.Context) ([]domain.NotificationChannel, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, kind, name, enabled, config_json, secret_enc, events_json, created_at, updated_at FROM notification_channels ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.NotificationChannel{}
	for rows.Next() {
		var c domain.NotificationChannel
		var en int
		var sec, evRaw string
		if err := rows.Scan(&c.ID, &c.Kind, &c.Name, &en, &c.Config, &sec, &evRaw, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Enabled = en == 1
		c.HasSecret = sec != ""
		_ = json.Unmarshal([]byte(evRaw), &c.Events)
		if c.Events == nil {
			c.Events = []string{}
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type ChannelWithSecret struct {
	Channel   domain.NotificationChannel
	SecretEnc string
}

func (r *SettingsRepo) ListChannelsWithSecrets(ctx context.Context) ([]ChannelWithSecret, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, kind, name, enabled, config_json, secret_enc, events_json, created_at, updated_at FROM notification_channels ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChannelWithSecret{}
	for rows.Next() {
		var c domain.NotificationChannel
		var en int
		var sec, evRaw string
		if err := rows.Scan(&c.ID, &c.Kind, &c.Name, &en, &c.Config, &sec, &evRaw, &c.CreatedAt, &c.UpdatedAt); err != nil {
			return nil, err
		}
		c.Enabled = en == 1
		c.HasSecret = sec != ""
		_ = json.Unmarshal([]byte(evRaw), &c.Events)
		if c.Events == nil {
			c.Events = []string{}
		}
		out = append(out, ChannelWithSecret{Channel: c, SecretEnc: sec})
	}
	return out, rows.Err()
}

func (r *SettingsRepo) GetChannelWithSecret(ctx context.Context, id string) (*ChannelWithSecret, error) {
	row := r.db.QueryRowContext(ctx,
		`SELECT id, kind, name, enabled, config_json, secret_enc, events_json, created_at, updated_at FROM notification_channels WHERE id=?`, id)
	var c domain.NotificationChannel
	var en int
	var sec, evRaw string
	if err := row.Scan(&c.ID, &c.Kind, &c.Name, &en, &c.Config, &sec, &evRaw, &c.CreatedAt, &c.UpdatedAt); err != nil {
		return nil, err
	}
	c.Enabled = en == 1
	c.HasSecret = sec != ""
	_ = json.Unmarshal([]byte(evRaw), &c.Events)
	if c.Events == nil {
		c.Events = []string{}
	}
	return &ChannelWithSecret{Channel: c, SecretEnc: sec}, nil
}

func (r *SettingsRepo) SaveChannel(ctx context.Context, c domain.NotificationChannel, secretEnc string) error {
	en := 0
	if c.Enabled {
		en = 1
	}
	evRaw, _ := json.Marshal(c.Events)
	_, err := r.db.ExecContext(ctx,
		`INSERT OR REPLACE INTO notification_channels (id, kind, name, enabled, config_json, secret_enc, events_json, created_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Kind, c.Name, en, c.Config, secretEnc, string(evRaw), c.CreatedAt, c.UpdatedAt)
	return err
}

func (r *SettingsRepo) DeleteChannel(ctx context.Context, id string) error {
	_, err := r.db.ExecContext(ctx, `DELETE FROM notification_channels WHERE id=?`, id)
	return err
}
