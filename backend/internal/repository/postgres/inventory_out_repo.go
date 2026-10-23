package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"

	"inventory/backend/internal/domain"
)

type InventoryOutRepository struct {
	db *sqlx.DB
}

func NewInventoryOutRepository(db *sqlx.DB) *InventoryOutRepository {
	return &InventoryOutRepository{db: db}
}

func (r *InventoryOutRepository) Create(ctx context.Context, out *domain.InventoryOut) error {
	return runInOwnTx(ctx, r.db, func(q querier) error {
		const headerQuery = `
			INSERT INTO inventory_outs (reference_number, warehouse_id, doc_date, note)
			VALUES ($1, $2, $3, $4)
			RETURNING id, status, created_at, updated_at`

		var status string
		err := q.QueryRowxContext(ctx, headerQuery, out.ReferenceNumber, out.WarehouseID, out.DocDate, out.Note).
			Scan(&out.ID, &status, &out.CreatedAt, &out.UpdatedAt)
		if isUniqueViolation(err) {
			return domain.ErrDuplicateReference
		}
		if err != nil {
			return err
		}
		out.Status = domain.DocumentStatus(status)

		const lineQuery = `
			INSERT INTO inventory_out_lines (inventory_out_id, item_id, quantity)
			VALUES ($1, $2, $3)
			RETURNING id, created_at, updated_at`

		for i := range out.Lines {
			line := &out.Lines[i]
			line.InventoryOutID = out.ID
			if err := q.QueryRowxContext(ctx, lineQuery, out.ID, line.ItemID, line.Quantity).
				Scan(&line.ID, &line.CreatedAt, &line.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *InventoryOutRepository) GetByID(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	q := dbFromCtx(ctx, r.db)

	const headerQuery = `
		SELECT id, reference_number, warehouse_id, doc_date, status, note, posted_at, cancelled_at, created_at, updated_at, deleted_at
		FROM inventory_outs
		WHERE id = $1 AND deleted_at IS NULL`

	var header inventoryOutModel
	if err := q.GetContext(ctx, &header, headerQuery, id); err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	const linesQuery = `
		SELECT id, inventory_out_id, item_id, quantity, created_at, updated_at, deleted_at
		FROM inventory_out_lines
		WHERE inventory_out_id = $1 AND deleted_at IS NULL
		ORDER BY created_at ASC`

	var lineModels []inventoryOutLineModel
	if err := q.SelectContext(ctx, &lineModels, linesQuery, id); err != nil {
		return nil, err
	}

	out := header.toDomain()
	out.Lines = make([]domain.InventoryOutLine, len(lineModels))
	for i, m := range lineModels {
		out.Lines[i] = m.toDomain()
	}
	return &out, nil
}

func (r *InventoryOutRepository) List(ctx context.Context, filter domain.DocumentFilter) ([]domain.InventoryOut, int, error) {
	q := dbFromCtx(ctx, r.db)

	where := []string{"deleted_at IS NULL"}
	var args []any
	argN := 1

	if filter.Status != nil {
		where = append(where, fmt.Sprintf("status = $%d", argN))
		args = append(args, string(*filter.Status))
		argN++
	}
	if filter.WarehouseID != nil {
		where = append(where, fmt.Sprintf("warehouse_id = $%d", argN))
		args = append(args, *filter.WarehouseID)
		argN++
	}
	if filter.DateFrom != nil {
		where = append(where, fmt.Sprintf("doc_date >= $%d", argN))
		args = append(args, *filter.DateFrom)
		argN++
	}
	if filter.DateTo != nil {
		where = append(where, fmt.Sprintf("doc_date <= $%d", argN))
		args = append(args, *filter.DateTo)
		argN++
	}

	whereClause := strings.Join(where, " AND ")

	var total int
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM inventory_outs WHERE %s", whereClause)
	if err := q.QueryRowxContext(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	listQuery := fmt.Sprintf(`
		SELECT id, reference_number, warehouse_id, doc_date, status, note, posted_at, cancelled_at, created_at, updated_at, deleted_at
		FROM inventory_outs
		WHERE %s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d`, whereClause, argN, argN+1)

	listArgs := append(append([]any{}, args...), filter.PerPage, (filter.Page-1)*filter.PerPage)

	var models []inventoryOutModel
	if err := q.SelectContext(ctx, &models, listQuery, listArgs...); err != nil {
		return nil, 0, err
	}

	docs := make([]domain.InventoryOut, len(models))
	for i, m := range models {
		docs[i] = m.toDomain()
	}
	return docs, total, nil
}

func (r *InventoryOutRepository) Update(ctx context.Context, out *domain.InventoryOut) error {
	return runInOwnTx(ctx, r.db, func(q querier) error {
		const headerQuery = `
			UPDATE inventory_outs
			SET reference_number = $2, warehouse_id = $3, doc_date = $4, note = $5, updated_at = now()
			WHERE id = $1 AND deleted_at IS NULL
			RETURNING updated_at`

		err := q.QueryRowxContext(ctx, headerQuery, out.ID, out.ReferenceNumber, out.WarehouseID, out.DocDate, out.Note).
			Scan(&out.UpdatedAt)
		if isUniqueViolation(err) {
			return domain.ErrDuplicateReference
		}
		if err == sql.ErrNoRows {
			return domain.ErrNotFound
		}
		if err != nil {
			return err
		}

		if _, err := q.ExecContext(ctx, `DELETE FROM inventory_out_lines WHERE inventory_out_id = $1`, out.ID); err != nil {
			return err
		}

		const lineQuery = `
			INSERT INTO inventory_out_lines (inventory_out_id, item_id, quantity)
			VALUES ($1, $2, $3)
			RETURNING id, created_at, updated_at`

		for i := range out.Lines {
			line := &out.Lines[i]
			line.InventoryOutID = out.ID
			if err := q.QueryRowxContext(ctx, lineQuery, out.ID, line.ItemID, line.Quantity).
				Scan(&line.ID, &line.CreatedAt, &line.UpdatedAt); err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *InventoryOutRepository) Delete(ctx context.Context, id uuid.UUID) error {
	q := dbFromCtx(ctx, r.db)

	const query = `
		UPDATE inventory_outs
		SET deleted_at = now(), updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL`

	res, err := q.ExecContext(ctx, query, id)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return domain.ErrNotFound
	}
	return nil
}

func (r *InventoryOutRepository) LockForUpdate(ctx context.Context, id uuid.UUID) (*domain.InventoryOut, error) {
	q := dbFromCtx(ctx, r.db)

	const query = `
		SELECT id, reference_number, warehouse_id, doc_date, status, note, posted_at, cancelled_at, created_at, updated_at, deleted_at
		FROM inventory_outs
		WHERE id = $1 AND deleted_at IS NULL
		FOR UPDATE`

	var header inventoryOutModel
	if err := q.GetContext(ctx, &header, query, id); err != nil {
		if err == sql.ErrNoRows {
			return nil, domain.ErrNotFound
		}
		return nil, err
	}

	out := header.toDomain()
	return &out, nil
}

func (r *InventoryOutRepository) MarkPosted(ctx context.Context, id uuid.UUID, postedAt time.Time) error {
	q := dbFromCtx(ctx, r.db)
	const query = `UPDATE inventory_outs SET status = 'posted', posted_at = $2, updated_at = now() WHERE id = $1`
	_, err := q.ExecContext(ctx, query, id, postedAt)
	return err
}

func (r *InventoryOutRepository) MarkCancelled(ctx context.Context, id uuid.UUID, cancelledAt time.Time) error {
	q := dbFromCtx(ctx, r.db)
	const query = `UPDATE inventory_outs SET status = 'cancelled', cancelled_at = $2, updated_at = now() WHERE id = $1`
	_, err := q.ExecContext(ctx, query, id, cancelledAt)
	return err
}
