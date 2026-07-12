package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"yubiteck/backend/internal/domain"
)

func createTestWarehouse(t *testing.T, ctx context.Context, repo *WarehouseRepository) domain.Warehouse {
	t.Helper()
	w := &domain.Warehouse{Code: "WH-" + uniqueSuffix(), Name: "Test Warehouse"}
	if err := repo.Create(ctx, w); err != nil {
		t.Fatalf("create warehouse: %v", err)
	}
	return *w
}

func createTestItem(t *testing.T, ctx context.Context, repo *ItemRepository) domain.Item {
	t.Helper()
	i := &domain.Item{SKU: "SKU-" + uniqueSuffix(), Name: "Test Item", Unit: "pcs"}
	if err := repo.Create(ctx, i); err != nil {
		t.Fatalf("create item: %v", err)
	}
	return *i
}

func newTestInventoryIn(warehouseID uuid.UUID, itemID uuid.UUID, refNumber string, docDate time.Time) *domain.InventoryIn {
	return &domain.InventoryIn{
		ReferenceNumber: refNumber,
		WarehouseID:     warehouseID,
		DocDate:         docDate,
		Lines: []domain.InventoryInLine{
			{ItemID: itemID, Quantity: 10, UnitCost: 100.50},
		},
	}
}

func TestInventoryInRepository_CreateAndGetByID(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	i := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewInventoryInRepository(db)

	doc := newTestInventoryIn(w.ID, i.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := repo.Create(ctx, doc); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if doc.ID == uuid.Nil {
		t.Fatal("expected ID to be populated")
	}
	if doc.Status != domain.DocumentStatusDraft {
		t.Fatalf("expected status draft, got %s", doc.Status)
	}
	if len(doc.Lines) != 1 || doc.Lines[0].ID == uuid.Nil {
		t.Fatalf("expected line to be populated, got %+v", doc.Lines)
	}

	fetched, err := repo.GetByID(ctx, doc.ID)
	if err != nil {
		t.Fatalf("GetByID: %v", err)
	}
	if fetched.ReferenceNumber != doc.ReferenceNumber {
		t.Fatalf("expected reference_number %s, got %s", doc.ReferenceNumber, fetched.ReferenceNumber)
	}
	if len(fetched.Lines) != 1 || fetched.Lines[0].ItemID != i.ID || fetched.Lines[0].Quantity != 10 {
		t.Fatalf("expected 1 line matching created line, got %+v", fetched.Lines)
	}
}

func TestInventoryInRepository_Create_DuplicateReference(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	i := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewInventoryInRepository(db)

	ref := "REF-" + uniqueSuffix()
	first := newTestInventoryIn(w.ID, i.ID, ref, time.Now())
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("Create first: %v", err)
	}

	second := newTestInventoryIn(w.ID, i.ID, ref, time.Now())
	err := repo.Create(ctx, second)
	if !errors.Is(err, domain.ErrDuplicateReference) {
		t.Fatalf("expected ErrDuplicateReference, got %v", err)
	}
}

