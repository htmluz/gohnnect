-- 011: execution queue table (DB-backed, no AMQP)
CREATE TABLE IF NOT EXISTS execution_queue (
    id              BIGSERIAL PRIMARY KEY,
    client_prefix   VARCHAR NOT NULL,
    workflow_name   VARCHAR NOT NULL,
    integration_type VARCHAR NOT NULL,
    payload         JSONB NOT NULL,
    pool_name       VARCHAR NOT NULL DEFAULT 'community',
    status          VARCHAR NOT NULL DEFAULT 'PENDING',
    attempts        INT NOT NULL DEFAULT 0,
    max_attempts    INT NOT NULL DEFAULT 1,
    scheduled_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    claimed_at      TIMESTAMPTZ,
    claimed_by      VARCHAR,
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_execution_queue_status_scheduled
    ON execution_queue (status, scheduled_at)
    WHERE status = 'PENDING';
