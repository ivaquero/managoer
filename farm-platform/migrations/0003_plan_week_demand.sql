-- 0003_plan_week_demand.sql：M2 周状态 + 发布需求快照 + 发布任务幂等键。
-- 需求粒度改为「周 × 品种」：移除 planting_plans.demand_kg / status，由 plan_weeks 统一表达周状态。

CREATE TABLE IF NOT EXISTS plan_weeks (
    id                 BIGSERIAL PRIMARY KEY,
    week               TEXT        NOT NULL UNIQUE,
    status             TEXT        NOT NULL DEFAULT 'draft', -- draft | published | closed
    demand_snapshot_at TIMESTAMPTZ,
    demand_snapshot_by BIGINT      REFERENCES users(id),
    published_at       TIMESTAMPTZ,
    published_by       BIGINT      REFERENCES users(id),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    version            INTEGER     NOT NULL DEFAULT 1
);

CREATE TABLE IF NOT EXISTS plan_demand_snapshots (
    id              BIGSERIAL PRIMARY KEY,
    week            TEXT          NOT NULL,
    variety_id      BIGINT        NOT NULL REFERENCES varieties(id),
    demand_kg       NUMERIC(10,2) NOT NULL DEFAULT 0,
    sales_kg        NUMERIC(10,2) NOT NULL DEFAULT 0,
    processing_kg   NUMERIC(10,2) NOT NULL DEFAULT 0,
    dining_kg       NUMERIC(10,2) NOT NULL DEFAULT 0,
    other_kg        NUMERIC(10,2) NOT NULL DEFAULT 0,
    safety_stock_kg NUMERIC(10,2) NOT NULL DEFAULT 0,
    entry_count     INTEGER       NOT NULL DEFAULT 0,
    captured_at     TIMESTAMPTZ   NOT NULL DEFAULT now(),
    captured_by     BIGINT        REFERENCES users(id),
    UNIQUE (week, variety_id)
);
CREATE INDEX IF NOT EXISTS idx_plan_snapshots_week ON plan_demand_snapshots (week);

ALTER TABLE planting_plans ADD COLUMN IF NOT EXISTS created_by BIGINT REFERENCES users(id);
ALTER TABLE planting_plans ADD COLUMN IF NOT EXISTS updated_by BIGINT REFERENCES users(id);
CREATE INDEX IF NOT EXISTS idx_plans_week_variety ON planting_plans (week, variety_id);

ALTER TABLE tasks ADD COLUMN IF NOT EXISTS source_key TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS uq_tasks_source_key ON tasks (source_key) WHERE source_key IS NOT NULL;

-- 旧数据回填：历史周视为已发布；快照需求取旧行级 demand_kg 按品种求和，安全库存取品种当前值。
INSERT INTO plan_weeks (week, status, demand_snapshot_at, published_at, created_at, updated_at)
SELECT week, 'published', now(), now(), now(), now()
FROM planting_plans
WHERE deleted_at IS NULL
GROUP BY week
ON CONFLICT (week) DO NOTHING;

INSERT INTO plan_demand_snapshots
    (week, variety_id, demand_kg, safety_stock_kg, entry_count, captured_at)
SELECT w.week, v.id,
       COALESCE((SELECT SUM(pp.demand_kg) FROM planting_plans pp
                 WHERE pp.week = w.week AND pp.variety_id = v.id AND pp.deleted_at IS NULL), 0),
       COALESCE(v.safety_stock_kg, 0), 0, now()
FROM (SELECT DISTINCT week FROM planting_plans WHERE deleted_at IS NULL) w
CROSS JOIN varieties v
WHERE v.deleted_at IS NULL
ON CONFLICT (week, variety_id) DO NOTHING;

ALTER TABLE planting_plans DROP COLUMN IF EXISTS demand_kg;
ALTER TABLE planting_plans DROP COLUMN IF EXISTS status;
