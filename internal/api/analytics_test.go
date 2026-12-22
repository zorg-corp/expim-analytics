package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"expim-analytics/internal/analytics"
	"expim-analytics/internal/api"
	"expim-analytics/internal/storage/sqlite"
)

type Metrics struct {
	RevenueCents   int64   `json:"revenue_cents"`
	COGSCents      int64   `json:"cogs_cents"`
	ExpensesCents  int64   `json:"expenses_cents"`
	NetProfitCents int64   `json:"net_profit_cents"`
	MarginPercent  float64 `json:"margin_percent"`
}

type dashboardBody struct {
	From string `json:"from"`
	To   string `json:"to"`
	KPI  struct {
		Metrics
		InventoryValueCents int64 `json:"inventory_value_cents"`
	} `json:"kpi"`
	ByProduct []struct {
		Metrics
		ProductID           int64  `json:"product_id"`
		SKU                 string `json:"sku"`
		Name                string `json:"name"`
		InventoryValueCents int64  `json:"inventory_value_cents"`
	} `json:"by_product"`
	ByMarketplace []struct {
		Metrics
		Marketplace string `json:"marketplace"`
	} `json:"by_marketplace"`
	ExpenseStructure []struct {
		Category    string `json:"category"`
		AmountCents int64  `json:"amount_cents"`
	} `json:"expense_structure"`
}

type salesJournalBody struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Sales []struct {
		ID             int64   `json:"id"`
		ProductID      int64   `json:"product_id"`
		Marketplace    string  `json:"marketplace"`
		Qty            int64   `json:"qty"`
		UnitPriceCents int64   `json:"unit_price_cents"`
		SoldAt         string  `json:"sold_at"`
		RevenueCents   int64   `json:"revenue_cents"`
		COGSCents      int64   `json:"cogs_cents"`
		ExpensesCents  int64   `json:"expenses_cents"`
		NetProfitCents int64   `json:"net_profit_cents"`
		MarginPercent  float64 `json:"margin_percent"`
	} `json:"sales"`
}

type productsBody struct {
	Products []struct {
		ID   int64  `json:"id"`
		SKU  string `json:"sku"`
		Name string `json:"name"`
	} `json:"products"`
}

type inventoryBody struct {
	AsOf            string `json:"as_of"`
	TotalQty        int64  `json:"total_qty"`
	TotalValueCents int64  `json:"total_value_cents"`
	Products        []struct {
		ProductID  int64 `json:"product_id"`
		Qty        int64 `json:"qty"`
		ValueCents int64 `json:"value_cents"`
		Lots       []struct {
			LotID               int64 `json:"lot_id"`
			Qty                 int64 `json:"qty"`
			RemainingQty        int64 `json:"remaining_qty"`
			UnitCostCents       int64 `json:"unit_cost_cents"`
			RemainingValueCents int64 `json:"remaining_value_cents"`
		} `json:"lots"`
	} `json:"products"`
}

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Details struct {
			ProductID    int64 `json:"product_id"`
			RequestedQty int64 `json:"requested_qty"`
			AvailableQty int64 `json:"available_qty"`
		} `json:"details"`
	} `json:"error"`
}

func newAnalyticsServer(t *testing.T) *httptest.Server {
	t.Helper()

	ctx := context.Background()
	db, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "analytics.db"))
	if err != nil {
		t.Fatalf("sqlite.Open() error: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("db.Close() error: %v", err)
		}
	})
	if err := db.Migrate(ctx); err != nil {
		t.Fatalf("db.Migrate() error: %v", err)
	}

	store := sqlite.NewStore(db)
	if err := store.Seed(ctx, analytics.DefaultSeed()); err != nil {
		t.Fatalf("store.Seed() error: %v", err)
	}

	server := httptest.NewServer(api.New(api.Dependencies{
		Health:   analytics.NewHealth(db),
		Reports:  analytics.NewService(store),
		Commands: analytics.NewLedger(store),
	}))
	t.Cleanup(server.Close)
	return server
}

func getJSON(t *testing.T, server *httptest.Server, path string, target any) int {
	t.Helper()

	resp, err := http.Get(server.URL + path)
	if err != nil {
		t.Fatalf("GET %s error: %v", path, err)
	}
	defer resp.Body.Close()

	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		t.Fatalf("GET %s decode error: %v", path, err)
	}
	return resp.StatusCode
}

func postJSON(t *testing.T, server *httptest.Server, path string, payload any) (int, []byte) {
	t.Helper()

	data, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload: %v", err)
	}
	resp, err := http.Post(server.URL+path, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("POST %s error: %v", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("POST %s read body error: %v", path, err)
	}
	return resp.StatusCode, body
}

