-- 0008_processing.sql：M8 加工管理（P1）。
-- processing_batches：加工批次，领用库存、产出、质检（passed/failed）、保质期与成本。
-- 质检结果驱动 M5 质量合格率 = 已质检批次中 passed 的占比。

CREATE TABLE IF NOT EXISTS processing_batches (
    id             BIGSERIAL PRIMARY KEY,
    batch_code     TEXT        NOT NULL UNIQUE,
    title          TEXT        NOT NULL DEFAULT '',
    variety_id     BIGINT      REFERENCES varieties(id),
    source_batch_id BIGINT     REFERENCES inventory_batches(id), -- 领用的库存批次
    input_kg       NUMERIC(12,2) NOT NULL DEFAULT 0,
    output_kg      NUMERIC(12,2) NOT NULL DEFAULT 0,
    yield_rate     NUMERIC(6,4) NOT NULL DEFAULT 0,
    check_result   TEXT        NOT NULL DEFAULT 'pending', -- pending/passed/failed
    check_note     TEXT        NOT NULL DEFAULT '',
    checked_by     BIGINT      REFERENCES users(id),
    checked_at     TIMESTAMPTZ,
    shelf_life_days INTEGER    NOT NULL DEFAULT 0,
    cost           NUMERIC(12,2) NOT NULL DEFAULT 0,
    produced_on    DATE        NOT NULL DEFAULT CURRENT_DATE,
    note           TEXT        NOT NULL DEFAULT '',
    created_by     BIGINT      REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_proc_batches_date ON processing_batches (produced_on);
CREATE INDEX IF NOT EXISTS idx_proc_batches_check ON processing_batches (check_result);
