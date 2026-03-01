-- 012: job schedule table (built-in scheduler, replaces Quartz)
CREATE TABLE IF NOT EXISTS job_schedule (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    client_prefix   VARCHAR NOT NULL,
    workflow_name   VARCHAR NOT NULL,
    cron_expression VARCHAR NOT NULL,
    pool_name       VARCHAR NOT NULL DEFAULT 'community',
    timeout         INT NOT NULL DEFAULT 14400,
    multithread     INT NOT NULL DEFAULT 1,
    active          BOOLEAN NOT NULL DEFAULT TRUE,
    next_run_at     TIMESTAMPTZ,
    last_run_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (client_prefix, workflow_name)
);