func assertMetrics(t *testing.T, name string, got, want Metrics) {
	t.Helper()

	if got.RevenueCents != want.RevenueCents {
		t.Fatalf("%s revenue_cents = %d, want %d", name, got.RevenueCents, want.RevenueCents)
	}
	if got.COGSCents != want.COGSCents {
		t.Fatalf("%s cogs_cents = %d, want %d", name, got.COGSCents, want.COGSCents)
	}
	if got.ExpensesCents != want.ExpensesCents {
		t.Fatalf("%s expenses_cents = %d, want %d", name, got.ExpensesCents, want.ExpensesCents)
	}
	if got.NetProfitCents != want.NetProfitCents {
		t.Fatalf("%s net_profit_cents = %d, want %d", name, got.NetProfitCents, want.NetProfitCents)
	}
	if math.Abs(got.MarginPercent-want.MarginPercent) > 0.001 {
		t.Fatalf("%s margin_percent = %v, want %v", name, got.MarginPercent, want.MarginPercent)
	}
}

func productIDBySKU(t *testing.T, server *httptest.Server, sku string) int64 {
	t.Helper()

	var body productsBody
	if status := getJSON(t, server, "/api/products", &body); status != http.StatusOK {
		t.Fatalf("GET /api/products status = %d, want %d", status, http.StatusOK)
	}
	for _, product := range body.Products {
		if product.SKU == sku {
			return product.ID
		}
	}
	t.Fatalf("product with SKU %q not found", sku)
	return 0
}

func TestDashboardSeedKPI(t *testing.T) {
	server := newAnalyticsServer(t)

	var body dashboardBody
	if status := getJSON(t, server, "/api/dashboard", &body); status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}
	if body.From != "2026-12-01" || body.To != "2026-12-31" {
		t.Fatalf("dashboard period = %s..%s, want 2026-12-01..2026-12-31", body.From, body.To)
	}
	assertMetrics(t, "kpi", body.KPI.Metrics, Metrics{
		RevenueCents:   690000,
		COGSCents:      400000,
		ExpensesCents:  129000,
		NetProfitCents: 161000,
		MarginPercent:  23.33,
	})
	if body.KPI.InventoryValueCents != 280000 {
		t.Fatalf("kpi inventory_value_cents = %d, want 280000", body.KPI.InventoryValueCents)
	}
}

func TestDashboardSeedBreakdowns(t *testing.T) {
	server := newAnalyticsServer(t)

	var body dashboardBody
	if status := getJSON(t, server, "/api/dashboard", &body); status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}

	wantProducts := map[string]struct {
		metrics   Metrics
		inventory int64
	}{
		"A": {
			metrics:   Metrics{RevenueCents: 450000, COGSCents: 280000, ExpensesCents: 85000, NetProfitCents: 85000, MarginPercent: 18.89},
			inventory: 100000,
		},
		"B": {
			metrics:   Metrics{RevenueCents: 240000, COGSCents: 120000, ExpensesCents: 44000, NetProfitCents: 76000, MarginPercent: 31.67},
			inventory: 180000,
		},
	}
	if len(body.ByProduct) != len(wantProducts) {
		t.Fatalf("by_product count = %d, want %d", len(body.ByProduct), len(wantProducts))
	}
	for _, item := range body.ByProduct {
		want, ok := wantProducts[item.SKU]
		if !ok {
			t.Fatalf("unexpected product SKU %q in by_product", item.SKU)
		}
		assertMetrics(t, "product "+item.SKU, item.Metrics, want.metrics)
		if item.InventoryValueCents != want.inventory {
			t.Fatalf("product %s inventory_value_cents = %d, want %d", item.SKU, item.InventoryValueCents, want.inventory)
		}
	}

	wantMarketplaces := map[string]Metrics{
		"ozon": {RevenueCents: 540000, COGSCents: 300000, ExpensesCents: 99000, NetProfitCents: 141000, MarginPercent: 26.11},
		"wb":   {RevenueCents: 150000, COGSCents: 100000, ExpensesCents: 30000, NetProfitCents: 20000, MarginPercent: 13.33},
	}
	if len(body.ByMarketplace) != len(wantMarketplaces) {
		t.Fatalf("by_marketplace count = %d, want %d", len(body.ByMarketplace), len(wantMarketplaces))
	}
	for _, item := range body.ByMarketplace {
		want, ok := wantMarketplaces[item.Marketplace]
		if !ok {
			t.Fatalf("unexpected marketplace %q in by_marketplace", item.Marketplace)
		}
		assertMetrics(t, "marketplace "+item.Marketplace, item.Metrics, want)
	}

	wantExpenses := []struct {
		category string
		amount   int64
	}{
		{category: "commission", amount: 69000},
		{category: "logistics", amount: 27000},
		{category: "ads", amount: 33000},
	}
	if len(body.ExpenseStructure) != len(wantExpenses) {
		t.Fatalf("expense_structure count = %d, want %d", len(body.ExpenseStructure), len(wantExpenses))
	}
	for index, want := range wantExpenses {
		got := body.ExpenseStructure[index]
		if got.Category != want.category || got.AmountCents != want.amount {
			t.Fatalf("expense_structure[%d] = %+v, want category %s amount %d", index, got, want.category, want.amount)
		}
	}
}

