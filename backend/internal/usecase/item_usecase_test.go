package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

type fakeItemRepo struct {
	createErr  error
	listErr    error
	listResult []domain.Item

	itemsByID  map[uuid.UUID]domain.Item
	getByIDErr error
}

func (f *fakeItemRepo) Create(ctx context.Context, i *domain.Item) error {
	if f.createErr != nil {
		return f.createErr
	}
	i.ID = uuid.New()
	return nil
}

func (f *fakeItemRepo) List(ctx context.Context) ([]domain.Item, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listResult, nil
}

func (f *fakeItemRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Item, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	if item, ok := f.itemsByID[id]; ok {
		return &item, nil
	}
	return nil, domain.ErrNotFound
}

func TestItemUsecase_Create(t *testing.T) {
	uc := NewItemUsecase(&fakeItemRepo{})

	i, err := uc.Create(context.Background(), "SKU-1", "Widget", "pcs")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if i.ID == uuid.Nil {
		t.Fatal("expected ID to be populated")
	}
	if i.SKU != "SKU-1" || i.Name != "Widget" || i.Unit != "pcs" {
		t.Fatalf("unexpected item: %+v", i)
	}
}

func TestItemUsecase_Create_DuplicateSKU(t *testing.T) {
	uc := NewItemUsecase(&fakeItemRepo{createErr: domain.ErrDuplicateReference})

	_, err := uc.Create(context.Background(), "SKU-1", "Widget", "pcs")
	if !errors.Is(err, domain.ErrDuplicateReference) {
		t.Fatalf("expected ErrDuplicateReference, got %v", err)
	}
}

func TestItemUsecase_List(t *testing.T) {
	want := []domain.Item{{ID: uuid.New(), SKU: "SKU-1", Name: "Widget", Unit: "pcs"}}
	uc := NewItemUsecase(&fakeItemRepo{listResult: want})

	got, err := uc.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].ID != want[0].ID {
		t.Fatalf("unexpected result: %+v", got)
	}
}
