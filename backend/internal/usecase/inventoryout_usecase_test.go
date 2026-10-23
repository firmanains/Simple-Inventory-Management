package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

type fakeInventoryOutRepo struct {
	createErr error

	getByIDResult *domain.InventoryOut
	getByIDErr    error

	listResult []domain.InventoryOut
	listTotal  int
	listErr    error

	lockForUpdateResult *domain.InventoryOut
	lockForUpdateErr    error

	updateErr   error
	updateCalls int

	deleteErr   error
	deleteCalls int

	markPostedCalls    int
	markCancelledCalls int
}

func (f *fakeInventoryOutRepo) Create(ctx context.Context, out *domain.InventoryOut) error {
	if f.createErr != nil {
		return f.createErr
	}
	out.ID = uuid.New()
	out.Status = domain.DocumentStatusDraft
	return nil
}

func (f *fakeInventoryOutRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	return f.getByIDResult, nil
}

func (f *fakeInventoryOutRepo) List(ctx context.Context, filter domain.DocumentFilter) ([]domain.InventoryOut, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.listResult, f.listTotal, nil
}

func (f *fakeInventoryOutRepo) Update(ctx context.Context, out *domain.InventoryOut) error {
	f.updateCalls++
	return f.updateErr
}

func (f *fakeInventoryOutRepo) Delete(ctx context.Context, id uuid.UUID) error {
	f.deleteCalls++
	return f.deleteErr
}

func (f *fakeInventoryOutRepo) LockForUpdate(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	if f.lockForUpdateErr != nil {
		return nil, f.lockForUpdateErr
	}
	return f.lockForUpdateResult, nil
}

func (f *fakeInventoryOutRepo) MarkPosted(ctx context.Context, id uuid.UUID, postedAt time.Time) error {
	f.markPostedCalls++
	return nil
}

func (f *fakeInventoryOutRepo) MarkCancelled(ctx context.Context, id uuid.UUID, cancelledAt time.Time) error {
	f.markCancelledCalls++
	return nil
}

func TestInventoryOutUsecase_Create(t *testing.T) {
	uc := NewInventoryOutUsecase(&fakeInventoryOutRepo{}, nil, nil, &fakeTxManager{})

	out := &domain.InventoryOut{ReferenceNumber: "REF-1", WarehouseID: uuid.New(), DocDate: time.Now()}
	got, err := uc.Create(context.Background(), out)
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if got.ID == uuid.Nil {
		t.Fatal("expected ID to be populated")
	}
	if got.Status != domain.DocumentStatusDraft {
		t.Fatalf("expected draft status, got %s", got.Status)
	}
}

func TestInventoryOutUsecase_Create_DuplicateReference(t *testing.T) {
	uc := NewInventoryOutUsecase(&fakeInventoryOutRepo{createErr: domain.ErrDuplicateReference}, nil, nil, &fakeTxManager{})

	_, err := uc.Create(context.Background(), &domain.InventoryOut{})
	if !errors.Is(err, domain.ErrDuplicateReference) {
		t.Fatalf("expected ErrDuplicateReference, got %v", err)
	}
}

