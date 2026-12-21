-- 0010_sales.sql：M7 销售与配送（P1）。
-- 1) sales_customers：客户主数据；2) sales_orders：销售订单；3) sales_deliveries：配送记录。
-- 设计约束：订单确认时回写 M1 需求；配送时自动写 inventory_movements(out, ref_type='sale')，避免多套库存。

CREATE TABLE IF NOT EXISTS sales_customers (
    id            BIGSERIAL PRIMARY KEY,
    customer_code TEXT        NOT NULL UNIQUE,
    name          TEXT        NOT NULL,
    contact       TEXT        NOT NULL DEFAULT '',
    phone         TEXT        NOT NULL DEFAULT '',
    channel       TEXT        NOT NULL DEFAULT 'retail', -- retail 零售 / restaurant 餐饮 / processing 加工 / other
    note          TEXT        NOT NULL DEFAULT '',
    created_by    BIGINT      REFERENCES users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    version       INTEGER     NOT NULL DEFAULT 1,
    deleted_at    TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_sales_customers_channel ON sales_customers (channel);

CREATE TABLE IF NOT EXISTS sales_orders (
    id                BIGSERIAL PRIMARY KEY,
    order_no          TEXT        NOT NULL UNIQUE,
    customer_id       BIGINT      NOT NULL REFERENCES sales_customers(id),
    variety_id        BIGINT      NOT NULL REFERENCES varieties(id),
    inventory_batch_id BIGINT     REFERENCES inventory_batches(id),
    quantity_kg       NUMERIC(12,2) NOT NULL,
    unit_price        NUMERIC(12,2) NOT NULL DEFAULT 0,
    amount            NUMERIC(14,2) NOT NULL DEFAULT 0,
    order_date        DATE        NOT NULL DEFAULT CURRENT_DATE,
    delivery_date     DATE,
    status            TEXT        NOT NULL DEFAULT 'draft', -- draft / confirmed / delivered / cancelled
    demand_id         BIGINT,     -- 确认时回写的 M1 需求记录 ID
    delivered_at      TIMESTAMPTZ,
    note              TEXT        NOT NULL DEFAULT '',
    created_by        BIGINT      REFERENCES users(id),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    version           INTEGER     NOT NULL DEFAULT 1,
    deleted_at        TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_sales_orders_status_date ON sales_orders (status, order_date);
CREATE INDEX IF NOT EXISTS idx_sales_orders_customer ON sales_orders (customer_id);

CREATE TABLE IF NOT EXISTS sales_deliveries (
    id           BIGSERIAL PRIMARY KEY,
    order_id     BIGINT      NOT NULL REFERENCES sales_orders(id),
    quantity_kg  NUMERIC(12,2) NOT NULL,
    delivered_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    driver       TEXT        NOT NULL DEFAULT '',
    note         TEXT        NOT NULL DEFAULT '',
    movement_id  BIGINT      REFERENCES inventory_movements(id),
    created_by   BIGINT      REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    version      INTEGER     NOT NULL DEFAULT 1,
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_sales_deliveries_order ON sales_deliveries (order_id);
