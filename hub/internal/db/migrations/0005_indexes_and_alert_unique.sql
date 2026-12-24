-- Index secondaires sur les colonnes temporelles pour éviter les full table scans dans DownsampleAndPurge
CREATE INDEX IF NOT EXISTS idx_metrics_raw_ts ON metrics_raw(ts);
CREATE INDEX IF NOT EXISTS idx_metrics_5m_ts ON metrics_5m(bucket_ts);
CREATE INDEX IF NOT EXISTS idx_metrics_1h_ts ON metrics_1h(bucket_ts);
CREATE INDEX IF NOT EXISTS idx_os_update_jobs_started ON os_update_jobs(started_at);

-- Dédoublonne d'éventuelles alertes firing existantes avant de poser l'index partiel unique anti-TOCTOU
DELETE FROM alert_events
WHERE state = 'firing' AND rule_id IS NOT NULL
  AND id NOT IN (
    SELECT MAX(id) FROM alert_events
    WHERE state = 'firing' AND rule_id IS NOT NULL
    GROUP BY rule_id, agent_id
  );

CREATE UNIQUE INDEX IF NOT EXISTS idx_alert_events_firing_unique
  ON alert_events(rule_id, agent_id)
  WHERE state = 'firing' AND rule_id IS NOT NULL;
