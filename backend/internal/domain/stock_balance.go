package domain

import (
	"time"

	"github.com/google/uuid"
)

// StockBalance is the denormalized qty per (item, warehouse). It also
// doubles as the lock gateway that serializes concurrent posts on the same
// (item, warehouse) pair — see PRD.md §6.3 for why this row must always be
// locked, even when the FIFO batch query returns zero rows.
type StockBalance struct {
	ID          uuid.UUID
	ItemID      uuid.UUID
	WarehouseID uuid.UUID
	Qty         int
	CreatedAt   time.Time
	UpdatedAt   time.Time
	DeletedAt   *time.Time
}
