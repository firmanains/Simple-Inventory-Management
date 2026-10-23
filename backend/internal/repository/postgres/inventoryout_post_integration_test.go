package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
	"inventory/backend/internal/usecase"
)

func TestInventoryOutPostUsecase_PostFlow_FIFOBasicAllocation(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	inA := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 50, UnitCost: 10}}}
	if err := NewInventoryInRepository(db).Create(ctx, inA); err != nil {
		t.Fatalf("create in A: %v", err)
	}
	if _, err := inUC.Post(ctx, inA.ID); err != nil {
		t.Fatalf("post in A: %v", err)
	}
	inB := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 6, 10, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 30, UnitCost: 11}}}
	if err := NewInventoryInRepository(db).Create(ctx, inB); err != nil {
		t.Fatalf("create in B: %v", err)
	}
	if _, err := inUC.Post(ctx, inB.ID); err != nil {
		t.Fatalf("post in B: %v", err)
	}

	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 60}}}
	if err := NewInventoryOutRepository(db).Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}

	broadcaster := &countingBroadcaster{}
	outUC := usecase.NewInventoryOutPostUsecase(
		NewInventoryOutRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), broadcaster,
	)

	result, err := outUC.Post(ctx, out.ID)
	if err != nil {
		t.Fatalf("Post: %v", err)
	}
	if result.Status != domain.DocumentStatusPosted {
		t.Fatalf("expected status posted, got %s", result.Status)
	}

	batchRepo := NewStockBatchRepository(db)
	batches, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockFIFOBatches: %v", err)
	}
	if len(batches) != 1 || batches[0].RemainingQty != 20 {
		t.Fatalf("expected only batch B left with remaining 20, got %+v", batches)
	}

	balanceRepo := NewStockBalanceRepository(db)
	bal, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil || bal.Qty != 20 {
		t.Fatalf("expected balance 80-60=20, got %+v err=%v", bal, err)
	}

	allocRepo := NewStockAllocationRepository(db)
	allocs, err := allocRepo.ListUnreleasedByInventoryOutLineIDs(ctx, []uuid.UUID{out.Lines[0].ID})
	if err != nil {
		t.Fatalf("ListUnreleasedByInventoryOutLineIDs: %v", err)
	}
	if len(allocs) != 2 {
		t.Fatalf("expected 2 allocations (one per batch touched), got %+v", allocs)
	}
	var total int
	for _, a := range allocs {
		total += a.Quantity
	}
	if total != 60 {
		t.Fatalf("expected allocations to sum to 60, got %d", total)
	}

	movementRepo := NewStockMovementRepository(db)
	movements, total2, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 10)
	if err != nil {
		t.Fatalf("ListByItemWarehouse: %v", err)
	}
	outMovements := 0
	for _, m := range movements {
		if m.Type == domain.StockMovementTypeOut {
			outMovements++
		}
	}
	if outMovements != 2 {
		t.Fatalf("expected 2 OUT movements among %d total, got %d", total2, outMovements)
	}
}

