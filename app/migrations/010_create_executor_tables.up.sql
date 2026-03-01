-- 010: executor registry tables
CREATE TABLE IF NOT EXISTS executor_pool (
    pool_name       VARCHAR PRIMARY KEY,
    pool_dns_name   VARCHAR NOT NULL,
    description     VARCHAR,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Seed the default community pool
INSERT INTO executor_pool (pool_name, pool_dns_name, description)
VALUES ('community', 'executor-community.gohnnect.svc.cluster.local', 'Default executor pool')
ON CONFLICT (pool_name) DO NOTHING;

CREATE TABLE IF NOT EXISTS executor_registry (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    address             VARCHAR NOT NULL UNIQUE,
    pool_name           VARCHAR NOT NULL REFERENCES executor_pool(pool_name),
    status              VARCHAR NOT NULL DEFAULT 'HEALTHY',
    last_seen           TIMESTAMPTZ,
    registered_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    cpu_percent         DOUBLE PRECISION,
    memory_used_bytes   BIGINT,
    memory_limit_bytes  BIGINT,
    jvm_heap_used       BIGINT,
    jvm_heap_max        BIGINT,
    thread_count        INT,
    metrics_updated_at  TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS executor_tenant_pool (
    client_prefix   VARCHAR PRIMARY KEY,
    pool_name       VARCHAR NOT NULL REFERENCES executor_pool(pool_name)
);
