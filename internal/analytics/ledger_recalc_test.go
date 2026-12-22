package analytics_test

import (
	"context"
	"math"
	"path/filepath"
	"reflect"
	"testing"

	"expim-analytics/internal/analytics"
	"expim-analytics/internal/storage/sqlite"
)

type ledgerOperation struct {
	lot      *analytics.NewLot
	sale     *analytics.NewSale
	expenses []analytics.NewExpense
}

func TestMetricsAndBalancesRecalculateAfterOperations(t *testing.T) {
	tests := []struct {
		name               string
		operations         []ledgerOperation
		wantRevenue        int64
		wantCOGS           int64
		wantExpenses       int64
		wantNetProfit      int64
		wantMargin         float64
		wantInventoryQty   int64
		wantInventoryValue int64
	}{
		{
			name: "empty journal",
		},
		{
			name: "lot without sales",
			operations: []ledgerOperation{
				{lot: &analytics.NewLot{Qty: 2, UnitCostCents: 50000, ReceivedAt: "2026-12-01"}},
			},
			wantInventoryQty:   2,
			wantInventoryValue: 100000,
		},
		{
			name: "sale with marketplace expenses",
			operations: []ledgerOperation{
				{lot: &analytics.NewLot{Qty: 2, UnitCostCents: 50000, ReceivedAt: "2026-12-01"}},
				{
					sale: &analytics.NewSale{Marketplace: analytics.MarketplaceOzon, Qty: 1, UnitPriceCents: 80000, SoldAt: "2026-12-05"},
					expenses: []analytics.NewExpense{
						{Category: analytics.ExpenseCommission, AmountCents: 10000},
					},
				},
			},
			wantRevenue:        80000,
			wantCOGS:           50000,
			wantExpenses:       10000,
			wantNetProfit:      20000,
			wantMargin:         25,
			wantInventoryQty:   1,
			wantInventoryValue: 50000,
		},
		{
			name: "retro lot and second sale recompute totals",
			operations: []ledgerOperation{
				{lot: &analytics.NewLot{Qty: 2, UnitCostCents: 50000, ReceivedAt: "2026-12-01"}},
				{
					sale: &analytics.NewSale{Marketplace: analytics.MarketplaceOzon, Qty: 1, UnitPriceCents: 80000, SoldAt: "2026-12-05"},
					expenses: []analytics.NewExpense{
						{Category: analytics.ExpenseCommission, AmountCents: 10000},
					},
				},
				{lot: &analytics.NewLot{Qty: 1, UnitCostCents: 70000, ReceivedAt: "2026-12-03"}},
				{
					sale: &analytics.NewSale{Marketplace: analytics.MarketplaceWB, Qty: 2, UnitPriceCents: 100000, SoldAt: "2026-12-07"},
				},
			},
			wantRevenue:   280000,
			wantCOGS:      170000,
			wantExpenses:  10000,
			wantNetProfit: 100000,
			wantMargin:    35.71,
		},
		{
			name: "zero revenue keeps margin at zero",
			operations: []ledgerOperation{
				{lot: &analytics.NewLot{Qty: 1, UnitCostCents: 50000, ReceivedAt: "2026-12-01"}},
				{
					sale: &analytics.NewSale{Marketplace: analytics.MarketplaceOzon, Qty: 1, UnitPriceCents: 0, SoldAt: "2026-12-05"},
					expenses: []analytics.NewExpense{
						{Category: analytics.ExpenseLogistics, AmountCents: 10000},
					},
				},
			},
			wantCOGS:      50000,
			wantExpenses:  10000,
			wantNetProfit: -60000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store, ctx := openTestStore(t)
			productID := createTestProduct(t, ctx, store, "A")
			applyOperations(t, ctx, analytics.NewLedger(store), productID, tt.operations)

			service := analytics.NewService(store)
			dashboard, err := service.Dashboard(ctx, "2026-12-01", "2026-12-31")
			if err != nil {
				t.Fatalf("Dashboard() error = %v", err)
			}
			assertMetrics(t, dashboard.KPI.Metrics, tt.wantRevenue, tt.wantCOGS, tt.wantExpenses, tt.wantNetProfit, tt.wantMargin)

			inventory, err := service.Inventory(ctx, "2026-12-31")
			if err != nil {
				t.Fatalf("Inventory() error = %v", err)
			}
			if inventory.TotalQty != tt.wantInventoryQty {
				t.Fatalf("Inventory() total qty = %d, want %d", inventory.TotalQty, tt.wantInventoryQty)
			}
			if inventory.TotalValueCents != tt.wantInventoryValue {
				t.Fatalf("Inventory() total value = %d, want %d", inventory.TotalValueCents, tt.wantInventoryValue)
			}
		})
	}
}

