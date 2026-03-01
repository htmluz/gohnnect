-- 013: cruddatabase table — named DataSource configurations for external DB connections
CREATE TABLE IF NOT EXISTS cruddatabase (
    tenant           VARCHAR NOT NULL,
    client_prefix    VARCHAR NOT NULL,
    classname        VARCHAR NOT NULL,         -- driver: Postgres, PostgresSSL, MySql, SQLServer, Oracle
    url_connection   TEXT    NOT NULL,          -- AES-256-GCM encrypted connection URL
    credential_name  VARCHAR NOT NULL,          -- references credential(name) for this client_prefix
    active           VARCHAR NOT NULL DEFAULT 'S', -- 'S' = active, 'N' = inactive
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified_by VARCHAR,
    PRIMARY KEY (tenant, client_prefix)
);
