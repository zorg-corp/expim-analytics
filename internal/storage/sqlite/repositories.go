package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"expim-analytics/internal/analytics"
	"expim-analytics/internal/shared/apperr"
)

type productRepository struct {
	q queryer
}

func (r *productRepository) Create(ctx context.Context, product analytics.NewProduct) (analytics.Product, error) {
	result, err := r.q.ExecContext(ctx, "INSERT INTO products (sku, name, created_at) VALUES (?, ?, ?)", product.SKU, product.Name, timestamp())
	if err != nil {
		return analytics.Product{}, fmt.Errorf("sqlite: create product: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return analytics.Product{}, fmt.Errorf("sqlite: product id: %w", err)
	}
	return analytics.Product{ID: id, SKU: product.SKU, Name: product.Name}, nil
}

func (r *productRepository) Count(ctx context.Context) (int64, error) {
	var count int64
	if err := r.q.QueryRowContext(ctx, "SELECT COUNT(*) FROM products").Scan(&count); err != nil {
		return 0, fmt.Errorf("sqlite: count products: %w", err)
	}
	return count, nil
}

func (r *productRepository) Get(ctx context.Context, id int64) (analytics.Product, error) {
	var product analytics.Product
	err := r.q.QueryRowContext(ctx, "SELECT id, sku, name FROM products WHERE id = ?", id).
		Scan(&product.ID, &product.SKU, &product.Name)
	if errors.Is(err, sql.ErrNoRows) {
		return analytics.Product{}, apperr.NotFound("product not found")
	}
	if err != nil {
		return analytics.Product{}, fmt.Errorf("sqlite: get product: %w", err)
	}
	return product, nil
}

func (r *productRepository) List(ctx context.Context) ([]analytics.Product, error) {
	rows, err := r.q.QueryContext(ctx, "SELECT id, sku, name FROM products ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("sqlite: list products: %w", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	products := make([]analytics.Product, 0)
	for rows.Next() {
		var product analytics.Product
		if err := rows.Scan(&product.ID, &product.SKU, &product.Name); err != nil {
			return nil, fmt.Errorf("sqlite: scan product: %w", err)
		}
		products = append(products, product)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate products: %w", err)
	}
	return products, nil
}

type lotRepository struct {
	q queryer
}

func (r *lotRepository) Create(ctx context.Context, lot analytics.NewLot) (analytics.Lot, error) {
	result, err := r.q.ExecContext(ctx,
		"INSERT INTO purchase_lots (product_id, qty, unit_cost_cents, received_at, supplier, external_document, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		lot.ProductID, lot.Qty, lot.UnitCostCents, lot.ReceivedAt, nullable(lot.Supplier), nullable(lot.ExternalDocument), timestamp(),
	)
	if err != nil {
		return analytics.Lot{}, fmt.Errorf("sqlite: create lot: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return analytics.Lot{}, fmt.Errorf("sqlite: lot id: %w", err)
	}
	return analytics.Lot{
		ID:               id,
		ProductID:        lot.ProductID,
		Qty:              lot.Qty,
		UnitCostCents:    lot.UnitCostCents,
		ReceivedAt:       lot.ReceivedAt,
		Supplier:         lot.Supplier,
		ExternalDocument: lot.ExternalDocument,
	}, nil
}

func (r *lotRepository) List(ctx context.Context) ([]analytics.Lot, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT id, product_id, qty, unit_cost_cents, received_at, COALESCE(supplier, ''), COALESCE(external_document, '') FROM purchase_lots ORDER BY received_at, id",
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list lots: %w", err)
	}
	return scanLots(rows)
}

func (r *lotRepository) ListByProduct(ctx context.Context, productID int64) ([]analytics.Lot, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT id, product_id, qty, unit_cost_cents, received_at, COALESCE(supplier, ''), COALESCE(external_document, '') FROM purchase_lots WHERE product_id = ? ORDER BY received_at, id",
		productID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list lots: %w", err)
	}
	return scanLots(rows)
}

func scanLots(rows *sql.Rows) ([]analytics.Lot, error) {
	defer func() {
		_ = rows.Close()
	}()

	lots := make([]analytics.Lot, 0)
	for rows.Next() {
		var lot analytics.Lot
		if err := rows.Scan(&lot.ID, &lot.ProductID, &lot.Qty, &lot.UnitCostCents, &lot.ReceivedAt, &lot.Supplier, &lot.ExternalDocument); err != nil {
			return nil, fmt.Errorf("sqlite: scan lot: %w", err)
		}
		lots = append(lots, lot)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate lots: %w", err)
	}
	return lots, nil
}

type saleRepository struct {
	q queryer
}

func (r *saleRepository) Create(ctx context.Context, sale analytics.NewSale) (analytics.Sale, error) {
	result, err := r.q.ExecContext(ctx,
		"INSERT INTO sales (product_id, marketplace, qty, unit_price_cents, sold_at, external_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)",
		sale.ProductID, string(sale.Marketplace), sale.Qty, sale.UnitPriceCents, sale.SoldAt, nullable(sale.ExternalID), timestamp(),
	)
	if err != nil {
		return analytics.Sale{}, fmt.Errorf("sqlite: create sale: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return analytics.Sale{}, fmt.Errorf("sqlite: sale id: %w", err)
	}
	return analytics.Sale{
		ID:             id,
		ProductID:      sale.ProductID,
		Marketplace:    sale.Marketplace,
		Qty:            sale.Qty,
		UnitPriceCents: sale.UnitPriceCents,
		SoldAt:         sale.SoldAt,
		ExternalID:     sale.ExternalID,
	}, nil
}

func (r *saleRepository) Get(ctx context.Context, id int64) (analytics.Sale, error) {
	var sale analytics.Sale
	var marketplace string
	err := r.q.QueryRowContext(ctx,
		"SELECT id, product_id, marketplace, qty, unit_price_cents, sold_at, COALESCE(external_id, '') FROM sales WHERE id = ?",
		id,
	).Scan(&sale.ID, &sale.ProductID, &marketplace, &sale.Qty, &sale.UnitPriceCents, &sale.SoldAt, &sale.ExternalID)
	if errors.Is(err, sql.ErrNoRows) {
		return analytics.Sale{}, apperr.NotFound("sale not found")
	}
	if err != nil {
		return analytics.Sale{}, fmt.Errorf("sqlite: get sale: %w", err)
	}
	sale.Marketplace = analytics.Marketplace(marketplace)
	return sale, nil
}

func (r *saleRepository) ListRange(ctx context.Context, from, to string) ([]analytics.Sale, error) {
	query := "SELECT id, product_id, marketplace, qty, unit_price_cents, sold_at, COALESCE(external_id, '') FROM sales"
	clauses, args := dateRangeClauses("sold_at", from, to)
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY sold_at, id"

	rows, err := r.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list sales range: %w", err)
	}
	return scanSales(rows)
}

func (r *saleRepository) ListByProduct(ctx context.Context, productID int64) ([]analytics.Sale, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT id, product_id, marketplace, qty, unit_price_cents, sold_at, COALESCE(external_id, '') FROM sales WHERE product_id = ? ORDER BY sold_at, id",
		productID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list sales: %w", err)
	}
	return scanSales(rows)
}

