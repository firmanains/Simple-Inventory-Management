package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

type fakeWarehouseRepo struct {
	createErr  error
	listErr    error
	listResult []domain.Warehouse

	warehousesByID map[uuid.UUID]domain.Warehouse
	getByIDErr     error
}

func (f *fakeWarehouseRepo) Create(ctx context.Context, w *domain.Warehouse) error {
	if f.createErr != nil {
		return f.createErr
	}
	w.ID = uuid.New()
	return nil
}

func (f *fakeWarehouseRepo) List(ctx context.Context) ([]domain.Warehouse, error) {
	if f.listErr != nil {
		return nil, f.listErr
	}
	return f.listResult, nil
}

func (f *fakeWarehouseRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Warehouse, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	if w, ok := f.warehousesByID[id]; ok {
		return &w, nil
	}
	return nil, domain.ErrNotFound
}

func TestWarehouseUsecase_Create(t *testing.T) {
	uc := NewWarehouseUsecase(&fakeWarehouseRepo{})

	w, err := uc.Create(context.Background(), "WH-1", "Main")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if w.ID == uuid.Nil {
		t.Fatal("expected ID to be populated")
	}
	if w.Code != "WH-1" || w.Name != "Main" {
		t.Fatalf("unexpected warehouse: %+v", w)
	}
}

func TestWarehouseUsecase_Create_DuplicateCode(t *testing.T) {
	uc := NewWarehouseUsecase(&fakeWarehouseRepo{createErr: domain.ErrDuplicateReference})

	_, err := uc.Create(context.Background(), "WH-1", "Main")
	if !errors.Is(err, domain.ErrDuplicateReference) {
		t.Fatalf("expected ErrDuplicateReference, got %v", err)
	}
}

func TestWarehouseUsecase_List(t *testing.T) {
	want := []domain.Warehouse{{ID: uuid.New(), Code: "WH-1", Name: "Main"}}
	uc := NewWarehouseUsecase(&fakeWarehouseRepo{listResult: want})

	got, err := uc.List(context.Background())
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 1 || got[0].ID != want[0].ID {
		t.Fatalf("unexpected result: %+v", got)
	}
}
