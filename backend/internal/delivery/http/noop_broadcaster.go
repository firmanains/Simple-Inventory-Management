package http

import (
	"context"
	"log/slog"

	"yubiteck/backend/internal/domain"
)

// noopBroadcaster is a placeholder domain.Broadcaster: it just logs. It lets
// post/cancel usecases be wired end-to-end before the real WS hub lands in
// Phase 11 (PLAN.md), and gets replaced by it then.
type noopBroadcaster struct{}

func (noopBroadcaster) Broadcast(ctx context.Context, event domain.StockUpdatedEvent) error {
	slog.InfoContext(ctx, "stock updated", "item_id", event.ItemID, "warehouse_id", event.WarehouseID, "qty", event.Qty)
	return nil
}
