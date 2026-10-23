package postgres

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

func TestWarehouseRepository_CreateAndList(t *testing.T) {
	db := newTestDB(t)
	repo := NewWarehouseRepository(db)
	ctx := context.Background()

	w := &domain.Warehouse{Code: "WH-" + uniqueSuffix(), Name: "Main Warehouse"}
	if err := repo.Create(ctx, w); err != nil {
		t.Fatalf("Create: %v", err)
	}
	if w.ID == uuid.Nil {
		t.Fatal("expected ID to be populated after Create")
	}

	list, err := repo.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}

	found := false
	for _, item := range list {
		if item.ID == w.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected created warehouse to appear in List")
	}
}

func TestWarehouseRepository_Create_DuplicateCode(t *testing.T) {
	db := newTestDB(t)
	repo := NewWarehouseRepository(db)
	ctx := context.Background()

	code := "WH-" + uniqueSuffix()
	first := &domain.Warehouse{Code: code, Name: "First"}
	if err := repo.Create(ctx, first); err != nil {
		t.Fatalf("Create first: %v", err)
	}

	second := &domain.Warehouse{Code: code, Name: "Second"}
	err := repo.Create(ctx, second)
	if !errors.Is(err, domain.ErrDuplicateReference) {
		t.Fatalf("expected ErrDuplicateReference, got %v", err)
	}
}
