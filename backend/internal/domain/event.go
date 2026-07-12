package domain

import (
	"time"

	"github.com/google/uuid"
)

// StockUpdatedEvent is broadcast to realtime clients after a post/cancel
// commits successfully — never from inside the transaction (PRD.md §3
// decision #7). It carries what /stock needs to update and flash the
// affected row without a refetch.
type StockUpdatedEvent struct {
	ItemID      uuid.UUID
	WarehouseID uuid.UUID
	Qty         int
	OccurredAt  time.Time
}
