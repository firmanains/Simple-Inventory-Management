package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestItemRepository_CreateAndList(t *testing.T) {
	db := newTestDB(t)
	repo := NewItemRepository(db)
	ctx := context.Background()

	i := &domain.Item{SKU: "SKU-" + uniqueSuffix(), Name: "Widget", Unit: "pcs"}
	if err := repo.Create(ctx, i); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if i.ID == uuid.Nil {
		t.Fatal("expected ID to be populated after Create")
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	found := false
	for _, item := range list {
		if item.ID == i.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected created item to appear in List")
	}
}

func TestItemRepository_Create_DuplicateSKU(t *testing.T) {
	db := newTestDB(t)
	repo := NewItemRepository(db)
	ctx := context.Background()

	sku := "SKU-" + uniqueSuffix()
	first := &domain.Item{SKU: sku, Name: "First", Unit: "pcs"}
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("Create first: %v", err)
	}

	second := &domain.Item{SKU: sku, Name: "Second", Unit: "pcs"}
	err := repo.Create(ctx, second)
	if !errors.Is(err, domain.ErrDuplicateReference) {
		t.Fatalf("expected ErrDuplicateReference, got %v", err)
	}
}
