-- Historique des connexions, micro-coupures et causes de déconnexion par agent (stocké côté Hub)
CREATE TABLE IF NOT EXISTS agent_connection_events (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  agent_id TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
  event_type TEXT NOT NULL,
  level TEXT NOT NULL,
  reason_code TEXT NOT NULL,
  reason_text TEXT NOT NULL,
  raw_error TEXT NOT NULL DEFAULT '',
  duration_sec INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_conn_events_agent_ts ON agent_connection_events(agent_id, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_conn_events_ts ON agent_connection_events(created_at);
