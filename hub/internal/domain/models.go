package domain

import (
	"encoding/json"

	"moenito/shared/model"
)

type User struct {
	ID           int64  `json:"id"`
	Username     string `json:"username"`
	PasswordHash string `json:"-"`
	CreatedAt    int64  `json:"created_at"`
	UpdatedAt    int64  `json:"updated_at"`
}

type Session struct {
	TokenHash  string
	UserID     int64
	IP         string
	UserAgent  string
	ExpiresAt  int64
	LastSeenAt int64
	CreatedAt  int64
}

type Agent struct {
	ID               string                     `json:"id"`
	Name             string                     `json:"name"`
	TokenHash        string                     `json:"-"`
	TokenPrefix      string                     `json:"token_prefix"`
	Hostname         string                     `json:"hostname"`
	OS               string                     `json:"os"`
	Arch             string                     `json:"arch"`
	Kernel           string                     `json:"kernel"`
	CPUCores         int                        `json:"cpu_cores"`
	MemTotal         uint64                     `json:"mem_total"`
	AgentVersion     string                     `json:"agent_version"`
	Capabilities     []string                   `json:"capabilities"`
	Status           string                     `json:"status"` // pending | online | offline
	LastSeenAt       int64                      `json:"last_seen_at"`
	MaintenanceUntil int64                      `json:"maintenance_until"`
	Notes            string                     `json:"notes"`
	Tags             []string                   `json:"tags"`
	Uptime7d         *float64                   `json:"uptime_7d,omitempty"`
	Uptime30d        *float64                   `json:"uptime_30d,omitempty"`
	CreatedAt        int64                      `json:"created_at"`
	UpdatedAt        int64                      `json:"updated_at"`
	Latest           *model.SystemMetrics       `json:"latest,omitempty"`
	Extensions       map[string]json.RawMessage `json:"extensions,omitempty"`
}

type MetricPoint struct {
	TS           int64   `json:"ts"`
	CPUPct       float64 `json:"cpu_pct"`
	CPUMax       float64 `json:"cpu_max,omitempty"`
	MemPct       float64 `json:"mem_pct"`
	MemMax       float64 `json:"mem_max,omitempty"`
	MemUsed      uint64  `json:"mem_used"`
	Load1        float64 `json:"load_1"`
	NetRxBps     float64 `json:"net_rx_bps"`
	NetTxBps     float64 `json:"net_tx_bps"`
	DiskReadBps  float64 `json:"disk_read_bps"`
	DiskWriteBps float64 `json:"disk_write_bps"`
	DiskUsedPct  float64 `json:"disk_used_pct"`
}

type AlertRule struct {
	ID         string  `json:"id"`
	AgentID    *string `json:"agent_id"` // nil = règle globale
	Metric     string  `json:"metric"`   // cpu_pct | mem_pct | disk_used_pct | load_1 | offline
	Operator   string  `json:"operator"` // gt | gte | lt | lte
	Threshold  float64 `json:"threshold"`
	ForSeconds int     `json:"for_seconds"`
	Enabled    bool    `json:"enabled"`
	CreatedAt  int64   `json:"created_at"`
	UpdatedAt  int64   `json:"updated_at"`
}

type AlertEvent struct {
	ID          int64   `json:"id"`
	RuleID      *string `json:"rule_id,omitempty"`
	AgentID     string  `json:"agent_id"`
	AgentName   string  `json:"agent_name,omitempty"`
	Severity    string  `json:"severity"` // info | warning | critical
	State       string  `json:"state"`    // firing | resolved
	Metric      string  `json:"metric"`
	Value       float64 `json:"value"`
	Threshold   float64 `json:"threshold"`
	Message     string  `json:"message"`
	TriggeredAt int64   `json:"triggered_at"`
	ResolvedAt  *int64  `json:"resolved_at,omitempty"`
}

type NotificationChannel struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"` // log | gotify | ntfy | webhook
	Name      string   `json:"name"`
	Enabled   bool     `json:"enabled"`
	Config    string   `json:"config_json"`
	HasSecret bool     `json:"has_secret"`
	Events    []string `json:"events"`
	CreatedAt int64    `json:"created_at"`
	UpdatedAt int64    `json:"updated_at"`
}
