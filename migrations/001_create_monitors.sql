CREATE TABLE IF NOT EXISTS monitors (
    id BIGSERIAL PRIMARY KEY,
    name TEXT NOT NULL,
    url TEXT NOT NULL,
    method TEXT NOT NULL DEFAULT 'GET',
    interval_seconds INT NOT NULL DEFAULT 60,
    timeout_ms INT NOT NULL DEFAULT 10000,
    expected_status INT NOT NULL DEFAULT 200,
    enabled BOOLEAN NOT NULL DEFAULT true,
    notify_telegram BOOLEAN NOT NULL DEFAULT true,
    notify_email BOOLEAN NOT NULL DEFAULT false,
    ssl_expires_at TIMESTAMPTZ,
    next_check_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS monitors_due_idx ON monitors (next_check_at) WHERE enabled;

CREATE TABLE IF NOT EXISTS checks (
    id BIGSERIAL PRIMARY KEY,
    monitor_id BIGINT NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    status TEXT NOT NULL CHECK (status IN ('up', 'down')),
    status_code INT,
    latency_ms INT,
    error TEXT,
    checked_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS checks_monitor_checked_at_idx ON checks (monitor_id, checked_at DESC);

CREATE TABLE IF NOT EXISTS incidents (
    id BIGSERIAL PRIMARY KEY,
    monitor_id BIGINT NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
    cause TEXT NOT NULL DEFAULT '',
    last_error TEXT,
    last_status_code INT,
    started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    resolved_at TIMESTAMPTZ
);

-- Satu incident terbuka per monitor: cegah incident dobel tanpa kode tambahan.
CREATE UNIQUE INDEX IF NOT EXISTS incidents_open_per_monitor_idx ON incidents (monitor_id) WHERE resolved_at IS NULL;
CREATE INDEX IF NOT EXISTS incidents_started_at_idx ON incidents (started_at DESC);
