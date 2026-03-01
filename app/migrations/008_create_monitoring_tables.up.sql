-- 008: monitoring tables
CREATE TABLE IF NOT EXISTS monitoring_process (
    monitoring_process_id   VARCHAR PRIMARY KEY,
    process_type            VARCHAR NOT NULL,
    integration_identifier  VARCHAR NOT NULL,
    result_status           VARCHAR NOT NULL DEFAULT 'RUNNING',
    start_date_time         TIMESTAMPTZ NOT NULL,
    end_date_time           TIMESTAMPTZ,
    is_job                  BOOLEAN NOT NULL DEFAULT FALSE,
    client_prefix           VARCHAR NOT NULL,
    total_bytes             BIGINT NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS monitoring_line (
    id                      BIGSERIAL PRIMARY KEY,
    monitoring_process_id   VARCHAR NOT NULL REFERENCES monitoring_process(monitoring_process_id),
    timestamp               TIMESTAMPTZ NOT NULL,
    level                   VARCHAR NOT NULL,
    message                 TEXT,
    has_details             BOOLEAN NOT NULL DEFAULT FALSE,
    id_to_reintegrate       VARCHAR,
    client_prefix           VARCHAR NOT NULL,
    action_name             VARCHAR,
    action_type             VARCHAR
);

CREATE TABLE IF NOT EXISTS monitoring_line_details (
    line_id     BIGINT PRIMARY KEY REFERENCES monitoring_line(id),
    details     JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_monitoring_line_process_id
    ON monitoring_line (monitoring_process_id);
CREATE INDEX IF NOT EXISTS idx_monitoring_process_client_prefix
    ON monitoring_process (client_prefix);
