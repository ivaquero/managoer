-- 0015_dining.sql：M13 餐饮休闲（P2）。
-- 覆盖菜品与成本、每日菜单、卫生检查、餐饮采购与预订；只做留痕与汇总，不自动结算或处罚。

-- 菜品：菜单基础数据；成本与售价用于成本率统计（成本率 = 成本 / 售价）。
CREATE TABLE IF NOT EXISTS dining_dishes (
    id          BIGSERIAL PRIMARY KEY,
    name        TEXT        NOT NULL,
    category    TEXT        NOT NULL DEFAULT '热菜', -- 热菜/凉菜/主食/汤/点心/饮品
    price       NUMERIC(12,2) NOT NULL DEFAULT 0,
    cost        NUMERIC(12,2) NOT NULL DEFAULT 0,
    note        TEXT        NOT NULL DEFAULT '',
    created_by  BIGINT      REFERENCES users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    version     INTEGER     NOT NULL DEFAULT 1,
    deleted_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_dining_dishes_category ON dining_dishes (category);

-- 每日菜单：按日期 + 餐次排入菜品；引用菜品时默认沿用菜品的售价与成本，也可单独覆盖售价。
CREATE TABLE IF NOT EXISTS dining_menu_plans (
    id          BIGSERIAL PRIMARY KEY,
    menu_date   DATE        NOT NULL,
    meal        TEXT        NOT NULL DEFAULT 'lunch', -- breakfast / lunch / dinner
    dish_id     BIGINT      REFERENCES dining_dishes(id),
    dish_name   TEXT        NOT NULL DEFAULT '',
    price       NUMERIC(12,2) NOT NULL DEFAULT 0,
    note        TEXT        NOT NULL DEFAULT '',
    created_by  BIGINT      REFERENCES users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    version     INTEGER     NOT NULL DEFAULT 1,
    deleted_at  TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_dining_menu_plans_date ON dining_menu_plans (menu_date, meal);

-- 卫生检查：result pass/fail；不合格需登记问题说明，整改后置 rectified。
CREATE TABLE IF NOT EXISTS dining_hygiene_checks (
    id           BIGSERIAL PRIMARY KEY,
    area         TEXT        NOT NULL,
    checked_on   DATE        NOT NULL DEFAULT CURRENT_DATE,
    result       TEXT        NOT NULL DEFAULT 'pass', -- pass / fail
    issue        TEXT        NOT NULL DEFAULT '',
    rectified    BOOLEAN     NOT NULL DEFAULT false,
    rectified_at TIMESTAMPTZ,
    note         TEXT        NOT NULL DEFAULT '',
    created_by   BIGINT      REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    version      INTEGER     NOT NULL DEFAULT 1,
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_dining_hygiene_checked_on ON dining_hygiene_checks (checked_on);

-- 餐饮采购：amount = qty * unit_price（服务层按两位小数计算后落库）。
CREATE TABLE IF NOT EXISTS dining_purchases (
    id           BIGSERIAL PRIMARY KEY,
    item_name    TEXT        NOT NULL,
    qty          NUMERIC(12,2) NOT NULL DEFAULT 0,
    unit         TEXT        NOT NULL DEFAULT 'kg',
    unit_price   NUMERIC(12,2) NOT NULL DEFAULT 0,
    amount       NUMERIC(12,2) NOT NULL DEFAULT 0,
    supplier     TEXT        NOT NULL DEFAULT '',
    purchased_on DATE        NOT NULL DEFAULT CURRENT_DATE,
    note         TEXT        NOT NULL DEFAULT '',
    created_by   BIGINT      REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    version      INTEGER     NOT NULL DEFAULT 1,
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_dining_purchases_on ON dining_purchases (purchased_on);

-- 预订：status booked → confirmed → served，或 booked/confirmed → cancelled；served/cancelled 为终态。
CREATE TABLE IF NOT EXISTS dining_reservations (
    id            BIGSERIAL PRIMARY KEY,
    customer_name TEXT        NOT NULL,
    phone         TEXT        NOT NULL DEFAULT '',
    party_size    INTEGER     NOT NULL DEFAULT 1,
    res_date      DATE        NOT NULL DEFAULT CURRENT_DATE,
    res_time      TEXT        NOT NULL DEFAULT '', -- HH:MM，可空
    table_no      TEXT        NOT NULL DEFAULT '',
    status        TEXT        NOT NULL DEFAULT 'booked', -- booked / confirmed / served / cancelled
    deposit       NUMERIC(12,2) NOT NULL DEFAULT 0,
    note          TEXT        NOT NULL DEFAULT '',
    created_by    BIGINT      REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       INTEGER     NOT NULL DEFAULT 1,
    deleted_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_dining_reservations_date ON dining_reservations (res_date, status);
