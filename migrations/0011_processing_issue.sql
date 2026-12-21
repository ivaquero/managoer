-- 0011_processing_issue.sql：M8 加工领用自动出库（P1）。
-- processing_issues：加工批次领用记录；每条领用对应一条 inventory_movements(out, ref_type='processing')。
-- 同一加工批次从同一库存批次重复领用返回 409（唯一约束 batch_id + source_batch_id）。

CREATE TABLE IF NOT EXISTS processing_issues (
    id             BIGSERIAL PRIMARY KEY,
    batch_id       BIGINT      NOT NULL REFERENCES processing_batches(id),
    source_batch_id BIGINT     NOT NULL REFERENCES inventory_batches(id),
    quantity_kg    NUMERIC(12,2) NOT NULL,
    happened_at    DATE        NOT NULL DEFAULT CURRENT_DATE,
    movement_id    BIGINT      REFERENCES inventory_movements(id),
    note           TEXT        NOT NULL DEFAULT '',
    created_by     BIGINT      REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ,
    CONSTRAINT uq_processing_issue_batch_source UNIQUE (batch_id, source_batch_id)
);
CREATE INDEX IF NOT EXISTS idx_processing_issue_batch ON processing_issues (batch_id);
CREATE INDEX IF NOT EXISTS idx_processing_issue_source ON processing_issues (source_batch_id);
