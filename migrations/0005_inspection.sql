-- 0005_inspection.sql：M4 检查与整改。
-- 1) inspections：检查单头（日检/周检、地块/任务/责任人关联、现场问题照片、状态 open/closed）
-- 2) inspection_items：检查项（合格/异常/不适用与备注，异常项可下发整改单）
-- 3) rectifications：整改单（问题、期限、整改责任人、复查人、流转状态与升级督办）

CREATE TABLE IF NOT EXISTS inspections (
    id             BIGSERIAL PRIMARY KEY,
    check_date     DATE        NOT NULL DEFAULT CURRENT_DATE,
    check_type     TEXT        NOT NULL DEFAULT 'daily',
    title          TEXT        NOT NULL DEFAULT '',
    plot_id        BIGINT      REFERENCES plots(id),
    task_id        BIGINT      REFERENCES tasks(id),
    target_user_id BIGINT      REFERENCES users(id),
    inspector_id   BIGINT      NOT NULL REFERENCES users(id),
    status         TEXT        NOT NULL DEFAULT 'open',
    note           TEXT        NOT NULL DEFAULT '',
    photos         JSONB       NOT NULL DEFAULT '[]'::jsonb,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    version        INTEGER     NOT NULL DEFAULT 1,
    deleted_at     TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_inspections_date ON inspections (check_date);
CREATE INDEX IF NOT EXISTS idx_inspections_status ON inspections (status);

CREATE TABLE IF NOT EXISTS inspection_items (
    id            BIGSERIAL PRIMARY KEY,
    inspection_id BIGINT      NOT NULL REFERENCES inspections(id),
    seq           INTEGER     NOT NULL DEFAULT 1,
    name          TEXT        NOT NULL,
    result        TEXT        NOT NULL DEFAULT 'pass',
    remark        TEXT        NOT NULL DEFAULT '',
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       INTEGER     NOT NULL DEFAULT 1,
    deleted_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_inspect_items_inspection ON inspection_items (inspection_id);

CREATE TABLE IF NOT EXISTS rectifications (
    id              BIGSERIAL PRIMARY KEY,
    inspection_id   BIGINT      NOT NULL REFERENCES inspections(id),
    item_id         BIGINT      REFERENCES inspection_items(id),
    title           TEXT        NOT NULL,
    issue           TEXT        NOT NULL DEFAULT '',
    requirement     TEXT        NOT NULL DEFAULT '',
    photos          JSONB       NOT NULL DEFAULT '[]'::jsonb,
    assignee_id     BIGINT      NOT NULL REFERENCES users(id),
    reviewer_id     BIGINT      NOT NULL REFERENCES users(id),
    due_date        DATE        NOT NULL,
    status          TEXT        NOT NULL DEFAULT 'pending',
    rectify_note    TEXT        NOT NULL DEFAULT '',
    rectify_photos  JSONB       NOT NULL DEFAULT '[]'::jsonb,
    rectified_by    BIGINT      REFERENCES users(id),
    rectified_at    TIMESTAMPTZ,
    reviewed_by     BIGINT      REFERENCES users(id),
    reviewed_at     TIMESTAMPTZ,
    review_note     TEXT        NOT NULL DEFAULT '',
    escalated       BOOLEAN     NOT NULL DEFAULT FALSE,
    escalated_by    BIGINT      REFERENCES users(id),
    escalated_at    TIMESTAMPTZ,
    escalate_note   TEXT        NOT NULL DEFAULT '',
    created_by      BIGINT      REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1,
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_rect_inspection ON rectifications (inspection_id);
CREATE INDEX IF NOT EXISTS idx_rect_assignee ON rectifications (assignee_id);
CREATE INDEX IF NOT EXISTS idx_rect_status_due ON rectifications (status, due_date);
CREATE UNIQUE INDEX IF NOT EXISTS uq_rect_item ON rectifications (item_id)
    WHERE item_id IS NOT NULL AND deleted_at IS NULL;
