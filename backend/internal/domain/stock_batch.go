package domain

import (
	"time"

	"github.com/google/uuid"
)

// StockBatch is the FIFO consumption unit, born when an InventoryIn line is
// posted (PRD.md §4.7). On cancel of its parent document it is deactivated,
// never deleted — it stays queryable for audit but drops out of FIFO.
type StockBatch struct {
	ID             uuid.UUID
	ItemID         uuid.UUID
	WarehouseID    uuid.UUID
	SourceInLineID uuid.UUID
	InitialQty     int
	RemainingQty   int
	UnitCost       float64
	ReceivedAt     time.Time
	IsActive       bool
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      *time.Time
}
