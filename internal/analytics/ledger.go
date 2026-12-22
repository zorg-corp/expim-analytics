package analytics

import (
	"context"

	"expim-analytics/internal/shared/apperr"
)

type Ledger struct {
	store Store
}

func NewLedger(store Store) *Ledger {
	return &Ledger{store: store}
}

func (l *Ledger) AddLot(ctx context.Context, lot NewLot) (Lot, error) {
	if err := validateLot(lot); err != nil {
		return Lot{}, err
	}
	var created Lot
	err := l.store.InTransaction(ctx, func(ctx context.Context, repos Repositories) error {
		if _, err := repos.Products.Get(ctx, lot.ProductID); err != nil {
			return err
		}
		var err error
		created, err = repos.Lots.Create(ctx, lot)
		if err != nil {
			return err
		}
		return Recompute(ctx, repos, lot.ProductID)
	})
	if err != nil {
		return Lot{}, err
	}
	return created, nil
}

func (l *Ledger) AddSale(ctx context.Context, sale NewSale, expenses []NewExpense) (Sale, error) {
	if err := validateSale(sale); err != nil {
		return Sale{}, err
	}
	for _, expense := range expenses {
		if err := validateExpense(expense); err != nil {
			return Sale{}, err
		}
	}
	var created Sale
	err := l.store.InTransaction(ctx, func(ctx context.Context, repos Repositories) error {
		if _, err := repos.Products.Get(ctx, sale.ProductID); err != nil {
			return err
		}
		var err error
		created, err = repos.Sales.Create(ctx, sale)
		if err != nil {
			return err
		}
		rows := make([]NewExpense, 0, len(expenses))
		for _, expense := range expenses {
			expense.SaleID = created.ID
			expense.ProductID = created.ProductID
			expense.Marketplace = created.Marketplace
			if expense.OccurredAt == "" {
				expense.OccurredAt = created.SoldAt
			}
			rows = append(rows, expense)
		}
		if err := repos.Expenses.CreateMany(ctx, rows); err != nil {
			return err
		}
		return Recompute(ctx, repos, created.ProductID)
	})
	if err != nil {
		return Sale{}, err
	}
	return created, nil
}

func (l *Ledger) AddReturn(ctx context.Context, ret NewReturn) (Return, error) {
	if err := validateReturn(ret); err != nil {
		return Return{}, err
	}
	var created Return
	err := l.store.InTransaction(ctx, func(ctx context.Context, repos Repositories) error {
		sale, err := repos.Sales.Get(ctx, ret.SaleID)
		if err != nil {
			return err
		}
		created, err = repos.Returns.Create(ctx, ret)
		if err != nil {
			return err
		}
		return Recompute(ctx, repos, sale.ProductID)
	})
	if err != nil {
		return Return{}, err
	}
	return created, nil
}

func validateLot(lot NewLot) error {
	if lot.ProductID <= 0 {
		return apperr.Validation("invalid lot", map[string]any{"field": "product_id"})
	}
	if lot.Qty <= 0 {
		return apperr.Validation("invalid lot", map[string]any{"field": "qty"})
	}
	if lot.UnitCostCents < 0 {
		return apperr.Validation("invalid lot", map[string]any{"field": "unit_cost_cents"})
	}
	if !ValidDate(lot.ReceivedAt) {
		return apperr.Validation("invalid lot", map[string]any{"field": "received_at"})
	}
	return nil
}

func validateSale(sale NewSale) error {
	if sale.ProductID <= 0 {
		return apperr.Validation("invalid sale", map[string]any{"field": "product_id"})
	}
	if sale.Qty <= 0 {
		return apperr.Validation("invalid sale", map[string]any{"field": "qty"})
	}
	if sale.UnitPriceCents < 0 {
		return apperr.Validation("invalid sale", map[string]any{"field": "unit_price_cents"})
	}
	if !sale.Marketplace.Valid() {
		return apperr.Validation("invalid sale", map[string]any{"field": "marketplace"})
	}
	if !ValidDate(sale.SoldAt) {
		return apperr.Validation("invalid sale", map[string]any{"field": "sold_at"})
	}
	return nil
}

func validateExpense(expense NewExpense) error {
	if !expense.Category.Valid() {
		return apperr.Validation("invalid expense", map[string]any{"field": "category"})
	}
	if expense.AmountCents < 0 {
		return apperr.Validation("invalid expense", map[string]any{"field": "amount_cents"})
	}
	if expense.OccurredAt != "" && !ValidDate(expense.OccurredAt) {
		return apperr.Validation("invalid expense", map[string]any{"field": "occurred_at"})
	}
	if expense.Marketplace != "" && !expense.Marketplace.Valid() {
		return apperr.Validation("invalid expense", map[string]any{"field": "marketplace"})
	}
	return nil
}

func validateReturn(ret NewReturn) error {
	if ret.SaleID <= 0 {
		return apperr.Validation("invalid return", map[string]any{"field": "sale_id"})
	}
	if ret.Qty <= 0 {
		return apperr.Validation("invalid return", map[string]any{"field": "qty"})
	}
	if ret.RefundCents < 0 {
		return apperr.Validation("invalid return", map[string]any{"field": "refund_cents"})
	}
	if !ValidDate(ret.ReturnedAt) {
		return apperr.Validation("invalid return", map[string]any{"field": "returned_at"})
	}
	return nil
}