func TestInventoryOutPostUsecase_PostFlow_WarehouseScopingExcludesOlderBatchInOtherWarehouse(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	whA := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	whB := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	// Warehouse A: large, old batch. Warehouse B: small, newer batch.
	inA := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: whA.ID, DocDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 100, UnitCost: 10}}}
	if err := NewInventoryInRepository(db).Create(ctx, inA); err != nil {
		t.Fatalf("create in A: %v", err)
	}
	if _, err := inUC.Post(ctx, inA.ID); err != nil {
		t.Fatalf("post in A: %v", err)
	}
	inB := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: whB.ID, DocDate: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 10, UnitCost: 11}}}
	if err := NewInventoryInRepository(db).Create(ctx, inB); err != nil {
		t.Fatalf("create in B: %v", err)
	}
	if _, err := inUC.Post(ctx, inB.ID); err != nil {
		t.Fatalf("post in B: %v", err)
	}

	// Request more than warehouse B alone has, even though warehouse A
	// (with an older batch) has plenty — must still be rejected.
	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: whB.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 15}}}
	if err := NewInventoryOutRepository(db).Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}

	outUC := usecase.NewInventoryOutPostUsecase(
		NewInventoryOutRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), &countingBroadcaster{},
	)

	_, err := outUC.Post(ctx, out.ID)
	var insufficientErr *domain.ErrInsufficientStock
	if !errors.As(err, &insufficientErr) {
		t.Fatalf("expected ErrInsufficientStock (warehouse A must not be touched), got %v", err)
	}
	if insufficientErr.Available != 10 || insufficientErr.Requested != 15 {
		t.Fatalf("expected available=10 (warehouse B only) requested=15, got %+v", insufficientErr)
	}

	batchRepo := NewStockBatchRepository(db)
	batchesA, err := batchRepo.LockFIFOBatches(ctx, item.ID, whA.ID)
	if err != nil || len(batchesA) != 1 || batchesA[0].RemainingQty != 100 {
		t.Fatalf("expected warehouse A batch untouched at 100, got %+v err=%v", batchesA, err)
	}
}

func TestInventoryOutPostUsecase_PostFlow_InsufficientStockNoSideEffects(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	in := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 10, UnitCost: 5}}}
	if err := NewInventoryInRepository(db).Create(ctx, in); err != nil {
		t.Fatalf("create in: %v", err)
	}
	if _, err := inUC.Post(ctx, in.ID); err != nil {
		t.Fatalf("post in: %v", err)
	}

	movementRepo := NewStockMovementRepository(db)
	_, beforeTotal, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse before: %v", err)
	}

	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 50}}}
	if err := NewInventoryOutRepository(db).Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}

	outUC := usecase.NewInventoryOutPostUsecase(
		NewInventoryOutRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	_, err = outUC.Post(ctx, out.ID)
	var insufficientErr *domain.ErrInsufficientStock
	if !errors.As(err, &insufficientErr) {
		t.Fatalf("expected ErrInsufficientStock, got %v", err)
	}
	if insufficientErr.Available != 10 || insufficientErr.Requested != 50 {
		t.Fatalf("expected available=10 requested=50, got %+v", insufficientErr)
	}

	_, afterTotal, err := movementRepo.ListByItemWarehouse(ctx, item.ID, w.ID, 1, 100)
	if err != nil {
		t.Fatalf("ListByItemWarehouse after: %v", err)
	}
	if afterTotal != beforeTotal {
		t.Fatalf("expected movement count unchanged (before=%d after=%d)", beforeTotal, afterTotal)
	}

	balanceRepo := NewStockBalanceRepository(db)
	bal, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil || bal.Qty != 10 {
		t.Fatalf("expected balance unchanged at 10, got %+v err=%v", bal, err)
	}
}

func TestInventoryOutPostUsecase_PostFlow_PartialBatchOrderingAcrossTwoOutDocs(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	inA := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 50, UnitCost: 10}}}
	if err := NewInventoryInRepository(db).Create(ctx, inA); err != nil {
		t.Fatalf("create in A: %v", err)
	}
	if _, err := inUC.Post(ctx, inA.ID); err != nil {
		t.Fatalf("post in A: %v", err)
	}
	inB := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 30, UnitCost: 11}}}
	if err := NewInventoryInRepository(db).Create(ctx, inB); err != nil {
		t.Fatalf("create in B: %v", err)
	}
	if _, err := inUC.Post(ctx, inB.ID); err != nil {
		t.Fatalf("post in B: %v", err)
	}

	outUC := usecase.NewInventoryOutPostUsecase(
		NewInventoryOutRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), &countingBroadcaster{},
	)

	out1 := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 20}}}
	if err := NewInventoryOutRepository(db).Create(ctx, out1); err != nil {
		t.Fatalf("create out1: %v", err)
	}
	if _, err := outUC.Post(ctx, out1.ID); err != nil {
		t.Fatalf("post out1: %v", err)
	}

	batchRepo := NewStockBatchRepository(db)
	afterOut1, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil || len(afterOut1) != 2 || afterOut1[0].RemainingQty != 30 || afterOut1[1].RemainingQty != 30 {
		t.Fatalf("expected batch A partially consumed to 30 remaining, batch B untouched at 30, got %+v err=%v", afterOut1, err)
	}

	out2 := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 40}}}
	if err := NewInventoryOutRepository(db).Create(ctx, out2); err != nil {
		t.Fatalf("create out2: %v", err)
	}
	if _, err := outUC.Post(ctx, out2.ID); err != nil {
		t.Fatalf("post out2: %v", err)
	}

	afterOut2, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockFIFOBatches: %v", err)
	}
	// batch A's remaining 30 must be drained first, then 10 taken from batch
	// B (30 -> 20) — proving partial-batch ordering across two Out docs.
	if len(afterOut2) != 1 || afterOut2[0].RemainingQty != 20 {
		t.Fatalf("expected only batch B left with remaining 20, got %+v", afterOut2)
	}
}

