-- 0007_inventory.sql：M6 库存与采购（P1）。
-- 1) inventory_batches：库存批次，统一表达农产品批次与农资批次；来源区分 harvest/purchase。
-- 2) inventory_movements：出入库流水，类型 in/out/loss/adjust；损耗流水驱动 M5 损耗率。
-- 设计约束：采收/销售/加工统一从此出入库，避免多套库存。

CREATE TABLE IF NOT EXISTS inventory_batches (
    id           BIGSERIAL PRIMARY KEY,
    batch_code   TEXT        NOT NULL UNIQUE,
    kind         TEXT        NOT NULL DEFAULT 'produce', -- produce 农产品 / input 农资
    variety_id   BIGINT      REFERENCES varieties(id),
    name         TEXT        NOT NULL DEFAULT '',
    source       TEXT        NOT NULL DEFAULT 'purchase', -- harvest 采收入库 / purchase 采购
    unit         TEXT        NOT NULL DEFAULT 'kg',
    note         TEXT        NOT NULL DEFAULT '',
    created_by   BIGINT      REFERENCES users(id),
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    version      INTEGER     NOT NULL DEFAULT 1,
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_inv_batches_kind ON inventory_batches (kind);

CREATE TABLE IF NOT EXISTS inventory_movements (
    id           BIGSERIAL PRIMARY KEY,
    batch_id     BIGINT      NOT NULL REFERENCES inventory_batches(id),
    movement_type TEXT       NOT NULL, -- in 入库 / out 出库 / loss 损耗 / adjust 盘点调整
    quantity     NUMERIC(12,2) NOT NULL,
    happened_at  DATE        NOT NULL DEFAULT CURRENT_DATE,
    ref_type     TEXT        NOT NULL DEFAULT '', -- harvest/sale/processing/manual 等来源单据
    ref_id       BIGINT,
    operator_id  BIGINT      REFERENCES users(id),
    note         TEXT        NOT NULL DEFAULT '',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    version      INTEGER     NOT NULL DEFAULT 1,
    deleted_at   TIMESTAMPTZ
);
CREATE INDEX IF NOT EXISTS idx_inv_movements_batch ON inventory_movements (batch_id);
CREATE INDEX IF NOT EXISTS idx_inv_movements_type_date ON inventory_movements (movement_type, happened_at);
