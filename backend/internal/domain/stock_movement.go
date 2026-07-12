package domain

import (
	"time"

	"github.com/google/uuid"
)

type StockMovementType string

const (
	StockMovementTypeIn          StockMovementType = "IN"
	StockMovementTypeOut         StockMovementType = "OUT"
	StockMovementTypeReversalIn  StockMovementType = "REVERSAL_IN"
	StockMovementTypeReversalOut StockMovementType = "REVERSAL_OUT"
)

type StockReferenceType string

const (
	StockReferenceTypeInventoryIn  StockReferenceType = "inventory_in"
	StockReferenceTypeInventoryOut StockReferenceType = "inventory_out"
)

// StockMovement is an append-only ledger row — never updated or deleted. A
// cancel always inserts a new REVERSAL_* row instead (PRD.md §4.10). A post
// that touches N batches produces N rows, one per batch, not one combined row.
type StockMovement struct {
	ID            uuid.UUID
	ItemID        uuid.UUID
	WarehouseID   uuid.UUID
	Type          StockMovementType
	Quantity      int
	ReferenceType StockReferenceType
	ReferenceID   uuid.UUID
	StockBatchID  *uuid.UUID
	CreatedAt     time.Time
}
