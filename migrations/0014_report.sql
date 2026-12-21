-- 0014_report.sql：M12 报表驾驶舱（P2）。
-- 定位：周报、月报、导出与管理驾驶舱；报告内容由业务数据只读聚合，不手工填数。
-- 快照记录已生成的周报/月报（kind + period 唯一，重复生成刷新内容并递增 version）。

CREATE TABLE IF NOT EXISTS report_snapshots (
    id            BIGSERIAL PRIMARY KEY,
    kind          TEXT        NOT NULL, -- weekly / monthly
    period        TEXT        NOT NULL, -- YYYY-Www / YYYY-MM
    title         TEXT        NOT NULL DEFAULT '',
    payload       JSONB       NOT NULL DEFAULT '{}'::jsonb,
    generated_by  BIGINT      REFERENCES users(id),
    generated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       INTEGER     NOT NULL DEFAULT 1
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_report_snapshots_kind_period ON report_snapshots (kind, period);
CREATE INDEX IF NOT EXISTS idx_report_snapshots_generated_at ON report_snapshots (generated_at DESC);
