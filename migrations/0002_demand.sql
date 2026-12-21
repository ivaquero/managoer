-- 0002_demand.sql：M1 需求与订单（需求简表与周需求汇总）。
-- 边界：M1 只记录与汇总需求，不直接改写 planting_plans（由 M2 排产引用）。

CREATE TABLE IF NOT EXISTS demand_entries (
    id          BIGSERIAL PRIMARY KEY,
    week        TEXT          NOT NULL,
    source      TEXT          NOT NULL, -- sales 销售 | processing 加工 | dining 餐饮 | other 其他
    variety_id  BIGINT        NOT NULL REFERENCES varieties(id),
    quantity_kg NUMERIC(10,2) NOT NULL CHECK (quantity_kg > 0),
    note        TEXT          NOT NULL DEFAULT '',
    created_by  BIGINT        REFERENCES users(id),
    created_at  TIMESTAMPTZ   NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ   NOT NULL DEFAULT now(),
    version     INTEGER       NOT NULL DEFAULT 1,
    deleted_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_demand_week ON demand_entries (week);
CREATE INDEX IF NOT EXISTS idx_demand_variety ON demand_entries (variety_id);
