package domain

import (
	"context"
	"time"

	"github.com/google/uuid"
)

// DocumentFilter is the shared filter/pagination input for InventoryIn and
// InventoryOut list queries (PRD.md §7).
type DocumentFilter struct {
	Status      *DocumentStatus
	WarehouseID *uuid.UUID
	DateFrom    *time.Time
	DateTo      *time.Time
	Page        int
	PerPage     int
}

type WarehouseRepository interface {
	Create(ctx context.Context, w *Warehouse) error
	List(ctx context.Context) ([]Warehouse, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Warehouse, error)
}

type ItemRepository interface {
	Create(ctx context.Context, i *Item) error
	List(ctx context.Context) ([]Item, error)
	GetByID(ctx context.Context, id uuid.UUID) (*Item, error)
}

type InventoryInRepository interface {
	Create(ctx context.Context, in *InventoryIn) error
	GetByID(ctx context.Context, id uuid.UUID) (*InventoryIn, error)
	List(ctx context.Context, filter DocumentFilter) ([]InventoryIn, int, error)
	Update(ctx context.Context, in *InventoryIn) error
	Delete(ctx context.Context, id uuid.UUID) error
	// LockForUpdate selects the document FOR UPDATE within the caller's
	// transaction, so status can be checked and transitioned atomically
	// (PRD.md §6.1, §6.4).
	LockForUpdate(ctx context.Context, id uuid.UUID) (*InventoryIn, error)
	MarkPosted(ctx context.Context, id uuid.UUID, postedAt time.Time) error
	MarkCancelled(ctx context.Context, id uuid.UUID, cancelledAt time.Time) error
}

type InventoryOutRepository interface {
	Create(ctx context.Context, out *InventoryOut) error
	GetByID(ctx context.Context, id uuid.UUID) (*InventoryOut, error)
	List(ctx context.Context, filter DocumentFilter) ([]InventoryOut, int, error)
	Update(ctx context.Context, out *InventoryOut) error
	Delete(ctx context.Context, id uuid.UUID) error
	LockForUpdate(ctx context.Context, id uuid.UUID) (*InventoryOut, error)
	MarkPosted(ctx context.Context, id uuid.UUID, postedAt time.Time) error
	MarkCancelled(ctx context.Context, id uuid.UUID, cancelledAt time.Time) error
}

type StockBatchRepository interface {
	Create(ctx context.Context, batch *StockBatch) error
	// LockFIFOBatches selects active batches with remaining stock for
	// (itemID, warehouseID) FOR UPDATE, ordered oldest-first with id as a
	// deterministic tie-break (PRD.md §6.2).
	LockFIFOBatches(ctx context.Context, itemID, warehouseID uuid.UUID) ([]StockBatch, error)
	// LockBySourceInLineIDs selects FOR UPDATE all batches born from the
	// given InventoryIn lines — used by cancel-In to check and deactivate
	// every batch belonging to the document (PRD.md §6.4).
	LockBySourceInLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]StockBatch, error)
	// LockByIDs selects FOR UPDATE the batches an Out's allocations point
	// back to — used by cancel-Out to restore qty to the exact origin batch
	// (PRD.md §6.5).
	LockByIDs(ctx context.Context, ids []uuid.UUID) ([]StockBatch, error)
	UpdateRemainingQty(ctx context.Context, id uuid.UUID, remainingQty int) error
	Deactivate(ctx context.Context, id uuid.UUID) error
	// GetByIDs is a non-locking read used by the Inventory Out detail
	// endpoint to display which batch each allocation came from (PRD.md §8).
	GetByIDs(ctx context.Context, ids []uuid.UUID) ([]StockBatch, error)
}

type StockAllocationRepository interface {
	Create(ctx context.Context, alloc *StockAllocation) error
	ListUnreleasedByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]StockAllocation, error)
	// ListByInventoryOutLineIDs returns every allocation (released or not)
	// for display on the Out detail page (PRD.md §8) — unlike
	// ListUnreleasedByInventoryOutLineIDs, this is not filtered for cancel
	// logic, so a cancelled document still shows its historical FIFO split.
	ListByInventoryOutLineIDs(ctx context.Context, lineIDs []uuid.UUID) ([]StockAllocation, error)
	Release(ctx context.Context, id uuid.UUID, releasedAt time.Time) error
}

type StockMovementRepository interface {
	// Create is the only write method — stock_movements is append-only,
	// there is deliberately no Update or Delete (PRD.md §4.10).
	Create(ctx context.Context, movement *StockMovement) error
	ListByItemWarehouse(ctx context.Context, itemID, warehouseID uuid.UUID, page, perPage int) ([]StockMovement, int, error)
	ListByItemID(ctx context.Context, itemID uuid.UUID, page, perPage int) ([]StockMovement, int, error)
}

type StockBalanceRepository interface {
	// EnsureExists upserts a zero-qty row via ON CONFLICT DO NOTHING so the
	// row is guaranteed to exist before LockForUpdate is called — the lock
	// only holds rows that are found (PRD.md §6.3).
	EnsureExists(ctx context.Context, itemID, warehouseID uuid.UUID) error
	LockForUpdate(ctx context.Context, itemID, warehouseID uuid.UUID) (*StockBalance, error)
	// AdjustQty applies delta (positive or negative) to qty.
	AdjustQty(ctx context.Context, itemID, warehouseID uuid.UUID, delta int) error
	GetByItemID(ctx context.Context, itemID uuid.UUID) ([]StockBalance, error)
	GetByWarehouseID(ctx context.Context, warehouseID uuid.UUID, page, perPage int) ([]StockBalance, int, error)
}

// TxManager runs fn within a single database transaction. Repository calls
// made with the ctx passed into fn participate in that transaction — the
// concrete implementation carries the tx via ctx so usecases never see a
// *sqlx.Tx directly (PLAN.md Dependency Rule).
type TxManager interface {
	WithTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// Broadcaster publishes a StockUpdatedEvent to realtime clients. Callers
// must only invoke it after the originating transaction has committed
// (PRD.md §3 decision #7).
type Broadcaster interface {
	Broadcast(ctx context.Context, event StockUpdatedEvent) error
}
