-- 0009_trial.sql：M11 试种评估（P1）。
-- trial_batches：试验批次，记录产量/成本/病虫害/市场接受度/复种价值与结论。
-- 结论 success/failed 驱动 M5 试种成功率；pending 不计入分母。结论仅供推广决策，不自动替换第一梯队。

CREATE TABLE IF NOT EXISTS trial_batches (
    id             BIGSERIAL PRIMARY KEY,
    trial_code     TEXT        NOT NULL UNIQUE,
    title          TEXT        NOT NULL DEFAULT '',
    variety_id     BIGINT      REFERENCES varieties(id),
    plot_id        BIGINT      REFERENCES plots(id),
    sow_date       DATE,
    harvest_date   DATE,
    yield_kg       NUMERIC(12,2) NOT NULL DEFAULT 0,
    cost           NUMERIC(12,2) NOT NULL DEFAULT 0,
    pest_score     INTEGER     NOT NULL DEFAULT 0, -- 0-5，越低越好
    market_score   INTEGER     NOT NULL DEFAULT 0, -- 0-5，越高越好
    replant_value  INTEGER     NOT NULL DEFAULT 0, -- 0-5，越高越好
    result         TEXT        NOT NULL DEFAULT 'pending', -- pending/success/failed
    conclusion     TEXT        NOT NULL DEFAULT '',
    decided_by     BIGINT      REFERENCES users(id),
    decided_at     TIMESTAMPTZ,
    note           TEXT        NOT NULL DEFAULT '',
    created_by     BIGINT      REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_trial_batches_result ON trial_batches (result);
CREATE INDEX IF NOT EXISTS idx_trial_batches_variety ON trial_batches (variety_id);
