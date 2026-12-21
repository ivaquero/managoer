-- 0012_training.sql：M9 知识与培训（P1）。
-- sop_documents：制度/SOP 库，支持版本与发布状态；training_sessions：培训场次；
-- training_attendances：签到与考试成绩，同场次同一人唯一。
-- 定位：只做留痕与汇总，不替代现场培训沟通。

CREATE TABLE IF NOT EXISTS sop_documents (
    id             BIGSERIAL PRIMARY KEY,
    doc_code       TEXT        NOT NULL UNIQUE,
    title          TEXT        NOT NULL DEFAULT '',
    category       TEXT        NOT NULL DEFAULT '',
    doc_version    TEXT        NOT NULL DEFAULT 'v1',
    content        TEXT        NOT NULL DEFAULT '',
    status         TEXT        NOT NULL DEFAULT 'draft', -- draft / published
    effective_on   DATE,
    created_by     BIGINT      REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_sop_status ON sop_documents (status);

CREATE TABLE IF NOT EXISTS training_sessions (
    id             BIGSERIAL PRIMARY KEY,
    title          TEXT        NOT NULL DEFAULT '',
    sop_id         BIGINT      REFERENCES sop_documents(id),
    trainer_id     BIGINT      REFERENCES users(id),
    trained_on     DATE        NOT NULL DEFAULT CURRENT_DATE,
    duration_min   INTEGER     NOT NULL DEFAULT 0,
    location       TEXT        NOT NULL DEFAULT '',
    pass_score     NUMERIC(5,2) NOT NULL DEFAULT 60,
    note           TEXT        NOT NULL DEFAULT '',
    created_by     BIGINT      REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_training_session_date ON training_sessions (trained_on);

CREATE TABLE IF NOT EXISTS training_attendances (
    id             BIGSERIAL PRIMARY KEY,
    session_id     BIGINT      NOT NULL REFERENCES training_sessions(id),
    user_id        BIGINT      NOT NULL REFERENCES users(id),
    status         TEXT        NOT NULL DEFAULT 'present', -- present / absent
    score          NUMERIC(5,2),
    note           TEXT        NOT NULL DEFAULT '',
    created_by     BIGINT      REFERENCES users(id),
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ,
    CONSTRAINT uq_training_attendance UNIQUE (session_id, user_id)
);
CREATE INDEX IF NOT EXISTS idx_training_attendance_session ON training_attendances (session_id);
