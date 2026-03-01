-- 001: workflow tables (main, staging, historic, keyvalue)
CREATE TABLE IF NOT EXISTS workflow (
    workflow_name                          VARCHAR NOT NULL,
    client_prefix                          VARCHAR NOT NULL,
    integration_type                       VARCHAR NOT NULL,
    starter_action                         TEXT,
    url_reintegrate                        VARCHAR,
    active                                 VARCHAR(1) NOT NULL DEFAULT 'S',
    workflow_description                   VARCHAR,
    max_failures_before_deactivation       INT NOT NULL DEFAULT 0,
    emails_to_notify_after_failure         VARCHAR,
    pending_notification_about_deactivation BOOLEAN NOT NULL DEFAULT FALSE,
    pending_job_scheduling_removal         BOOLEAN NOT NULL DEFAULT FALSE,
    consecutive_failure_count              INT NOT NULL DEFAULT 0,
    routing_key                            VARCHAR NOT NULL DEFAULT 'community',
    timeout                                INT NOT NULL DEFAULT 14400,
    multithread                            INT NOT NULL DEFAULT 1,
    last_modified_by                       VARCHAR,
    created_at                             TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified                          TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workflow_name, client_prefix)
);

CREATE TABLE IF NOT EXISTS workflow_staging (
    workflow_name        VARCHAR NOT NULL,
    client_prefix        VARCHAR NOT NULL,
    integration_type     VARCHAR NOT NULL,
    starter_action       TEXT,
    url_reintegrate      VARCHAR,
    active               VARCHAR(1) NOT NULL DEFAULT 'S',
    workflow_description VARCHAR,
    routing_key          VARCHAR NOT NULL DEFAULT 'community',
    timeout              INT NOT NULL DEFAULT 14400,
    multithread          INT NOT NULL DEFAULT 1,
    last_modified_by     VARCHAR,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified        TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (workflow_name, client_prefix)
);

CREATE TABLE IF NOT EXISTS workflow_historic (
    id                   BIGSERIAL PRIMARY KEY,
    workflow_name        VARCHAR NOT NULL,
    client_prefix        VARCHAR NOT NULL,
    integration_type     VARCHAR NOT NULL,
    starter_action       TEXT,
    url_reintegrate      VARCHAR,
    active               VARCHAR(1) NOT NULL DEFAULT 'S',
    workflow_description VARCHAR,
    routing_key          VARCHAR NOT NULL DEFAULT 'community',
    timeout              INT NOT NULL DEFAULT 14400,
    multithread          INT NOT NULL DEFAULT 1,
    last_modified_by     VARCHAR,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS keyvalue (
    client_prefix   VARCHAR NOT NULL,
    key             VARCHAR NOT NULL,
    value           TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified   TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified_by VARCHAR,
    PRIMARY KEY (client_prefix, key)
);