func scanSales(rows *sql.Rows) ([]analytics.Sale, error) {
	defer func() {
		_ = rows.Close()
	}()

	sales := make([]analytics.Sale, 0)
	for rows.Next() {
		var sale analytics.Sale
		var marketplace string
		if err := rows.Scan(&sale.ID, &sale.ProductID, &marketplace, &sale.Qty, &sale.UnitPriceCents, &sale.SoldAt, &sale.ExternalID); err != nil {
			return nil, fmt.Errorf("sqlite: scan sale: %w", err)
		}
		sale.Marketplace = analytics.Marketplace(marketplace)
		sales = append(sales, sale)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate sales: %w", err)
	}
	return sales, nil
}

type expenseRepository struct {
	q queryer
}

func (r *expenseRepository) CreateMany(ctx context.Context, expenses []analytics.NewExpense) error {
	for _, expense := range expenses {
		_, err := r.q.ExecContext(ctx,
			"INSERT INTO expenses (sale_id, product_id, marketplace, category, amount_cents, occurred_at, external_id, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			nullableID(expense.SaleID), nullableID(expense.ProductID), nullable(string(expense.Marketplace)), string(expense.Category), expense.AmountCents, expense.OccurredAt, nullable(expense.ExternalID), timestamp(),
		)
		if err != nil {
			return fmt.Errorf("sqlite: create expense: %w", err)
		}
	}
	return nil
}

func (r *expenseRepository) ListRange(ctx context.Context, from, to string) ([]analytics.Expense, error) {
	query := "SELECT id, COALESCE(sale_id, 0), COALESCE(product_id, 0), COALESCE(marketplace, ''), category, amount_cents, occurred_at, COALESCE(external_id, '') FROM expenses"
	clauses, args := dateRangeClauses("occurred_at", from, to)
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY occurred_at, id"

	rows, err := r.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list expenses range: %w", err)
	}
	return scanExpenses(rows)
}

