-- 0013_people.sql：M10 人员与纪律（P1）。
-- 定位：岗位职责、A/B 角、交接清单、书面警告、改进期与证据链的留痕与汇总；
--       只记录事实，不自动作出清退、停岗或奖惩决定，清退须走线下合法程序。

-- 岗位职责与 A/B 角：user_id 为 A 角（主责），backup_user_id 为 B 角（备份）。
CREATE TABLE IF NOT EXISTS staff_duties (
    id              BIGSERIAL PRIMARY KEY,
    user_id         BIGINT      NOT NULL REFERENCES users(id),
    post            TEXT        NOT NULL DEFAULT '',
    duty            TEXT        NOT NULL DEFAULT '',
    backup_user_id  BIGINT      REFERENCES users(id),
    effective_on    DATE,
    note            TEXT        NOT NULL DEFAULT '',
    created_by      BIGINT      REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1,
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_staff_duties_user ON staff_duties (user_id);
CREATE INDEX IF NOT EXISTS idx_staff_duties_backup ON staff_duties (backup_user_id);

-- 交接清单：from_user_id 交出、to_user_id 接收；status: pending / confirmed。
CREATE TABLE IF NOT EXISTS staff_handovers (
    id              BIGSERIAL PRIMARY KEY,
    title           TEXT        NOT NULL DEFAULT '',
    from_user_id    BIGINT      NOT NULL REFERENCES users(id),
    to_user_id      BIGINT      NOT NULL REFERENCES users(id),
    handover_on     DATE        NOT NULL DEFAULT CURRENT_DATE,
    items           TEXT        NOT NULL DEFAULT '',
    status          TEXT        NOT NULL DEFAULT 'pending',
    confirmed_at    TIMESTAMPTZ,
    note            TEXT        NOT NULL DEFAULT '',
    created_by      BIGINT      REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1,
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_staff_handovers_status ON staff_handovers (status, handover_on);

-- 书面警告：level: verbal / written；status: issued / acknowledged；evidence 为证据链条目（照片地址或文字说明）。
CREATE TABLE IF NOT EXISTS discipline_warnings (
    id              BIGSERIAL PRIMARY KEY,
    warning_no      TEXT        NOT NULL,
    user_id         BIGINT      NOT NULL REFERENCES users(id),
    level           TEXT        NOT NULL DEFAULT 'written',
    reason          TEXT        NOT NULL DEFAULT '',
    occurred_on     DATE        NOT NULL DEFAULT CURRENT_DATE,
    evidence        JSONB       NOT NULL DEFAULT '[]'::jsonb,
    status          TEXT        NOT NULL DEFAULT 'issued',
    acknowledged_at TIMESTAMPTZ,
    note            TEXT        NOT NULL DEFAULT '',
    issued_by       BIGINT      REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1,
    deleted_at      TIMESTAMPTZ
);
CREATE UNIQUE INDEX IF NOT EXISTS uq_discipline_warnings_no ON discipline_warnings (warning_no) WHERE deleted_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_discipline_warnings_user ON discipline_warnings (user_id);

-- 改进期：result: ongoing / passed / failed；evidence 为复查证据链；reviewed_at 为复查时间。
CREATE TABLE IF NOT EXISTS improvement_plans (
    id              BIGSERIAL PRIMARY KEY,
    warning_id      BIGINT      NOT NULL REFERENCES discipline_warnings(id),
    user_id         BIGINT      NOT NULL REFERENCES users(id),
    goal            TEXT        NOT NULL DEFAULT '',
    start_on        DATE        NOT NULL DEFAULT CURRENT_DATE,
    end_on          DATE        NOT NULL,
    result          TEXT        NOT NULL DEFAULT 'ongoing',
    reviewed_at     TIMESTAMPTZ,
    review_note     TEXT        NOT NULL DEFAULT '',
    evidence        JSONB       NOT NULL DEFAULT '[]'::jsonb,
    note            TEXT        NOT NULL DEFAULT '',
    created_by      BIGINT      REFERENCES users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    version         INTEGER     NOT NULL DEFAULT 1,
    deleted_at      TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_improvement_plans_warning ON improvement_plans (warning_id);
CREATE INDEX IF NOT EXISTS idx_improvement_plans_user ON improvement_plans (user_id);
