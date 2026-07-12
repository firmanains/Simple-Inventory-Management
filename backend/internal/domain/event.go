package domain

import (
	"time"

	"github.com/google/uuid"
)

// StockUpdatedEvent is broadcast to realtime clients after a post/cancel
// commits successfully — never from inside the transaction (PRD.md §3
// decision #7). It carries what /stock needs to update and flash the
// affected row without a refetch. Qty is the current balance after the
// operation, not a delta. SKU/WarehouseCode are deliberately absent here —
// the usecases that populate this event only hold IDs, so the delivery/ws
// layer resolves those two fields itself before marshaling the wire
// payload (PRD.md §6.6).
type StockUpdatedEvent struct {
	ItemID          uuid.UUID
	WarehouseID     uuid.UUID
	Qty             int
	ChangeType      StockMovementType
	ChangeQuantity  int
	ReferenceType   StockReferenceType
	ReferenceID     uuid.UUID
	ReferenceNumber string
	OccurredAt      time.Time
}
