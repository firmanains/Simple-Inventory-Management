package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

// countingBroadcaster is a real.domain.Broadcaster used only in tests, so the
// full post flow can be exercised against a real Postgres without the WS hub
// that Phase 11 will add (PLAN.md Phase 6 note: "assert lewat fake/mock
// Broadcaster dulu, WS asli baru Phase 11").
type countingBroadcaster struct {
	mu     sync.Mutex
	events []domain.StockUpdatedEvent
}

func (b *countingBroadcaster) Broadcast(ctx context.Context, event domain.StockUpdatedEvent) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.events = append(b.events, event)
	return nil
}

func (b *countingBroadcaster) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.events)
}

func TestInventoryInPostUsecase_PostFlow_CreatesCorrectData(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item1 := createTestItem(t, ctx, NewItemRepository(db))
	item2 := createTestItem(t, ctx, NewItemRepository(db))

	doc := &domain.InventoryIn{
		ReferenceNumber: "REF-" + uniqueSuffix(),
		WarehouseID:     w.ID,
		DocDate:         time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
		Lines: []domain.InventoryInLine{
			{ItemID: item1.ID, Quantity: 10, UnitCost: 5},
			{ItemID: item2.ID, Quantity: 20, UnitCost: 3},
		},
	}
	if err := NewInventoryInRepository(db).Create(ctx, doc); err != nil {
		t.Fatalf("Create doc: %v", err)
	}

	broadcaster := &countingBroadcaster{}
	postUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db),
		NewStockBatchRepository(db),
		NewStockBalanceRepository(db),
		NewStockMovementRepository(db),
		NewTxManager(db),
		broadcaster,
	)

	result, err := postUC.Post(ctx, doc.ID)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.Status != domain.DocumentStatusPosted {
		t.Fatalf("expected status posted, got %s", result.Status)
	}

	balanceRepo := NewStockBalanceRepository(db)
	bal1, err := balanceRepo.LockForUpdate(ctx, item1.ID, w.ID)
	if err != nil || bal1.Qty != 10 {
		t.Fatalf("expected item1 balance 10, got %+v err=%v", bal1, err)
	}
	bal2, err := balanceRepo.LockForUpdate(ctx, item2.ID, w.ID)
	if err != nil || bal2.Qty != 20 {
		t.Fatalf("expected item2 balance 20, got %+v err=%v", bal2, err)
	}

	batchRepo := NewStockBatchRepository(db)
	batches1, err := batchRepo.LockFIFOBatches(ctx, item1.ID, w.ID)
	if err != nil || len(batches1) != 1 || batches1[0].RemainingQty != 10 || batches1[0].UnitCost != 5 {
		t.Fatalf("expected 1 batch qty 10 cost 5 for item1, got %+v err=%v", batches1, err)
	}

	movementRepo := NewStockMovementRepository(db)
	movements1, total1, err := movementRepo.ListByItemWarehouse(ctx, item1.ID, w.ID, 1, 10)
	if err != nil || total1 != 1 || len(movements1) != 1 || movements1[0].Type != domain.StockMovementTypeIn || movements1[0].Quantity != 10 {
		t.Fatalf("expected 1 IN movement qty 10 for item1, got %+v total=%d err=%v", movements1, total1, err)
	}

	if broadcaster.count() != 2 {
		t.Fatalf("expected 2 broadcast events (one per item), got %d", broadcaster.count())
	}
}

func TestInventoryInPostUsecase_PostFlow_DoublePostConcurrencyLocksCorrectly(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	doc := &domain.InventoryIn{
		ReferenceNumber: "REF-" + uniqueSuffix(),
		WarehouseID:     w.ID,
		DocDate:         time.Now(),
		Lines:           []domain.InventoryInLine{{ItemID: item.ID, Quantity: 10, UnitCost: 5}},
	}
	if err := NewInventoryInRepository(db).Create(ctx, doc); err != nil {
		t.Fatalf("Create doc: %v", err)
	}

	postUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db),
		NewStockBatchRepository(db),
		NewStockBalanceRepository(db),
		NewStockMovementRepository(db),
		NewTxManager(db),
		&countingBroadcaster{},
	)

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := postUC.Post(ctx, doc.ID)
			errs[i] = err
		}(i)
	}
	wg.Wait()

	successes, rejections := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, domain.ErrInvalidStatusTransition):
			rejections++
		default:
			t.Fatalf("unexpected error from concurrent post: %v", err)
		}
	}
	if successes != 1 || rejections != 1 {
		t.Fatalf("expected exactly 1 success and 1 rejection, got successes=%d rejections=%d", successes, rejections)
	}

	balanceRepo := NewStockBalanceRepository(db)
	bal, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil || bal.Qty != 10 {
		t.Fatalf("expected balance 10 (posted exactly once), got %+v err=%v", bal, err)
	}

	batchRepo := NewStockBatchRepository(db)
	batches, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil || len(batches) != 1 {
		t.Fatalf("expected exactly 1 batch (no double-post), got %+v err=%v", batches, err)
	}
}