func TestRetroSaleReprojectsHistoricalAllocations(t *testing.T) {
	store, ctx := openTestStore(t)
	productID := createTestProduct(t, ctx, store, "A")
	repos := store.Repositories()
	ledger := analytics.NewLedger(store)

	firstLot, err := ledger.AddLot(ctx, analytics.NewLot{ProductID: productID, Qty: 1, UnitCostCents: 80000, ReceivedAt: "2026-12-01"})
	if err != nil {
		t.Fatalf("AddLot() first error = %v", err)
	}
	secondLot, err := ledger.AddLot(ctx, analytics.NewLot{ProductID: productID, Qty: 3, UnitCostCents: 100000, ReceivedAt: "2026-12-03"})
	if err != nil {
		t.Fatalf("AddLot() second error = %v", err)
	}
	laterSale, err := ledger.AddSale(ctx, analytics.NewSale{ProductID: productID, Marketplace: analytics.MarketplaceOzon, Qty: 2, UnitPriceCents: 150000, SoldAt: "2026-12-05"}, nil)
	if err != nil {
		t.Fatalf("AddSale() later error = %v", err)
	}

	before, err := repos.Allocations.ListBySale(ctx, laterSale.ID)
	if err != nil {
		t.Fatalf("ListBySale() error = %v", err)
	}
	wantBefore := []analytics.Allocation{
		{SaleID: laterSale.ID, LotID: firstLot.ID, Qty: 1, UnitCostCents: 80000},
		{SaleID: laterSale.ID, LotID: secondLot.ID, Qty: 1, UnitCostCents: 100000},
	}
	if !reflect.DeepEqual(before, wantBefore) {
		t.Fatalf("allocations before retro = %+v, want %+v", before, wantBefore)
	}

	retroSale, err := ledger.AddSale(ctx, analytics.NewSale{ProductID: productID, Marketplace: analytics.MarketplaceOzon, Qty: 2, UnitPriceCents: 150000, SoldAt: "2026-12-03"}, nil)
	if err != nil {
		t.Fatalf("AddSale() retro error = %v", err)
	}

	after, err := repos.Allocations.ListByProduct(ctx, productID)
	if err != nil {
		t.Fatalf("ListByProduct() error = %v", err)
	}
	wantAfter := []analytics.Allocation{
		{SaleID: retroSale.ID, LotID: firstLot.ID, Qty: 1, UnitCostCents: 80000},
		{SaleID: retroSale.ID, LotID: secondLot.ID, Qty: 1, UnitCostCents: 100000},
		{SaleID: laterSale.ID, LotID: secondLot.ID, Qty: 2, UnitCostCents: 100000},
	}
	if !reflect.DeepEqual(after, wantAfter) {
		t.Fatalf("allocations after retro = %+v, want %+v", after, wantAfter)
	}

	refreshed, err := repos.Allocations.ListBySale(ctx, laterSale.ID)
	if err != nil {
		t.Fatalf("ListBySale() after retro error = %v", err)
	}
	wantRefreshed := []analytics.Allocation{
		{SaleID: laterSale.ID, LotID: secondLot.ID, Qty: 2, UnitCostCents: 100000},
	}
	if !reflect.DeepEqual(refreshed, wantRefreshed) {
		t.Fatalf("historical allocations after retro = %+v, want %+v", refreshed, wantRefreshed)
	}
	if reflect.DeepEqual(before, refreshed) {
		t.Fatalf("retro sale did not change historical allocations: %+v", refreshed)
	}

	allocatedBySale := make(map[int64]int64, 2)
	cogsBySale := make(map[int64]int64, 2)
	allocatedByLot := make(map[int64]int64, 2)
	for _, allocation := range after {
		allocatedBySale[allocation.SaleID] += allocation.Qty
		cogsBySale[allocation.SaleID] += allocation.Qty * allocation.UnitCostCents
		allocatedByLot[allocation.LotID] += allocation.Qty
	}
	if allocatedBySale[retroSale.ID] != 2 || allocatedBySale[laterSale.ID] != 2 {
		t.Fatalf("allocated qty by sale = %+v, want 2 for each sale", allocatedBySale)
	}
	if cogsBySale[retroSale.ID] != 180000 || cogsBySale[laterSale.ID] != 200000 {
		t.Fatalf("cogs by sale = %+v, want 180000 and 200000", cogsBySale)
	}
	if allocatedByLot[firstLot.ID] > firstLot.Qty || allocatedByLot[secondLot.ID] > secondLot.Qty {
		t.Fatalf("allocated by lot = %+v exceeds lot quantities", allocatedByLot)
	}

	lots, err := repos.Lots.ListByProduct(ctx, productID)
	if err != nil {
		t.Fatalf("ListByProduct() lots error = %v", err)
	}
	balances := analytics.LotBalances(lots, after)
	for _, balance := range balances {
		if balance.RemainingQty != 0 {
			t.Fatalf("lot %d remaining = %d, want 0", balance.LotID, balance.RemainingQty)
		}
	}

	for iteration := 0; iteration < 2; iteration++ {
		if err := store.InTransaction(ctx, func(ctx context.Context, repos analytics.Repositories) error {
			return analytics.Recompute(ctx, repos, productID)
		}); err != nil {
			t.Fatalf("Recompute() iteration %d error = %v", iteration, err)
		}
	}
	repeated, err := repos.Allocations.ListByProduct(ctx, productID)
	if err != nil {
		t.Fatalf("ListByProduct() repeated error = %v", err)
	}
	if !reflect.DeepEqual(repeated, after) {
		t.Fatalf("allocations after repeated recompute = %+v, want %+v", repeated, after)
	}
}

