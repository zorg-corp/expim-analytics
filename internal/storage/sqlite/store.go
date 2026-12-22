package sqlite

import (
	"context"
	"database/sql"
	"fmt"

	"expim-analytics/internal/analytics"
)

type queryer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type Store struct {
	db *DB
}

func NewStore(db *DB) *Store {
	return &Store{db: db}
}

func (s *Store) Repositories() analytics.Repositories {
	return newRepositories(s.db.sql)
}

func (s *Store) InTransaction(ctx context.Context, fn func(context.Context, analytics.Repositories) error) error {
	tx, err := s.db.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("sqlite: begin transaction: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
		}
	}()

	if err := fn(ctx, newRepositories(tx)); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("sqlite: commit transaction: %w", err)
	}
	committed = true
	return nil
}

func newRepositories(q queryer) analytics.Repositories {
	return analytics.Repositories{
		Products:    &productRepository{q: q},
		Lots:        &lotRepository{q: q},
		Sales:       &saleRepository{q: q},
		Expenses:    &expenseRepository{q: q},
		Allocations: &allocationRepository{q: q},
		Returns:     &returnRepository{q: q},
	}
}