func TestInventoryOutUsecase_Get(t *testing.T) {
	want := &domain.InventoryOut{ID: uuid.New(), ReferenceNumber: "REF-1"}
	uc := NewInventoryOutUsecase(&fakeInventoryOutRepo{getByIDResult: want}, nil, nil, &fakeTxManager{})

	got, err := uc.Get(context.Background(), want.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != want.ID {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestInventoryOutUsecase_Get_NotFound(t *testing.T) {
	uc := NewInventoryOutUsecase(&fakeInventoryOutRepo{getByIDErr: domain.ErrNotFound}, nil, nil, &fakeTxManager{})

	_, err := uc.Get(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryOutUsecase_List(t *testing.T) {
	want := []domain.InventoryOut{{ID: uuid.New(), ReferenceNumber: "REF-1"}}
	uc := NewInventoryOutUsecase(&fakeInventoryOutRepo{listResult: want, listTotal: 1}, nil, nil, &fakeTxManager{})

	got, total, err := uc.List(context.Background(), domain.DocumentFilter{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 || len(got) != 1 || got[0].ID != want[0].ID {
		t.Fatalf("unexpected result: got=%+v total=%d", got, total)
	}
}

func TestInventoryOutUsecase_Update_Success(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	repo := &fakeInventoryOutRepo{lockForUpdateResult: existing}
	uc := NewInventoryOutUsecase(repo, nil, nil, &fakeTxManager{})

	newWarehouse := uuid.New()
	lines := []domain.InventoryOutLine{{ItemID: uuid.New(), Quantity: 5}}
	got, err := uc.Update(context.Background(), existing.ID, "REF-2", newWarehouse, time.Now(), nil, lines)
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if got.ReferenceNumber != "REF-2" || got.WarehouseID != newWarehouse {
		t.Fatalf("unexpected result: %+v", got)
	}
	if repo.updateCalls != 1 {
		t.Fatalf("expected repo.Update to be called once, got %d", repo.updateCalls)
	}
}

func TestInventoryOutUsecase_Update_RejectsNonDraft(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	repo := &fakeInventoryOutRepo{lockForUpdateResult: existing}
	uc := NewInventoryOutUsecase(repo, nil, nil, &fakeTxManager{})

	_, err := uc.Update(context.Background(), existing.ID, "REF-2", uuid.New(), time.Now(), nil, nil)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if repo.updateCalls != 0 {
		t.Fatal("expected repo.Update not to be called for non-draft document")
	}
}

func TestInventoryOutUsecase_Update_NotFound(t *testing.T) {
	repo := &fakeInventoryOutRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryOutUsecase(repo, nil, nil, &fakeTxManager{})

	_, err := uc.Update(context.Background(), uuid.New(), "REF-2", uuid.New(), time.Now(), nil, nil)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryOutUsecase_Delete_Success(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	repo := &fakeInventoryOutRepo{lockForUpdateResult: existing}
	uc := NewInventoryOutUsecase(repo, nil, nil, &fakeTxManager{})

	if err := uc.Delete(context.Background(), existing.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if repo.deleteCalls != 1 {
		t.Fatalf("expected repo.Delete to be called once, got %d", repo.deleteCalls)
	}
}

func TestInventoryOutUsecase_Delete_RejectsNonDraft(t *testing.T) {
	existing := &domain.InventoryOut{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	repo := &fakeInventoryOutRepo{lockForUpdateResult: existing}
	uc := NewInventoryOutUsecase(repo, nil, nil, &fakeTxManager{})

	err := uc.Delete(context.Background(), existing.ID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if repo.deleteCalls != 0 {
		t.Fatal("expected repo.Delete not to be called for non-draft document")
	}
}

func TestInventoryOutUsecase_Delete_NotFound(t *testing.T) {
	repo := &fakeInventoryOutRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryOutUsecase(repo, nil, nil, &fakeTxManager{})

	err := uc.Delete(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

// TestInventoryOutUsecase_GetLineAllocations covers the joined view backing
// the Out detail endpoint's FIFO evidence (PRD.md §7 decision, 2026-07-13):
// allocations joined with their origin batch's cost/date.
func TestInventoryOutUsecase_GetLineAllocations(t *testing.T) {
	lineID := uuid.New()
	batchID := uuid.New()
	receivedAt := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	releasedAt := time.Now()

	tests := []struct {
		name           string
		allocationRepo *fakeStockAllocationRepo
		batchRepo      *fakeStockBatchRepo
		lineIDs        []uuid.UUID
		want           []LineAllocation
	}{
		{
			name:           "no allocations returns nil",
			allocationRepo: &fakeStockAllocationRepo{},
			batchRepo:      &fakeStockBatchRepo{},
			lineIDs:        []uuid.UUID{lineID},
			want:           nil,
		},
		{
			name: "joins allocation with origin batch cost and date",
			allocationRepo: &fakeStockAllocationRepo{listByLineIDsResult: []domain.StockAllocation{
				{InventoryOutLineID: lineID, StockBatchID: batchID, Quantity: 50},
			}},
			batchRepo: &fakeStockBatchRepo{getByIDsResult: []domain.StockBatch{
				{ID: batchID, ReceivedAt: receivedAt, UnitCost: 10},
			}},
			lineIDs: []uuid.UUID{lineID},
			want: []LineAllocation{
				{InventoryOutLineID: lineID, StockBatchID: batchID, Quantity: 50, UnitCost: 10, ReceivedAt: receivedAt},
			},
		},
		{
			name: "carries released_at through for cancelled documents",
			allocationRepo: &fakeStockAllocationRepo{listByLineIDsResult: []domain.StockAllocation{
				{InventoryOutLineID: lineID, StockBatchID: batchID, Quantity: 50, ReleasedAt: &releasedAt},
			}},
			batchRepo: &fakeStockBatchRepo{getByIDsResult: []domain.StockBatch{
				{ID: batchID, ReceivedAt: receivedAt, UnitCost: 10},
			}},
			lineIDs: []uuid.UUID{lineID},
			want: []LineAllocation{
				{InventoryOutLineID: lineID, StockBatchID: batchID, Quantity: 50, UnitCost: 10, ReceivedAt: receivedAt, ReleasedAt: &releasedAt},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			uc := NewInventoryOutUsecase(&fakeInventoryOutRepo{}, tt.allocationRepo, tt.batchRepo, &fakeTxManager{})

			got, err := uc.GetLineAllocations(context.Background(), tt.lineIDs)
			if err != nil {
				t.Fatalf("GetLineAllocations: %v", err)
			}
			if len(got) != len(tt.want) {
				t.Fatalf("expected %d allocations, got %d: %+v", len(tt.want), len(got), got)
			}
			for i := range tt.want {
				if got[i] != tt.want[i] {
					t.Fatalf("allocation %d: expected %+v, got %+v", i, tt.want[i], got[i])
				}
			}
		})
	}
}
