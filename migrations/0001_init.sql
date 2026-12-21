-- 0001_init.sql：P0 原型 Gate 所需的核心表结构。
-- 约定：所有业务表预留 created_at / updated_at / version / deleted_at，为后续移动端增量同步做准备。

CREATE TABLE IF NOT EXISTS users (
    id            BIGSERIAL PRIMARY KEY,
    username      TEXT        NOT NULL UNIQUE,
    password_hash TEXT        NOT NULL,
    display_name  TEXT        NOT NULL,
    role          TEXT        NOT NULL,
    active        BOOLEAN     NOT NULL DEFAULT TRUE,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       INTEGER     NOT NULL DEFAULT 1,
    deleted_at    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS plots (
    id            BIGSERIAL PRIMARY KEY,
    name          TEXT        NOT NULL,
    zone          TEXT        NOT NULL DEFAULT '',
    area_mu       NUMERIC(10,2) NOT NULL DEFAULT 0,
    owner_user_id BIGINT      REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       INTEGER     NOT NULL DEFAULT 1,
    deleted_at    TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS varieties (
    id              BIGSERIAL PRIMARY KEY,
    name            TEXT        NOT NULL,
    category        TEXT        NOT NULL,
    tier            TEXT        NOT NULL DEFAULT '',
    safety_stock_kg NUMERIC(10,2) NOT NULL DEFAULT 0,
    unit            TEXT        NOT NULL DEFAULT 'kg',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1,
    deleted_at      TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS planting_plans (
    id                   BIGSERIAL PRIMARY KEY,
    week                 TEXT        NOT NULL,
    plot_id              BIGINT      NOT NULL REFERENCES plots(id),
    variety_id           BIGINT      NOT NULL REFERENCES varieties(id),
    area_mu              NUMERIC(10,2) NOT NULL DEFAULT 0,
    sow_date             DATE,
    transplant_date      DATE,
    harvest_start        DATE,
    harvest_end          DATE,
    owner_user_id        BIGINT      REFERENCES users(id),
    demand_kg            NUMERIC(10,2) NOT NULL DEFAULT 0,
    expected_harvest_kg  NUMERIC(10,2) NOT NULL DEFAULT 0,
    destination          TEXT        NOT NULL DEFAULT '',
    status               TEXT        NOT NULL DEFAULT 'draft',
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    version              INTEGER     NOT NULL DEFAULT 1,
    deleted_at           TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_plans_week ON planting_plans (week);
CREATE INDEX IF NOT EXISTS idx_plans_variety ON planting_plans (variety_id);

CREATE TABLE IF NOT EXISTS tasks (
    id             BIGSERIAL PRIMARY KEY,
    plan_id        BIGINT      REFERENCES planting_plans(id),
    title          TEXT        NOT NULL,
    task_type      TEXT        NOT NULL DEFAULT '其他',
    assignee_id    BIGINT      NOT NULL REFERENCES users(id),
    checker_id     BIGINT      REFERENCES users(id),
    due_date       DATE        NOT NULL,
    status         TEXT        NOT NULL DEFAULT 'pending',
    completed_at   TIMESTAMPTZ,
    note           TEXT        NOT NULL DEFAULT '',
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_tasks_due_status ON tasks (due_date, status);
CREATE INDEX IF NOT EXISTS idx_tasks_assignee ON tasks (assignee_id);

CREATE TABLE IF NOT EXISTS execution_records (
    id           BIGSERIAL PRIMARY KEY,
    task_id      BIGINT      NOT NULL REFERENCES tasks(id),
    batch_code   TEXT        NOT NULL DEFAULT '',
    input_items  TEXT        NOT NULL DEFAULT '',
    photos       JSONB       NOT NULL DEFAULT '[]'::jsonb,
    abnormal     TEXT        NOT NULL DEFAULT '',
    recorded_by  BIGINT      REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    version      INTEGER     NOT NULL DEFAULT 1,
    deleted_at   TIMESTAMPTZ
);

CREATE TABLE IF NOT EXISTS audit_logs (
    id         BIGSERIAL PRIMARY KEY,
    user_id    BIGINT,
    action     TEXT        NOT NULL,
    entity     TEXT        NOT NULL DEFAULT '',
    entity_id  TEXT        NOT NULL DEFAULT '',
    detail     JSONB       NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS idempotency_keys (
    key           TEXT        PRIMARY KEY,
    method        TEXT        NOT NULL,
    path          TEXT        NOT NULL,
    status_code   INTEGER     NOT NULL,
    response_body JSONB       NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
