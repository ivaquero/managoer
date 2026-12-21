-- 0004_execution.sql：M3 农事执行增强。
-- 1) 执行记录：执行日期、完成量（采收量）、批次码唯一约束、任务/日期索引
-- 2) 计划行：实际采收量回写字段（供应量优先取实际值，NULL 表示尚未回写）
-- 3) 上传文件元数据（本地/对象存储共用，业务表只保存文件 URL 与元信息）

ALTER TABLE execution_records ADD COLUMN IF NOT EXISTS work_date DATE;
ALTER TABLE execution_records ADD COLUMN IF NOT EXISTS quantity_kg NUMERIC(10,2) NOT NULL DEFAULT 0;
UPDATE execution_records SET work_date = created_at::date WHERE work_date IS NULL;
ALTER TABLE execution_records ALTER COLUMN work_date SET DEFAULT CURRENT_DATE;
ALTER TABLE execution_records ALTER COLUMN work_date SET NOT NULL;
CREATE INDEX IF NOT EXISTS idx_exec_task ON execution_records (task_id);
CREATE INDEX IF NOT EXISTS idx_exec_work_date ON execution_records (work_date);
CREATE UNIQUE INDEX IF NOT EXISTS uq_exec_batch_code ON execution_records (batch_code)
    WHERE batch_code <> '' AND deleted_at IS NULL;

ALTER TABLE planting_plans ADD COLUMN IF NOT EXISTS actual_harvest_kg NUMERIC(10,2);

CREATE TABLE IF NOT EXISTS upload_files (
    id          BIGSERIAL PRIMARY KEY,
    url         TEXT        NOT NULL UNIQUE,
    name        TEXT        NOT NULL DEFAULT '',
    mime        TEXT        NOT NULL,
    size_bytes  INTEGER     NOT NULL DEFAULT 0,
    sha256      TEXT        NOT NULL,
    uploaded_by BIGINT      REFERENCES users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_upload_sha ON upload_files (sha256);
