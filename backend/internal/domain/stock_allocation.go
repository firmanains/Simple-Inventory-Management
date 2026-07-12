package domain

import (
	"time"

	"github.com/google/uuid"
)

// StockAllocation records how much of a StockBatch an InventoryOutLine
// consumed, so cancelling the Out can release qty back to the exact batch
// it came from (PRD.md §6.5) instead of re-running FIFO.
type StockAllocation struct {
	ID                 uuid.UUID
	InventoryOutLineID uuid.UUID
	StockBatchID       uuid.UUID
	Quantity           int
	ReleasedAt         *time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	DeletedAt          *time.Time
}
