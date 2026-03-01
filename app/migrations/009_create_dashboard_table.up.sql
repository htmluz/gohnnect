-- 009: dashboard table
CREATE TABLE IF NOT EXISTS dashboard_execution (
    client_prefix           VARCHAR NOT NULL,
    workflow_name           VARCHAR NOT NULL,
    process_type            VARCHAR NOT NULL,
    last_execution_start    TIMESTAMPTZ,
    last_execution_end      TIMESTAMPTZ,
    last_execution_status   VARCHAR,
    running_count           INT NOT NULL DEFAULT 0,
    PRIMARY KEY (client_prefix, workflow_name, process_type)
);
