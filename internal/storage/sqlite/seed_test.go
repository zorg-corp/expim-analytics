package sqlite

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"expim-analytics/internal/analytics"
)

func TestSeedAllocationsAndRemainders(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "seed.db"))
	if err != nil {
		t.Fatalf("Open() error: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("Close() error: %v", err)
		}
	})
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("Migrate() error: %v", err)
	}

	store := NewStore(db)
	for run := 1; run <= 2; run++ {
		if err := store.Seed(ctx, analytics.DefaultSeed()); err != nil {
			t.Fatalf("Seed() run %d error: %v", run, err)
		}
	}

	repos := store.Repositories()
	products, err := repos.Products.List(ctx)
	if err != nil {
		t.Fatalf("List() products error: %v", err)
	}
	if len(products) != 2 {
		t.Fatalf("products count = %d, want 2", len(products))
	}

	productIDs := make(map[string]int64, len(products))
	for _, product := range products {
		productIDs[product.SKU] = product.ID
	}

	assertSeededProduct(t, ctx, repos, productIDs["A"], []int64{180000, 100000}, []remainingLot{{Qty: 1, UnitCostCents: 100000}})
	assertSeededProduct(t, ctx, repos, productIDs["B"], []int64{120000}, []remainingLot{{Qty: 3, UnitCostCents: 60000}})
}

type remainingLot struct {
	Qty           int64
	UnitCostCents int64
}

func assertSeededProduct(t *testing.T, ctx context.Context, repos analytics.Repositories, productID int64, wantCOGS []int64, wantRemaining []remainingLot) {
	t.Helper()

	sales, err := repos.Sales.ListByProduct(ctx, productID)
	if err != nil {
		t.Fatalf("ListByProduct() sales error: %v", err)
	}
	allocations, err := repos.Allocations.ListByProduct(ctx, productID)
	if err != nil {
		t.Fatalf("ListByProduct() allocations error: %v", err)
	}

	cogsBySale := make(map[int64]int64, len(sales))
	allocatedBySale := make(map[int64]int64, len(sales))
	for _, allocation := range allocations {
		cogsBySale[allocation.SaleID] += allocation.Qty * allocation.UnitCostCents
		allocatedBySale[allocation.SaleID] += allocation.Qty
	}

	gotCOGS := make([]int64, 0, len(sales))
	for _, sale := range sales {
		gotCOGS = append(gotCOGS, cogsBySale[sale.ID])
		if allocatedBySale[sale.ID] != sale.Qty {
			t.Fatalf("sale %d allocated qty = %d, want %d", sale.ID, allocatedBySale[sale.ID], sale.Qty)
		}
	}
	if !reflect.DeepEqual(gotCOGS, wantCOGS) {
		t.Fatalf("COGS = %v, want %v", gotCOGS, wantCOGS)
	}

	lots, err := repos.Lots.ListByProduct(ctx, productID)
	if err != nil {
		t.Fatalf("ListByProduct() lots error: %v", err)
	}
	balances := analytics.LotBalances(lots, allocations)
	gotRemaining := make([]remainingLot, 0, len(balances))
	for _, balance := range balances {
		if balance.RemainingQty == 0 {
			continue
		}
		gotRemaining = append(gotRemaining, remainingLot{Qty: balance.RemainingQty, UnitCostCents: balance.UnitCostCents})
	}
	if !reflect.DeepEqual(gotRemaining, wantRemaining) {
		t.Fatalf("remaining lots = %+v, want %+v", gotRemaining, wantRemaining)
	}
}
