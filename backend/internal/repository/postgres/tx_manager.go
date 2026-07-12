package postgres

import (
	"context"
	"database/sql"

	"github.com/jmoiron/sqlx"
)

type txCtxKey struct{}

// querier is the subset of *sqlx.DB and *sqlx.Tx that repository methods
// need, so the same SQL runs whether or not it's participating in a
// TxManager-managed transaction.
type querier interface {
	QueryRowxContext(ctx context.Context, query string, args ...any) *sqlx.Row
	SelectContext(ctx context.Context, dest any, query string, args ...any) error
	GetContext(ctx context.Context, dest any, query string, args ...any) error
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// TxManager implements domain.TxManager: it runs fn inside a single Postgres
// transaction, stashing the tx on ctx so repository calls made with that ctx
// participate in it instead of opening their own (PLAN.md Dependency Rule —
// usecases never see a *sqlx.Tx directly).
type TxManager struct {
	db *sqlx.DB
}

func NewTxManager(db *sqlx.DB) *TxManager {
	return &TxManager{db: db}
}

func (m *TxManager) WithTx(ctx context.Context, fn func(ctx context.Context) error) error {
	tx, err := m.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}

	if err := fn(context.WithValue(ctx, txCtxKey{}, tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// dbFromCtx returns the transaction stashed on ctx by TxManager.WithTx, or
// db itself if the call isn't participating in one.
func dbFromCtx(ctx context.Context, db *sqlx.DB) querier {
	if tx, ok := ctx.Value(txCtxKey{}).(*sqlx.Tx); ok {
		return tx
	}
	return db
}

// runInOwnTx runs fn in a new transaction, unless ctx already carries one
// from an outer TxManager.WithTx — Postgres has no nested transactions, so
// in that case fn just joins the existing one and lets the outer caller
// commit/rollback.
func runInOwnTx(ctx context.Context, db *sqlx.DB, fn func(q querier) error) error {
	if tx, ok := ctx.Value(txCtxKey{}).(*sqlx.Tx); ok {
		return fn(tx)
	}

	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}
