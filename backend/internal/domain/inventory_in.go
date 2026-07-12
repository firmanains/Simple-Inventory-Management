package domain

import (
	"time"

	"github.com/google/uuid"
)

type DocumentStatus string

const (
	DocumentStatusDraft     DocumentStatus = "draft"
	DocumentStatusPosted    DocumentStatus = "posted"
	DocumentStatusCancelled DocumentStatus = "cancelled"
)

// InventoryIn is a document recording goods received into a warehouse. Its
// stock effect (birth of a StockBatch per line) only happens on post, not on
// create (PRD.md §6.1).
type InventoryIn struct {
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
	Lines           []InventoryInLine
}

type InventoryInLine struct {
	ID            uuid.UUID
	InventoryInID uuid.UUID
	ItemID        uuid.UUID
	Quantity      int
	UnitCost      float64
	CreatedAt     time.Time
	UpdatedAt     time.Time
	DeletedAt     *time.Time
}