func openTestStore(t *testing.T) (*sqlite.Store, context.Context) {
	t.Helper()

	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "analytics.db"))
	if err != nil {
		t.Fatalf("sqlite.Open() error = %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close() error = %v", err)
		}
	})
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}
	return sqlite.NewStore(db), ctx
}

func createTestProduct(t *testing.T, ctx context.Context, store *sqlite.Store, sku string) int64 {
	t.Helper()

	var product analytics.Product
	err := store.InTransaction(ctx, func(ctx context.Context, repos analytics.Repositories) error {
		created, err := repos.Products.Create(ctx, analytics.NewProduct{SKU: sku, Name: "Тест " + sku})
		product = created
		return err
	})
	if err != nil {
		t.Fatalf("Products.Create() error = %v", err)
	}
	return product.ID
}

func applyOperations(t *testing.T, ctx context.Context, ledger *analytics.Ledger, productID int64, operations []ledgerOperation) {
	t.Helper()

	for _, operation := range operations {
		if operation.lot != nil {
			lot := *operation.lot
			lot.ProductID = productID
			if _, err := ledger.AddLot(ctx, lot); err != nil {
				t.Fatalf("AddLot() error = %v", err)
			}
		}
		if operation.sale != nil {
			sale := *operation.sale
			sale.ProductID = productID
			if _, err := ledger.AddSale(ctx, sale, operation.expenses); err != nil {
				t.Fatalf("AddSale() error = %v", err)
			}
		}
	}
}

func assertMetrics(t *testing.T, got analytics.Metrics, wantRevenue, wantCOGS, wantExpenses, wantNetProfit int64, wantMargin float64) {
	t.Helper()

	if got.RevenueCents != wantRevenue {
		t.Fatalf("revenue = %d, want %d", got.RevenueCents, wantRevenue)
	}
	if got.COGSCents != wantCOGS {
		t.Fatalf("cogs = %d, want %d", got.COGSCents, wantCOGS)
	}
	if got.ExpensesCents != wantExpenses {
		t.Fatalf("expenses = %d, want %d", got.ExpensesCents, wantExpenses)
	}
	if got.NetProfitCents != wantNetProfit {
		t.Fatalf("net profit = %d, want %d", got.NetProfitCents, wantNetProfit)
	}
	if math.Abs(got.MarginPercent-wantMargin) > 1e-9 {
		t.Fatalf("margin = %v, want %v", got.MarginPercent, wantMargin)
	}
}