func TestInventoryOutPostUsecase_PostFlow_ConcurrentPostsDoNotOversell(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	in := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 50, UnitCost: 10}}}
	if err := NewInventoryInRepository(db).Create(ctx, in); err != nil {
		t.Fatalf("create in: %v", err)
	}
	if _, err := inUC.Post(ctx, in.ID); err != nil {
		t.Fatalf("post in: %v", err)
	}

	outUC := usecase.NewInventoryOutPostUsecase(
		NewInventoryOutRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), &countingBroadcaster{},
	)

	out1 := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 30}}}
	out2 := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 30}}}
	for _, o := range []*domain.InventoryOut{out1, out2} {
		if err := NewInventoryOutRepository(db).Create(ctx, o); err != nil {
			t.Fatalf("create out: %v", err)
		}
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	docs := []*domain.InventoryOut{out1, out2}
	for i := range 2 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := outUC.Post(ctx, docs[i].ID)
			errs[i] = err
		}(i)
	}
	wg.Wait()

	successes, rejections := 0, 0
	for _, err := range errs {
		var insufficientErr *domain.ErrInsufficientStock
		switch {
		case err == nil:
			successes++
		case errors.As(err, &insufficientErr):
			rejections++
		default:
			t.Fatalf("unexpected error from concurrent out post: %v", err)
		}
	}
	if successes != 1 || rejections != 1 {
		t.Fatalf("expected exactly 1 success and 1 insufficient-stock rejection (no oversell of 50 units by two 30-unit requests), got successes=%d rejections=%d", successes, rejections)
	}

	balanceRepo := NewStockBalanceRepository(db)
	bal, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil || bal.Qty != 20 {
		t.Fatalf("expected balance 50-30=20 (only one Out succeeded), got %+v err=%v", bal, err)
	}

	batchRepo := NewStockBatchRepository(db)
	batches, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockFIFOBatches: %v", err)
	}
	var remainingSum int
	for _, b := range batches {
		remainingSum += b.RemainingQty
	}
	if remainingSum != bal.Qty {
		t.Fatalf("expected stock_balances.qty (%d) == SUM(remaining_qty) (%d)", bal.Qty, remainingSum)
	}
}

