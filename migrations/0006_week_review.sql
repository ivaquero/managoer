-- 0006_week_review.sql：P0 闭环最后一环——周复盘回写 M2。
-- 周复盘汇总 M1-M5 当周数据，管理者确认实际采收量后回写计划行，周状态转 closed 并锁定。

CREATE TABLE IF NOT EXISTS week_reviews (
    id              BIGSERIAL PRIMARY KEY,
    week            TEXT        NOT NULL UNIQUE REFERENCES plan_weeks(week),
    status          TEXT        NOT NULL DEFAULT 'submitted', -- submitted（P0 只保留提交态；草案实时计算不落库）
    decisions       TEXT        NOT NULL DEFAULT '',
    confirmed_harvest JSONB     NOT NULL DEFAULT '[]',
    reviewed_by     BIGINT      REFERENCES users(id),
    reviewed_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1
);

ALTER TABLE plan_weeks ADD COLUMN IF NOT EXISTS reviewed_at TIMESTAMPTZ;
ALTER TABLE plan_weeks ADD COLUMN IF NOT EXISTS reviewed_by BIGINT REFERENCES users(id);

CREATE INDEX IF NOT EXISTS idx_week_reviews_week ON week_reviews (week);