func TestSaleOverStockRejectedWithoutPartialWrite(t *testing.T) {
	server := newAnalyticsServer(t)
	productID := productIDBySKU(t, server, "B")

	status, body := postJSON(t, server, "/api/sales", map[string]any{
		"product_id":       productID,
		"marketplace":      "ozon",
		"qty":              99,
		"unit_price_cents": 100000,
		"sold_at":          "2026-12-10",
		"commission_cents": 1000,
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("POST /api/sales status = %d, want %d (body %s)", status, http.StatusUnprocessableEntity, body)
	}

	var problem errorBody
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if problem.Error.Code != "insufficient_stock" {
		t.Fatalf("error code = %q, want insufficient_stock", problem.Error.Code)
	}
	if problem.Error.Details.ProductID != productID || problem.Error.Details.RequestedQty != 99 || problem.Error.Details.AvailableQty != 3 {
		t.Fatalf("error details = %+v, want product %d requested 99 available 3", problem.Error.Details, productID)
	}

	var journal salesJournalBody
	if status := getJSON(t, server, "/api/sales?from=2026-12-10&to=2026-12-10", &journal); status != http.StatusOK {
		t.Fatalf("GET /api/sales status = %d, want %d", status, http.StatusOK)
	}
	if len(journal.Sales) != 0 {
		t.Fatalf("sales journal contains %d entries after failed sale, want 0", len(journal.Sales))
	}

	var dashboard dashboardBody
	if status := getJSON(t, server, "/api/dashboard", &dashboard); status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}
	assertMetrics(t, "kpi after failed sale", dashboard.KPI.Metrics, Metrics{
		RevenueCents:   690000,
		COGSCents:      400000,
		ExpensesCents:  129000,
		NetProfitCents: 161000,
		MarginPercent:  23.33,
	})
}

func TestSalesFilterSingleDay(t *testing.T) {
	server := newAnalyticsServer(t)

	var journal salesJournalBody
	if status := getJSON(t, server, "/api/sales?from=2026-12-06&to=2026-12-06", &journal); status != http.StatusOK {
		t.Fatalf("GET /api/sales status = %d, want %d", status, http.StatusOK)
	}
	if len(journal.Sales) != 1 {
		t.Fatalf("sales count = %d, want 1", len(journal.Sales))
	}
	sale := journal.Sales[0]
	if sale.Marketplace != "wb" || sale.SoldAt != "2026-12-06" || sale.Qty != 1 {
		t.Fatalf("sale = %+v, want wb sale on 2026-12-06 with qty 1", sale)
	}
	if journal.From != "2026-12-06" || journal.To != "2026-12-06" {
		t.Fatalf("journal period = %s..%s, want 2026-12-06..2026-12-06", journal.From, journal.To)
	}
}

func TestPurchaseAndSaleRecalculateDashboard(t *testing.T) {
	server := newAnalyticsServer(t)
	productID := productIDBySKU(t, server, "B")

	status, body := postJSON(t, server, "/api/purchases", map[string]any{
		"product_id":      productID,
		"qty":             2,
		"unit_cost_cents": 50000,
		"received_at":     "2026-12-08",
	})
	if status != http.StatusCreated {
		t.Fatalf("POST /api/purchases status = %d, want %d (body %s)", status, http.StatusCreated, body)
	}

	var afterPurchase dashboardBody
	if status := getJSON(t, server, "/api/dashboard", &afterPurchase); status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}
	if afterPurchase.KPI.InventoryValueCents != 380000 {
		t.Fatalf("inventory_value_cents after purchase = %d, want 380000", afterPurchase.KPI.InventoryValueCents)
	}

	status, body = postJSON(t, server, "/api/sales", map[string]any{
		"product_id":       productID,
		"marketplace":      "wb",
		"qty":              1,
		"unit_price_cents": 200000,
		"sold_at":          "2026-12-09",
		"commission_cents": 10000,
	})
	if status != http.StatusCreated {
		t.Fatalf("POST /api/sales status = %d, want %d (body %s)", status, http.StatusCreated, body)
	}

	var dashboard dashboardBody
	if status := getJSON(t, server, "/api/dashboard", &dashboard); status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}
	assertMetrics(t, "kpi after purchase and sale", dashboard.KPI.Metrics, Metrics{
		RevenueCents:   890000,
		COGSCents:      460000,
		ExpensesCents:  139000,
		NetProfitCents: 291000,
		MarginPercent:  32.7,
	})
	if dashboard.KPI.InventoryValueCents != 320000 {
		t.Fatalf("inventory_value_cents after sale = %d, want 320000", dashboard.KPI.InventoryValueCents)
	}

	var inventory inventoryBody
	if status := getJSON(t, server, "/api/inventory?as_of=2026-12-31", &inventory); status != http.StatusOK {
		t.Fatalf("GET /api/inventory status = %d, want %d", status, http.StatusOK)
	}
	if inventory.TotalQty != 5 || inventory.TotalValueCents != 320000 {
		t.Fatalf("inventory totals = qty %d value %d, want qty 5 value 320000", inventory.TotalQty, inventory.TotalValueCents)
	}
}