// TestInventoryOutPostUsecase_PostFlow_DoublePostSameDocumentConcurrencyLocksCorrectly
// mirrors TestInventoryInPostUsecase_PostFlow_DoublePostConcurrencyLocksCorrectly
// but for the *same* Out document (PRD.md §10: "Double-post ... dokumen
// yang sama -> tepat satu sukses, lainnya 422"). The existing
// ConcurrentPostsDoNotOversell test above only covers two *different*
// Out documents racing for the same batch — that proves no oversell, not
// that posting one document twice is rejected.
func TestInventoryOutPostUsecase_PostFlow_DoublePostSameDocumentConcurrencyLocksCorrectly(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inUC := usecase.NewInventoryInPostUsecase(
		NewInventoryInRepository(db), NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	in := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 50, UnitCost: 10}}}
	if err := NewInventoryInRepository(db).Create(ctx, in); err != nil {
		t.Fatalf("create in: %v", err)
	}
	if _, err := inUC.Post(ctx, in.ID); err != nil {
		t.Fatalf("post in: %v", err)
	}

	outRepo := NewInventoryOutRepository(db)
	outUC := usecase.NewInventoryOutPostUsecase(
		outRepo, NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 10}}}
	if err := outRepo.Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 2)
	for i := range 2 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := outUC.Post(ctx, out.ID)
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
	if err != nil || bal.Qty != 40 {
		t.Fatalf("expected balance 50-10=40 (posted exactly once), got %+v err=%v", bal, err)
	}

	allocRepo := NewStockAllocationRepository(db)
	allocs, err := allocRepo.ListUnreleasedByInventoryOutLineIDs(ctx, []uuid.UUID{out.Lines[0].ID})
	if err != nil {
		t.Fatalf("ListUnreleasedByInventoryOutLineIDs: %v", err)
	}
	if len(allocs) != 1 {
		t.Fatalf("expected exactly 1 allocation (no double-post), got %d", len(allocs))
	}
}

func TestInventoryOutPostUsecase_PostFlow_ConcurrentInAndOutKeepBalanceConsistent(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))

	inRepo := NewInventoryInRepository(db)
	inUC := usecase.NewInventoryInPostUsecase(
		inRepo, NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	seedIn := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 20, UnitCost: 10}}}
	if err := inRepo.Create(ctx, seedIn); err != nil {
		t.Fatalf("create seed in: %v", err)
	}
	if _, err := inUC.Post(ctx, seedIn.ID); err != nil {
		t.Fatalf("post seed in: %v", err)
	}

	extraIn := &domain.InventoryIn{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryInLine{{ItemID: item.ID, Quantity: 15, UnitCost: 10}}}
	if err := inRepo.Create(ctx, extraIn); err != nil {
		t.Fatalf("create extra in: %v", err)
	}

	outRepo := NewInventoryOutRepository(db)
	outUC := usecase.NewInventoryOutPostUsecase(
		outRepo, NewStockBatchRepository(db), NewStockBalanceRepository(db), NewStockMovementRepository(db), NewStockAllocationRepository(db), NewTxManager(db), &countingBroadcaster{},
	)
	out := &domain.InventoryOut{ReferenceNumber: "REF-" + uniqueSuffix(), WarehouseID: w.ID, DocDate: time.Now(), Lines: []domain.InventoryOutLine{{ItemID: item.ID, Quantity: 10}}}
	if err := outRepo.Create(ctx, out); err != nil {
		t.Fatalf("create out: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		if _, err := inUC.Post(ctx, extraIn.ID); err != nil {
			t.Errorf("post extra in: %v", err)
		}
	}()
	go func() {
		defer wg.Done()
		if _, err := outUC.Post(ctx, out.ID); err != nil {
			t.Errorf("post out: %v", err)
		}
	}()
	wg.Wait()

	balanceRepo := NewStockBalanceRepository(db)
	bal, err := balanceRepo.LockForUpdate(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockForUpdate: %v", err)
	}
	if bal.Qty != 25 {
		t.Fatalf("expected balance 20+15-10=25, got %d", bal.Qty)
	}

	batchRepo := NewStockBatchRepository(db)
	batches, err := batchRepo.LockFIFOBatches(ctx, item.ID, w.ID)
	if err != nil {
		t.Fatalf("LockFIFOBatches: %v", err)
	}
	var remainingSum int
	for _, b := range batches {
		remainingSum += b.RemainingQty
	}
	if remainingSum != bal.Qty {
		t.Fatalf("expected stock_balances.qty (%d) == SUM(remaining_qty) (%d), no lost update", bal.Qty, remainingSum)
	}
}