func (r *expenseRepository) ListForSales(ctx context.Context, saleIDs []int64) ([]analytics.Expense, error) {
	if len(saleIDs) == 0 {
		return []analytics.Expense{}, nil
	}
	placeholders := make([]string, 0, len(saleIDs))
	args := make([]any, 0, len(saleIDs))
	for _, saleID := range saleIDs {
		placeholders = append(placeholders, "?")
		args = append(args, saleID)
	}
	rows, err := r.q.QueryContext(ctx,
		"SELECT id, COALESCE(sale_id, 0), COALESCE(product_id, 0), COALESCE(marketplace, ''), category, amount_cents, occurred_at, COALESCE(external_id, '') FROM expenses WHERE sale_id IN ("+strings.Join(placeholders, ", ")+") ORDER BY id",
		args...,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list expenses for sales: %w", err)
	}
	return scanExpenses(rows)
}

func (r *expenseRepository) ListBySale(ctx context.Context, saleID int64) ([]analytics.Expense, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT id, COALESCE(sale_id, 0), COALESCE(product_id, 0), COALESCE(marketplace, ''), category, amount_cents, occurred_at, COALESCE(external_id, '') FROM expenses WHERE sale_id = ? ORDER BY id",
		saleID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list expenses by sale: %w", err)
	}
	return scanExpenses(rows)
}

func (r *expenseRepository) ListByProduct(ctx context.Context, productID int64) ([]analytics.Expense, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT id, COALESCE(sale_id, 0), COALESCE(product_id, 0), COALESCE(marketplace, ''), category, amount_cents, occurred_at, COALESCE(external_id, '') FROM expenses WHERE product_id = ? ORDER BY occurred_at, id",
		productID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list expenses by product: %w", err)
	}
	return scanExpenses(rows)
}

func scanExpenses(rows *sql.Rows) ([]analytics.Expense, error) {
	defer func() {
		_ = rows.Close()
	}()

	expenses := make([]analytics.Expense, 0)
	for rows.Next() {
		var expense analytics.Expense
		var marketplace string
		var category string
		if err := rows.Scan(&expense.ID, &expense.SaleID, &expense.ProductID, &marketplace, &category, &expense.AmountCents, &expense.OccurredAt, &expense.ExternalID); err != nil {
			return nil, fmt.Errorf("sqlite: scan expense: %w", err)
		}
		expense.Marketplace = analytics.Marketplace(marketplace)
		expense.Category = analytics.ExpenseCategory(category)
		expenses = append(expenses, expense)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate expenses: %w", err)
	}
	return expenses, nil
}

type allocationRepository struct {
	q queryer
}

func (r *allocationRepository) ReplaceForProduct(ctx context.Context, productID int64, allocations []analytics.Allocation) error {
	if _, err := r.q.ExecContext(ctx, "DELETE FROM sale_allocations WHERE sale_id IN (SELECT id FROM sales WHERE product_id = ?)", productID); err != nil {
		return fmt.Errorf("sqlite: clear allocations: %w", err)
	}
	for _, allocation := range allocations {
		if _, err := r.q.ExecContext(ctx,
			"INSERT INTO sale_allocations (sale_id, lot_id, qty, unit_cost_cents) VALUES (?, NULLIF(?, 0), ?, ?)",
			allocation.SaleID, allocation.LotID, allocation.Qty, allocation.UnitCostCents,
		); err != nil {
			return fmt.Errorf("sqlite: create allocation: %w", err)
		}
	}
	return nil
}

func (r *allocationRepository) ListBySaleRange(ctx context.Context, from, to string) ([]analytics.Allocation, error) {
	query := "SELECT a.sale_id, COALESCE(a.lot_id, 0), a.qty, a.unit_cost_cents FROM sale_allocations a JOIN sales s ON s.id = a.sale_id"
	clauses, args := dateRangeClauses("s.sold_at", from, to)
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY s.sold_at, s.id, a.id"

	rows, err := r.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list allocations by sale range: %w", err)
	}
	return scanAllocations(rows)
}

func (r *allocationRepository) ListBySale(ctx context.Context, saleID int64) ([]analytics.Allocation, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT sale_id, COALESCE(lot_id, 0), qty, unit_cost_cents FROM sale_allocations WHERE sale_id = ? ORDER BY id",
		saleID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list allocations by sale: %w", err)
	}
	return scanAllocations(rows)
}

