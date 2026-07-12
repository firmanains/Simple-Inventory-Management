package domain

import (
	"time"

	"github.com/google/uuid"
)

// InventoryOut is a document recording goods issued from a warehouse. Stock
// is allocated via FIFO, scoped to the document's warehouse, only on post
// (PRD.md §6.2).
type InventoryOut struct {
	ID              uuid.UUID
	ReferenceNumber string
	WarehouseID     uuid.UUID
	DocDate         time.Time
	Status          DocumentStatus
	Note            *string
	PostedAt        *time.Time
	CancelledAt     *time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	DeletedAt       *time.Time
	Lines           []InventoryOutLine
}

type InventoryOutLine struct {
	ID             uuid.UUID
	InventoryOutID uuid.UUID
	ItemID         uuid.UUID
	Quantity       int
	CreatedAt      time.Time
	UpdatedAt      time.Time
	DeletedAt      *time.Time
}
