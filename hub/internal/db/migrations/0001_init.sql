CREATE TABLE IF NOT EXISTS users (
  id             INTEGER PRIMARY KEY CHECK (id = 1),
  username       TEXT NOT NULL UNIQUE,
  password_hash  TEXT NOT NULL,
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS sessions (
  token_hash     TEXT PRIMARY KEY,
  user_id        INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ip             TEXT NOT NULL DEFAULT '',
  user_agent     TEXT NOT NULL DEFAULT '',
  expires_at     INTEGER NOT NULL,
  last_seen_at   INTEGER NOT NULL,
  created_at     INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_sessions_expires ON sessions(expires_at);

CREATE TABLE IF NOT EXISTS agents (
  id             TEXT PRIMARY KEY,
  name           TEXT NOT NULL,
  token_hash     TEXT NOT NULL UNIQUE,
  token_prefix   TEXT NOT NULL,
  hostname       TEXT NOT NULL DEFAULT '',
  os             TEXT NOT NULL DEFAULT '',
  arch           TEXT NOT NULL DEFAULT '',
  kernel         TEXT NOT NULL DEFAULT '',
  cpu_cores      INTEGER NOT NULL DEFAULT 0,
  mem_total      INTEGER NOT NULL DEFAULT 0,
  agent_version  TEXT NOT NULL DEFAULT '',
  capabilities   TEXT NOT NULL DEFAULT '[]',
  status         TEXT NOT NULL DEFAULT 'pending',
  last_seen_at   INTEGER,
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS metrics_raw (
  agent_id       TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  ts             INTEGER NOT NULL,
  cpu_pct        REAL NOT NULL,
  mem_used       INTEGER NOT NULL,
  mem_total      INTEGER NOT NULL,
  mem_pct        REAL NOT NULL,
  swap_used      INTEGER NOT NULL DEFAULT 0,
  swap_total     INTEGER NOT NULL DEFAULT 0,
  load_1         REAL NOT NULL DEFAULT 0,
  load_5         REAL NOT NULL DEFAULT 0,
  load_15        REAL NOT NULL DEFAULT 0,
  net_rx_bps     REAL NOT NULL DEFAULT 0,
  net_tx_bps     REAL NOT NULL DEFAULT 0,
  disk_read_bps  REAL NOT NULL DEFAULT 0,
  disk_write_bps REAL NOT NULL DEFAULT 0,
  disk_used_pct  REAL NOT NULL DEFAULT 0,
  uptime_sec     INTEGER NOT NULL DEFAULT 0,
  extra_json     TEXT NOT NULL DEFAULT '{}',
  PRIMARY KEY (agent_id, ts)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS metrics_5m (
  agent_id       TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  bucket_ts      INTEGER NOT NULL,
  samples        INTEGER NOT NULL,
  cpu_pct_avg    REAL NOT NULL,
  cpu_pct_max    REAL NOT NULL,
  mem_pct_avg    REAL NOT NULL,
  mem_pct_max    REAL NOT NULL,
  mem_used_avg   INTEGER NOT NULL,
  load_1_avg     REAL NOT NULL,
  net_rx_bps_avg REAL NOT NULL,
  net_tx_bps_avg REAL NOT NULL,
  disk_read_avg  REAL NOT NULL,
  disk_write_avg REAL NOT NULL,
  disk_used_max  REAL NOT NULL,
  PRIMARY KEY (agent_id, bucket_ts)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS metrics_1h (
  agent_id       TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  bucket_ts      INTEGER NOT NULL,
  samples        INTEGER NOT NULL,
  cpu_pct_avg    REAL NOT NULL,
  cpu_pct_max    REAL NOT NULL,
  mem_pct_avg    REAL NOT NULL,
  mem_pct_max    REAL NOT NULL,
  mem_used_avg   INTEGER NOT NULL,
  load_1_avg     REAL NOT NULL,
  net_rx_bps_avg REAL NOT NULL,
  net_tx_bps_avg REAL NOT NULL,
  disk_read_avg  REAL NOT NULL,
  disk_write_avg REAL NOT NULL,
  disk_used_max  REAL NOT NULL,
  PRIMARY KEY (agent_id, bucket_ts)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS agent_containers (
  agent_id       TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  container_id   TEXT NOT NULL,
  name           TEXT NOT NULL,
  image          TEXT NOT NULL,
  state          TEXT NOT NULL,
  status_text    TEXT NOT NULL DEFAULT '',
  health         TEXT NOT NULL DEFAULT '',
  cpu_pct        REAL NOT NULL DEFAULT 0,
  mem_used       INTEGER NOT NULL DEFAULT 0,
  mem_limit      INTEGER NOT NULL DEFAULT 0,
  net_rx_bps     REAL NOT NULL DEFAULT 0,
  net_tx_bps     REAL NOT NULL DEFAULT 0,
  started_at     INTEGER NOT NULL DEFAULT 0,
  updated_at     INTEGER NOT NULL,
  PRIMARY KEY (agent_id, container_id)
) WITHOUT ROWID;

CREATE TABLE IF NOT EXISTS alert_rules (
  id             TEXT PRIMARY KEY,
  agent_id       TEXT REFERENCES agents(id) ON DELETE CASCADE,
  metric         TEXT NOT NULL,
  operator       TEXT NOT NULL,
  threshold      REAL NOT NULL,
  for_seconds    INTEGER NOT NULL DEFAULT 120,
  enabled        INTEGER NOT NULL DEFAULT 1,
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS alert_events (
  id             INTEGER PRIMARY KEY AUTOINCREMENT,
  rule_id        TEXT REFERENCES alert_rules(id) ON DELETE SET NULL,
  agent_id       TEXT REFERENCES agents(id) ON DELETE CASCADE,
  severity       TEXT NOT NULL,
  state          TEXT NOT NULL,
  metric         TEXT NOT NULL,
  value          REAL NOT NULL DEFAULT 0,
  threshold      REAL NOT NULL DEFAULT 0,
  message        TEXT NOT NULL,
  triggered_at   INTEGER NOT NULL,
  resolved_at    INTEGER
);
CREATE INDEX IF NOT EXISTS idx_alert_events_time ON alert_events(triggered_at DESC);
CREATE INDEX IF NOT EXISTS idx_alert_events_open ON alert_events(rule_id, agent_id, state);

CREATE TABLE IF NOT EXISTS settings (
  key            TEXT PRIMARY KEY,
  value_json     TEXT NOT NULL,
  updated_at     INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS notification_channels (
  id             TEXT PRIMARY KEY,
  kind           TEXT NOT NULL,
  name           TEXT NOT NULL,
  enabled        INTEGER NOT NULL DEFAULT 0,
  config_json    TEXT NOT NULL DEFAULT '{}',
  secret_enc     TEXT NOT NULL DEFAULT '',
  events_json    TEXT NOT NULL DEFAULT '["firing","resolved","offline"]',
  created_at     INTEGER NOT NULL,
  updated_at     INTEGER NOT NULL
);
