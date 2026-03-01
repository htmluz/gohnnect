-- 007: AI catalog table
CREATE TABLE IF NOT EXISTS ai_catalog (
    id               BIGSERIAL PRIMARY KEY,
    client_prefix    VARCHAR NOT NULL,
    provider         VARCHAR NOT NULL,
    name             VARCHAR NOT NULL,
    hash_key         VARCHAR NOT NULL,
    active           BOOLEAN NOT NULL DEFAULT TRUE,
    json_config      TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified    TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_modified_by VARCHAR,
    UNIQUE (client_prefix, hash_key)
);
