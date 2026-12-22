package sqlite

import (
	"context"
	"fmt"
	"sort"

	"expim-analytics/internal/analytics"
)

func (s *Store) Seed(ctx context.Context, data analytics.SeedData) error {
	return s.InTransaction(ctx, func(ctx context.Context, repos analytics.Repositories) error {
		products, err := repos.Products.Count(ctx)
		if err != nil {
			return err
		}
		if products > 0 {
			return nil
		}

		productIDs := make(map[string]int64, len(data.Products))
		for _, product := range data.Products {
			created, err := repos.Products.Create(ctx, analytics.NewProduct{SKU: product.SKU, Name: product.Name})
			if err != nil {
				return err
			}
			productIDs[product.SKU] = created.ID
		}

		affected := make(map[int64]struct{}, len(productIDs))
		for _, lot := range data.Lots {
			productID, ok := productIDs[lot.ProductSKU]
			if !ok {
				return fmt.Errorf("sqlite: seed lot references unknown product %q", lot.ProductSKU)
			}
			if _, err := repos.Lots.Create(ctx, analytics.NewLot{
				ProductID:     productID,
				Qty:           lot.Qty,
				UnitCostCents: lot.UnitCostCents,
				ReceivedAt:    lot.ReceivedAt,
			}); err != nil {
				return err
			}
			affected[productID] = struct{}{}
		}

		for _, item := range data.Sales {
			productID, ok := productIDs[item.ProductSKU]
			if !ok {
				return fmt.Errorf("sqlite: seed sale references unknown product %q", item.ProductSKU)
			}
			sale, err := repos.Sales.Create(ctx, analytics.NewSale{
				ProductID:      productID,
				Marketplace:    item.Marketplace,
				Qty:            item.Qty,
				UnitPriceCents: item.UnitPriceCents,
				SoldAt:         item.SoldAt,
			})
			if err != nil {
				return err
			}
			expenses := make([]analytics.NewExpense, 0, len(item.Expenses))
			for _, expense := range item.Expenses {
				expenses = append(expenses, analytics.NewExpense{
					SaleID:      sale.ID,
					ProductID:   productID,
					Marketplace: item.Marketplace,
					Category:    expense.Category,
					AmountCents: expense.AmountCents,
					OccurredAt:  item.SoldAt,
				})
			}
			if err := repos.Expenses.CreateMany(ctx, expenses); err != nil {
				return err
			}
			affected[productID] = struct{}{}
		}

		for _, productID := range sortedProductIDs(affected) {
			if err := analytics.Recompute(ctx, repos, productID); err != nil {
				return err
			}
		}
		return nil
	})
}

func sortedProductIDs(ids map[int64]struct{}) []int64 {
	values := make([]int64, 0, len(ids))
	for id := range ids {
		values = append(values, id)
	}
	sort.Slice(values, func(i, j int) bool {
		return values[i] < values[j]
	})
	return values
}
