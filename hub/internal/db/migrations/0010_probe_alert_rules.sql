ALTER TABLE alert_rules ADD COLUMN probe_id TEXT REFERENCES http_probes(id) ON DELETE CASCADE;
ALTER TABLE alert_events ADD COLUMN probe_id TEXT REFERENCES http_probes(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS idx_alert_events_probe_open ON alert_events(rule_id, probe_id, state);
CREATE UNIQUE INDEX IF NOT EXISTS idx_alert_events_probe_firing_unique
  ON alert_events(rule_id, probe_id)
  WHERE state = 'firing' AND rule_id IS NOT NULL AND probe_id IS NOT NULL;
