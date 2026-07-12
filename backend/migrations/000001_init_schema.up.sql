CREATE TYPE doc_status AS ENUM ('draft', 'posted', 'cancelled');
CREATE TYPE stock_movement_type AS ENUM ('IN', 'OUT', 'REVERSAL_IN', 'REVERSAL_OUT');
CREATE TYPE stock_reference_type AS ENUM ('inventory_in', 'inventory_out');

CREATE TABLE warehouses (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    code        TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ
);

CREATE TABLE items (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sku         TEXT NOT NULL UNIQUE,
    name        TEXT NOT NULL,
    unit        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at  TIMESTAMPTZ
);

CREATE TABLE inventory_ins (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reference_number  TEXT NOT NULL,
    warehouse_id      UUID NOT NULL REFERENCES warehouses(id),
    doc_date          DATE NOT NULL,
    status            doc_status NOT NULL DEFAULT 'draft',
    note              TEXT,
    posted_at         TIMESTAMPTZ,
    cancelled_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at        TIMESTAMPTZ
);

-- Scoped to non-deleted rows: soft delete is a storage/audit detail, not a
-- promise that a draft's reference_number stays reserved forever.
CREATE UNIQUE INDEX idx_inventory_ins_reference_number ON inventory_ins(reference_number)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_inventory_ins_filters ON inventory_ins(warehouse_id, status, doc_date)
    WHERE deleted_at IS NULL;

CREATE TABLE inventory_in_lines (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inventory_in_id  UUID NOT NULL REFERENCES inventory_ins(id),
    item_id          UUID NOT NULL REFERENCES items(id),
    quantity         INTEGER NOT NULL CHECK (quantity > 0),
    unit_cost        NUMERIC(12,2) NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at       TIMESTAMPTZ
);

CREATE INDEX idx_inventory_in_lines_inventory_in_id ON inventory_in_lines(inventory_in_id);

CREATE TABLE inventory_outs (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    reference_number  TEXT NOT NULL,
    warehouse_id      UUID NOT NULL REFERENCES warehouses(id),
    doc_date          DATE NOT NULL,
    status            doc_status NOT NULL DEFAULT 'draft',
    note              TEXT,
    posted_at         TIMESTAMPTZ,
    cancelled_at      TIMESTAMPTZ,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at        TIMESTAMPTZ
);

CREATE UNIQUE INDEX idx_inventory_outs_reference_number ON inventory_outs(reference_number)
    WHERE deleted_at IS NULL;
CREATE INDEX idx_inventory_outs_filters ON inventory_outs(warehouse_id, status, doc_date)
    WHERE deleted_at IS NULL;

CREATE TABLE inventory_out_lines (
    id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inventory_out_id  UUID NOT NULL REFERENCES inventory_outs(id),
    item_id           UUID NOT NULL REFERENCES items(id),
    quantity          INTEGER NOT NULL CHECK (quantity > 0),
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at        TIMESTAMPTZ
);

CREATE INDEX idx_inventory_out_lines_inventory_out_id ON inventory_out_lines(inventory_out_id);

CREATE TABLE stock_batches (
    id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_id            UUID NOT NULL REFERENCES items(id),
    warehouse_id       UUID NOT NULL REFERENCES warehouses(id),
    source_in_line_id  UUID NOT NULL REFERENCES inventory_in_lines(id),
    initial_qty        INTEGER NOT NULL CHECK (initial_qty > 0),
    remaining_qty      INTEGER NOT NULL CHECK (remaining_qty >= 0),
    unit_cost          NUMERIC(12,2) NOT NULL,
    received_at        TIMESTAMPTZ NOT NULL,
    is_active          BOOLEAN NOT NULL DEFAULT true,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at         TIMESTAMPTZ
);

-- Serves the FIFO consumption query scoped per (item, warehouse): oldest
-- active batch with remaining stock first, id as deterministic tie-break.
CREATE INDEX idx_stock_batches_fifo ON stock_batches(item_id, warehouse_id, received_at, id)
    WHERE remaining_qty > 0 AND is_active;

CREATE INDEX idx_stock_batches_source_in_line_id ON stock_batches(source_in_line_id);

CREATE TABLE stock_allocations (
    id                     UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    inventory_out_line_id  UUID NOT NULL REFERENCES inventory_out_lines(id),
    stock_batch_id         UUID NOT NULL REFERENCES stock_batches(id),
    quantity               INTEGER NOT NULL CHECK (quantity > 0),
    released_at            TIMESTAMPTZ,
    created_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at             TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at             TIMESTAMPTZ
);

CREATE INDEX idx_stock_allocations_inventory_out_line_id ON stock_allocations(inventory_out_line_id);
CREATE INDEX idx_stock_allocations_stock_batch_id ON stock_allocations(stock_batch_id);

CREATE TABLE stock_balances (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_id       UUID NOT NULL REFERENCES items(id),
    warehouse_id  UUID NOT NULL REFERENCES warehouses(id),
    qty           INTEGER NOT NULL DEFAULT 0 CHECK (qty >= 0),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    deleted_at    TIMESTAMPTZ,
    UNIQUE (item_id, warehouse_id)
);

CREATE TABLE stock_movements (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    item_id         UUID NOT NULL REFERENCES items(id),
    warehouse_id    UUID NOT NULL REFERENCES warehouses(id),
    type            stock_movement_type NOT NULL,
    quantity        INTEGER NOT NULL CHECK (quantity > 0),
    reference_type  stock_reference_type NOT NULL,
    reference_id    UUID NOT NULL,
    stock_batch_id  UUID REFERENCES stock_batches(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_stock_movements_item_warehouse ON stock_movements(item_id, warehouse_id, created_at);
CREATE INDEX idx_stock_movements_reference ON stock_movements(reference_type, reference_id);

-- Defense-in-depth: stock_movements is an append-only ledger. Cancellation
-- always inserts a reversal row, never mutates history, so UPDATE/DELETE
-- must fail even if application discipline is bypassed (raw SQL, other clients).
CREATE FUNCTION prevent_stock_movements_mutation() RETURNS TRIGGER AS $$
BEGIN
    RAISE EXCEPTION 'stock_movements is append-only: % not allowed', TG_OP;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER trg_stock_movements_append_only
    BEFORE UPDATE OR DELETE ON stock_movements
    FOR EACH ROW EXECUTE FUNCTION prevent_stock_movements_mutation();