func TestInventoryInRepository_GetByID_NotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewInventoryInRepository(db)

	_, err := repo.GetByID(ctx, uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryInRepository_List_FilterAndPagination(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	whA := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	whB := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewInventoryInRepository(db)

	docA1 := newTestInventoryIn(whA.ID, item.ID, "REF-"+uniqueSuffix(), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	docA2 := newTestInventoryIn(whA.ID, item.ID, "REF-"+uniqueSuffix(), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	docB1 := newTestInventoryIn(whB.ID, item.ID, "REF-"+uniqueSuffix(), time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	for _, d := range []*domain.InventoryIn{docA1, docA2, docB1} {
		if err := repo.Create(ctx, d); err != nil {
			t.Fatalf("Create: %v", err)
		}
	}
	if err := repo.MarkPosted(ctx, docA2.ID, time.Now()); err != nil {
		t.Fatalf("MarkPosted: %v", err)
	}

	// filter: warehouse_id alone
	docs, total, err := repo.List(ctx, domain.DocumentFilter{WarehouseID: &whA.ID, Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List by warehouse: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected 2 docs in warehouse A, got %d", total)
	}
	if len(docs) != 2 {
		t.Fatalf("expected 2 docs returned, got %d", len(docs))
	}
	// newest first
	if docs[0].ID != docA2.ID || docs[1].ID != docA1.ID {
		t.Fatalf("expected newest-first order [A2, A1], got [%v, %v]", docs[0].ID, docs[1].ID)
	}

	// filter: status alone
	posted := domain.DocumentStatusPosted
	docs, total, err = repo.List(ctx, domain.DocumentFilter{Status: &posted, Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List by status: %v", err)
	}
	found := false
	for _, d := range docs {
		if d.ID == docA2.ID {
			found = true
		}
		if d.Status != domain.DocumentStatusPosted {
			t.Fatalf("expected only posted docs, got status %s for doc %v", d.Status, d.ID)
		}
	}
	if !found || total < 1 {
		t.Fatal("expected posted doc A2 to appear in status filter")
	}

	// filter: date range
	dateFrom := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	dateTo := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	docs, total, err = repo.List(ctx, domain.DocumentFilter{
		WarehouseID: &whA.ID,
		DateFrom:    &dateFrom,
		DateTo:      &dateTo,
		Page:        1, PerPage: 20,
	})
	if err != nil {
		t.Fatalf("List by date range + warehouse (combination): %v", err)
	}
	if total != 1 || len(docs) != 1 || docs[0].ID != docA2.ID {
		t.Fatalf("expected combined filter to return only A2, got total=%d docs=%+v", total, docs)
	}

	// pagination shape: per_page=1 on unfiltered set spanning all 3+ docs created here
	docs, total, err = repo.List(ctx, domain.DocumentFilter{WarehouseID: &whA.ID, Page: 1, PerPage: 1})
	if err != nil {
		t.Fatalf("List paginated: %v", err)
	}
	if total != 2 {
		t.Fatalf("expected total to reflect full filtered count 2, got %d", total)
	}
	if len(docs) != 1 {
		t.Fatalf("expected page size 1, got %d", len(docs))
	}
}

func TestInventoryInRepository_Update_ReplacesLinesAndHeader(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item1 := createTestItem(t, ctx, NewItemRepository(db))
	item2 := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewInventoryInRepository(db)

	doc := newTestInventoryIn(w.ID, item1.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := repo.Create(ctx, doc); err != nil {
		t.Fatalf("Create: %v", err)
	}

	newRef := "REF-" + uniqueSuffix()
	doc.ReferenceNumber = newRef
	doc.Note = new("updated note")
	doc.Lines = []domain.InventoryInLine{
		{ItemID: item2.ID, Quantity: 5, UnitCost: 20},
		{ItemID: item2.ID, Quantity: 7, UnitCost: 21},
	}
	if err := repo.Update(ctx, doc); err != nil {
		t.Fatalf("Update: %v", err)
	}

	fetched, err := repo.GetByID(ctx, doc.ID)
	if err != nil {
		t.Fatalf("GetByID after update: %v", err)
	}
	if fetched.ReferenceNumber != newRef {
		t.Fatalf("expected reference_number %s, got %s", newRef, fetched.ReferenceNumber)
	}
	if len(fetched.Lines) != 2 {
		t.Fatalf("expected 2 lines after replace, got %d", len(fetched.Lines))
	}
	for _, l := range fetched.Lines {
		if l.ItemID != item2.ID {
			t.Fatalf("expected all lines to reference item2, got %+v", l)
		}
	}
}

func TestInventoryInRepository_Update_NotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewInventoryInRepository(db)

	doc := &domain.InventoryIn{
		ID:              uuid.New(),
		ReferenceNumber: "REF-" + uniqueSuffix(),
		WarehouseID:     uuid.New(),
		DocDate:         time.Now(),
	}
	err := repo.Update(ctx, doc)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryInRepository_Delete_SoftDelete(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewInventoryInRepository(db)

	doc := newTestInventoryIn(w.ID, item.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := repo.Create(ctx, doc); err != nil {
		t.Fatalf("Create: %v", err)
	}

	if err := repo.Delete(ctx, doc.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}

	if _, err := repo.GetByID(ctx, doc.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected soft-deleted doc to be ErrNotFound via GetByID, got %v", err)
	}

	docs, _, err := repo.List(ctx, domain.DocumentFilter{WarehouseID: &w.ID, Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, d := range docs {
		if d.ID == doc.ID {
			t.Fatal("expected soft-deleted doc to be excluded from List")
		}
	}

	var stillInDB int
	if err := db.QueryRowxContext(ctx, `SELECT COUNT(*) FROM inventory_ins WHERE id = $1`, doc.ID).Scan(&stillInDB); err != nil {
		t.Fatalf("count raw: %v", err)
	}
	if stillInDB != 1 {
		t.Fatal("expected soft-deleted row to still physically exist in DB")
	}
}

func TestInventoryInRepository_Delete_NotFound(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	repo := NewInventoryInRepository(db)

	err := repo.Delete(ctx, uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryInRepository_LockForUpdate(t *testing.T) {
	db := newTestDB(t)
	ctx := context.Background()
	w := createTestWarehouse(t, ctx, NewWarehouseRepository(db))
	item := createTestItem(t, ctx, NewItemRepository(db))
	repo := NewInventoryInRepository(db)

	doc := newTestInventoryIn(w.ID, item.ID, "REF-"+uniqueSuffix(), time.Now())
	if err := repo.Create(ctx, doc); err != nil {
		t.Fatalf("Create: %v", err)
	}

	locked, err := repo.LockForUpdate(ctx, doc.ID)
	if err != nil {
		t.Fatalf("LockForUpdate: %v", err)
	}
	if locked.Status != domain.DocumentStatusDraft {
		t.Fatalf("expected draft status, got %s", locked.Status)
	}

	if _, err := repo.LockForUpdate(ctx, uuid.New()); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for unknown id, got %v", err)
	}
}

