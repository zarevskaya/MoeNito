CREATE TABLE IF NOT EXISTS os_update_jobs_new (
    id          TEXT PRIMARY KEY,
    agent_id    TEXT NOT NULL REFERENCES agents(id) ON DELETE CASCADE,
    action      TEXT NOT NULL CHECK (action IN ('os_check', 'os_upgrade', 'os_reboot', 'os_autoremove')),
    status      TEXT NOT NULL CHECK (status IN ('running', 'ok', 'error')),
    logs        TEXT NOT NULL DEFAULT '',
    error       TEXT NOT NULL DEFAULT '',
    started_at  INTEGER NOT NULL,
    finished_at INTEGER
);

INSERT INTO os_update_jobs_new (id, agent_id, action, status, logs, error, started_at, finished_at)
SELECT id, agent_id, action, status, logs, error, started_at, finished_at FROM os_update_jobs;

DROP TABLE os_update_jobs;
ALTER TABLE os_update_jobs_new RENAME TO os_update_jobs;
CREATE INDEX IF NOT EXISTS idx_os_update_jobs_agent_started ON os_update_jobs(agent_id, started_at DESC);
