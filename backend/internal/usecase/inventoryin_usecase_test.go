package usecase

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"inventory/backend/internal/domain"
)

type fakeTxManager struct{}

func (f *fakeTxManager) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	return fn(ctx)
}

type fakeInventoryInRepo struct {
	createErr error

	getByIDResult *domain.InventoryIn
	getByIDErr    error

	listResult []domain.InventoryIn
	listTotal  int
	listErr    error

	lockForUpdateResult *domain.InventoryIn
	lockForUpdateErr    error

	updateErr   error
	updateCalls int

	deleteErr   error
	deleteCalls int

	markPostedCalls    int
	markCancelledCalls int
}

func (f *fakeInventoryInRepo) Create(ctx context.Context, in *domain.InventoryIn) error {
	if f.createErr != nil {
		return f.createErr
	}
	in.ID = uuid.New()
	in.Status = domain.DocumentStatusDraft
	return nil
}

func (f *fakeInventoryInRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.InventoryIn, error) {
	if f.getByIDErr != nil {
		return nil, f.getByIDErr
	}
	return f.getByIDResult, nil
}

func (f *fakeInventoryInRepo) List(ctx context.Context, filter domain.DocumentFilter) ([]domain.InventoryIn, int, error) {
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	return f.listResult, f.listTotal, nil
}

func (f *fakeInventoryInRepo) Update(ctx context.Context, in *domain.InventoryIn) error {
	f.updateCalls++
	return f.updateErr
}

func (f *fakeInventoryInRepo) Delete(ctx context.Context, id uuid.UUID) error {
	f.deleteCalls++
	return f.deleteErr
}

func (f *fakeInventoryInRepo) LockForUpdate(ctx context.Context, id uuid.UUID) (*domain.InventoryIn, error) {
	if f.lockForUpdateErr != nil {
		return nil, f.lockForUpdateErr
	}
	return f.lockForUpdateResult, nil
}

func (f *fakeInventoryInRepo) MarkPosted(ctx context.Context, id uuid.UUID, postedAt time.Time) error {
	f.markPostedCalls++
	return nil
}

func (f *fakeInventoryInRepo) MarkCancelled(ctx context.Context, id uuid.UUID, cancelledAt time.Time) error {
	f.markCancelledCalls++
	return nil
}

func TestInventoryInUsecase_Create(t *testing.T) {
	uc := NewInventoryInUsecase(&fakeInventoryInRepo{}, &fakeTxManager{})

	in := &domain.InventoryIn{ReferenceNumber: "REF-1", WarehouseID: uuid.New(), DocDate: time.Now()}
	got, err := uc.Create(context.Background(), in)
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

func TestInventoryInUsecase_Create_DuplicateReference(t *testing.T) {
	uc := NewInventoryInUsecase(&fakeInventoryInRepo{createErr: domain.ErrDuplicateReference}, &fakeTxManager{})

	_, err := uc.Create(context.Background(), &domain.InventoryIn{})
	if !errors.Is(err, domain.ErrDuplicateReference) {
		t.Fatalf("expected ErrDuplicateReference, got %v", err)
	}
}

func TestInventoryInUsecase_Get(t *testing.T) {
	want := &domain.InventoryIn{ID: uuid.New(), ReferenceNumber: "REF-1"}
	uc := NewInventoryInUsecase(&fakeInventoryInRepo{getByIDResult: want}, &fakeTxManager{})

	got, err := uc.Get(context.Background(), want.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.ID != want.ID {
		t.Fatalf("unexpected result: %+v", got)
	}
}

func TestInventoryInUsecase_Get_NotFound(t *testing.T) {
	uc := NewInventoryInUsecase(&fakeInventoryInRepo{getByIDErr: domain.ErrNotFound}, &fakeTxManager{})

	_, err := uc.Get(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryInUsecase_List(t *testing.T) {
	want := []domain.InventoryIn{{ID: uuid.New(), ReferenceNumber: "REF-1"}}
	uc := NewInventoryInUsecase(&fakeInventoryInRepo{listResult: want, listTotal: 1}, &fakeTxManager{})

	got, total, err := uc.List(context.Background(), domain.DocumentFilter{Page: 1, PerPage: 20})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if total != 1 || len(got) != 1 || got[0].ID != want[0].ID {
		t.Fatalf("unexpected result: got=%+v total=%d", got, total)
	}
}

func TestInventoryInUsecase_Update_Success(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	repo := &fakeInventoryInRepo{lockForUpdateResult: existing}
	uc := NewInventoryInUsecase(repo, &fakeTxManager{})

	newWarehouse := uuid.New()
	lines := []domain.InventoryInLine{{ItemID: uuid.New(), Quantity: 5, UnitCost: 10}}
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

func TestInventoryInUsecase_Update_RejectsNonDraft(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	repo := &fakeInventoryInRepo{lockForUpdateResult: existing}
	uc := NewInventoryInUsecase(repo, &fakeTxManager{})

	_, err := uc.Update(context.Background(), existing.ID, "REF-2", uuid.New(), time.Now(), nil, nil)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if repo.updateCalls != 0 {
		t.Fatal("expected repo.Update not to be called for non-draft document")
	}
}

func TestInventoryInUsecase_Update_NotFound(t *testing.T) {
	repo := &fakeInventoryInRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryInUsecase(repo, &fakeTxManager{})

	_, err := uc.Update(context.Background(), uuid.New(), "REF-2", uuid.New(), time.Now(), nil, nil)
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}

func TestInventoryInUsecase_Delete_Success(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusDraft}
	repo := &fakeInventoryInRepo{lockForUpdateResult: existing}
	uc := NewInventoryInUsecase(repo, &fakeTxManager{})

	if err := uc.Delete(context.Background(), existing.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if repo.deleteCalls != 1 {
		t.Fatalf("expected repo.Delete to be called once, got %d", repo.deleteCalls)
	}
}

func TestInventoryInUsecase_Delete_RejectsNonDraft(t *testing.T) {
	existing := &domain.InventoryIn{ID: uuid.New(), Status: domain.DocumentStatusPosted}
	repo := &fakeInventoryInRepo{lockForUpdateResult: existing}
	uc := NewInventoryInUsecase(repo, &fakeTxManager{})

	err := uc.Delete(context.Background(), existing.ID)
	if !errors.Is(err, domain.ErrInvalidStatusTransition) {
		t.Fatalf("expected ErrInvalidStatusTransition, got %v", err)
	}
	if repo.deleteCalls != 0 {
		t.Fatal("expected repo.Delete not to be called for non-draft document")
	}
}

func TestInventoryInUsecase_Delete_NotFound(t *testing.T) {
	repo := &fakeInventoryInRepo{lockForUpdateErr: domain.ErrNotFound}
	uc := NewInventoryInUsecase(repo, &fakeTxManager{})

	err := uc.Delete(context.Background(), uuid.New())
	if !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expected ErrNotFound, got %v", err)
	}
}