func (r *allocationRepository) ListByProduct(ctx context.Context, productID int64) ([]analytics.Allocation, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT a.sale_id, COALESCE(a.lot_id, 0), a.qty, a.unit_cost_cents FROM sale_allocations a JOIN sales s ON s.id = a.sale_id WHERE s.product_id = ? ORDER BY s.sold_at, s.id, a.id",
		productID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list allocations by product: %w", err)
	}
	return scanAllocations(rows)
}

func scanAllocations(rows *sql.Rows) ([]analytics.Allocation, error) {
	defer func() {
		_ = rows.Close()
	}()

	allocations := make([]analytics.Allocation, 0)
	for rows.Next() {
		var allocation analytics.Allocation
		if err := rows.Scan(&allocation.SaleID, &allocation.LotID, &allocation.Qty, &allocation.UnitCostCents); err != nil {
			return nil, fmt.Errorf("sqlite: scan allocation: %w", err)
		}
		allocations = append(allocations, allocation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate allocations: %w", err)
	}
	return allocations, nil
}

type returnRepository struct {
	q queryer
}

func (r *returnRepository) Create(ctx context.Context, ret analytics.NewReturn) (analytics.Return, error) {
	result, err := r.q.ExecContext(ctx,
		"INSERT INTO returns (sale_id, qty, refund_cents, returned_at, restock, created_at) VALUES (?, ?, ?, ?, ?, ?)",
		ret.SaleID, ret.Qty, ret.RefundCents, ret.ReturnedAt, ret.Restock, timestamp(),
	)
	if err != nil {
		return analytics.Return{}, fmt.Errorf("sqlite: create return: %w", err)
	}
	id, err := result.LastInsertId()
	if err != nil {
		return analytics.Return{}, fmt.Errorf("sqlite: return id: %w", err)
	}
	return analytics.Return{
		ID:          id,
		SaleID:      ret.SaleID,
		Qty:         ret.Qty,
		RefundCents: ret.RefundCents,
		ReturnedAt:  ret.ReturnedAt,
		Restock:     ret.Restock,
	}, nil
}

func (r *returnRepository) ListRange(ctx context.Context, from, to string) ([]analytics.Return, error) {
	query := "SELECT id, sale_id, qty, refund_cents, returned_at, restock FROM returns"
	clauses, args := dateRangeClauses("returned_at", from, to)
	if len(clauses) > 0 {
		query += " WHERE " + strings.Join(clauses, " AND ")
	}
	query += " ORDER BY returned_at, id"

	rows, err := r.q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list returns range: %w", err)
	}
	return scanReturns(rows)
}

func (r *returnRepository) ListByProduct(ctx context.Context, productID int64) ([]analytics.Return, error) {
	rows, err := r.q.QueryContext(ctx,
		"SELECT r.id, r.sale_id, r.qty, r.refund_cents, r.returned_at, r.restock FROM returns r JOIN sales s ON s.id = r.sale_id WHERE s.product_id = ? ORDER BY r.returned_at, r.id",
		productID,
	)
	if err != nil {
		return nil, fmt.Errorf("sqlite: list returns: %w", err)
	}
	return scanReturns(rows)
}

func scanReturns(rows *sql.Rows) ([]analytics.Return, error) {
	defer func() {
		_ = rows.Close()
	}()

	returns := make([]analytics.Return, 0)
	for rows.Next() {
		var ret analytics.Return
		if err := rows.Scan(&ret.ID, &ret.SaleID, &ret.Qty, &ret.RefundCents, &ret.ReturnedAt, &ret.Restock); err != nil {
			return nil, fmt.Errorf("sqlite: scan return: %w", err)
		}
		returns = append(returns, ret)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("sqlite: iterate returns: %w", err)
	}
	return returns, nil
}

func dateRangeClauses(column, from, to string) ([]string, []any) {
	clauses := make([]string, 0, 2)
	args := make([]any, 0, 2)
	if from != "" {
		clauses = append(clauses, column+" >= ?")
		args = append(args, from)
	}
	if to != "" {
		clauses = append(clauses, column+" <= ?")
		args = append(args, to)
	}
	return clauses, args
}

func timestamp() string {
	return time.Now().UTC().Format(time.RFC3339)
}

func nullable(value string) sql.NullString {
	return sql.NullString{String: value, Valid: value != ""}
}

func nullableID(value int64) sql.NullInt64 {
	return sql.NullInt64{Int64: value, Valid: value != 0}
}
