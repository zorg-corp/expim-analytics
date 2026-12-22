package web_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"expim-analytics/internal/analytics"
	"expim-analytics/internal/api"
	"expim-analytics/internal/storage/sqlite"
	"expim-analytics/internal/web"
)

type Metrics struct {
	RevenueCents   int64   `json:"revenue_cents"`
	COGSCents      int64   `json:"cogs_cents"`
	ExpensesCents  int64   `json:"expenses_cents"`
	NetProfitCents int64   `json:"net_profit_cents"`
	MarginPercent  float64 `json:"margin_percent"`
}

type dashboardResponse struct {
	KPI struct {
		Metrics
		InventoryValueCents int64 `json:"inventory_value_cents"`
	} `json:"kpi"`
}

type errorResponse struct {
	Error struct {
		Code    string `json:"code"`
		Details struct {
			RequestedQty int64 `json:"requested_qty"`
			AvailableQty int64 `json:"available_qty"`
		} `json:"details"`
	} `json:"error"`
}

type productsResponse struct {
	Products []struct {
		ID  int64  `json:"id"`
		SKU string `json:"sku"`
	} `json:"products"`
}

type purchasesResponse struct {
	Purchases []struct {
		ID            int64 `json:"id"`
		UnitCostCents int64 `json:"unit_cost_cents"`
		TotalCents    int64 `json:"total_cents"`
	} `json:"purchases"`
}

func newWebServer(t *testing.T) *httptest.Server {
	t.Helper()

	static, err := web.Handler()
	if err != nil {
		t.Fatalf("web.Handler() error: %v", err)
	}
	server := httptest.NewServer(static)
	t.Cleanup(server.Close)
	return server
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

	static, err := web.Handler()
	if err != nil {
		t.Fatalf("web.Handler() error: %v", err)
	}
	server := httptest.NewServer(api.New(api.Dependencies{
		Health:   analytics.NewHealth(db),
		Static:   static,
		Reports:  analytics.NewService(store),
		Commands: analytics.NewLedger(store),
	}))
	t.Cleanup(server.Close)
	return server
}

func getText(t *testing.T, server *httptest.Server, path string) (int, string, string) {
	t.Helper()

	resp, err := http.Get(server.URL + path)
	if err != nil {
		t.Fatalf("GET %s error: %v", path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("GET %s read body error: %v", path, err)
	}
	return resp.StatusCode, resp.Header.Get("Content-Type"), string(body)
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

func productIDBySKU(t *testing.T, server *httptest.Server, sku string) int64 {
	t.Helper()

	var body productsResponse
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

func TestStaticAssetsServed(t *testing.T) {
	server := newWebServer(t)

	tests := []struct {
		name        string
		path        string
		contentType string
	}{
		{name: "index page", path: "/", contentType: "text/html"},
		{name: "stylesheet", path: "/styles.css", contentType: "text/css"},
		{name: "entry module", path: "/app.js", contentType: "text/javascript"},
		{name: "api module", path: "/api.js", contentType: "text/javascript"},
		{name: "money module", path: "/money.js", contentType: "text/javascript"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, contentType, body := getText(t, server, tt.path)
			if status != http.StatusOK {
				t.Fatalf("GET %s status = %d, want %d", tt.path, status, http.StatusOK)
			}
			if !strings.HasPrefix(contentType, tt.contentType) {
				t.Fatalf("GET %s Content-Type = %q, want prefix %q", tt.path, contentType, tt.contentType)
			}
			if body == "" {
				t.Fatalf("GET %s returned empty body", tt.path)
			}
		})
	}
}

func TestIndexMountPoints(t *testing.T) {
	server := newWebServer(t)

	status, _, body := getText(t, server, "/")
	if status != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", status, http.StatusOK)
	}

	mountPoints := []string{
		`id="kpi-cards"`,
		`id="product-breakdown-body"`,
		`id="marketplace-breakdown-body"`,
		`id="expense-structure"`,
		`id="inventory-body"`,
		`id="purchases-journal-body"`,
		`id="sales-journal-body"`,
		`id="period-form"`,
		`id="purchase-form"`,
		`id="sale-form"`,
	}
	for _, marker := range mountPoints {
		if !strings.Contains(body, marker) {
			t.Fatalf("index page is missing mount point %s", marker)
		}
	}
}

func TestPurchaseFormRublesToKopecks(t *testing.T) {
	server := newAnalyticsServer(t)

	_, _, moneyScript := getText(t, server, "/money.js")
	if !strings.Contains(moneyScript, "export function rublesToCents") {
		t.Fatalf("money.js does not expose rublesToCents")
	}
	if !strings.Contains(moneyScript, "BigInt") {
		t.Fatalf("money.js does not convert ruble input without floating point")
	}

	_, _, page := getText(t, server, "/")
	if !strings.Contains(page, `id="purchase-unit-cost"`) || !strings.Contains(page, "data-money") {
		t.Fatalf("purchase form is missing ruble money input")
	}
	_, _, appScript := getText(t, server, "/app.js")
	if !strings.Contains(appScript, "rublesToCents(") || !strings.Contains(appScript, "unit_cost_cents: unitCost") {
		t.Fatalf("purchase form does not convert ruble input into kopecks before POST")
	}

	productID := productIDBySKU(t, server, "B")
	status, body := postJSON(t, server, "/api/purchases", map[string]any{
		"product_id":      productID,
		"qty":             2,
		"unit_cost_cents": 123456,
		"received_at":     "2026-12-08",
	})
	if status != http.StatusCreated {
		t.Fatalf("POST /api/purchases status = %d, want %d (body %s)", status, http.StatusCreated, body)
	}

	var journal purchasesResponse
	if status := getJSON(t, server, "/api/purchases?from=2026-12-08&to=2026-12-08", &journal); status != http.StatusOK {
		t.Fatalf("GET /api/purchases status = %d, want %d", status, http.StatusOK)
	}
	if len(journal.Purchases) != 1 {
		t.Fatalf("purchases count = %d, want 1", len(journal.Purchases))
	}
	purchase := journal.Purchases[0]
	if purchase.UnitCostCents != 123456 || purchase.TotalCents != 246912 {
		t.Fatalf("purchase unit_cost_cents/total_cents = %d/%d, want 123456/246912", purchase.UnitCostCents, purchase.TotalCents)
	}
}

func TestSaleFormUpdatesKPIAndHandlesInsufficientStock(t *testing.T) {
	server := newAnalyticsServer(t)
	productID := productIDBySKU(t, server, "B")

	status, body := postJSON(t, server, "/api/sales", map[string]any{
		"product_id":       productID,
		"marketplace":      "wb",
		"qty":              99,
		"unit_price_cents": 200000,
		"sold_at":          "2026-12-09",
		"commission_cents": 10000,
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("POST /api/sales over stock status = %d, want %d (body %s)", status, http.StatusUnprocessableEntity, body)
	}
	var problem errorResponse
	if err := json.Unmarshal(body, &problem); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if problem.Error.Code != "insufficient_stock" {
		t.Fatalf("error code = %q, want insufficient_stock", problem.Error.Code)
	}
	if problem.Error.Details.RequestedQty != 99 || problem.Error.Details.AvailableQty != 3 {
		t.Fatalf("error details = %+v, want requested 99 available 3", problem.Error.Details)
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

	var dashboard dashboardResponse
	if status := getJSON(t, server, "/api/dashboard", &dashboard); status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}
	want := Metrics{
		RevenueCents:   890000,
		COGSCents:      460000,
		ExpensesCents:  139000,
		NetProfitCents: 291000,
		MarginPercent:  32.7,
	}
	got := dashboard.KPI.Metrics
	if got.RevenueCents != want.RevenueCents || got.COGSCents != want.COGSCents || got.ExpensesCents != want.ExpensesCents || got.NetProfitCents != want.NetProfitCents {
		t.Fatalf("kpi after sale = %+v, want %+v", got, want)
	}
	if math.Abs(got.MarginPercent-want.MarginPercent) > 0.001 {
		t.Fatalf("margin_percent after sale = %v, want %v", got.MarginPercent, want.MarginPercent)
	}
	if dashboard.KPI.InventoryValueCents != 220000 {
		t.Fatalf("inventory_value_cents after sale = %d, want 220000", dashboard.KPI.InventoryValueCents)
	}

	_, _, appScript := getText(t, server, "/app.js")
	for _, marker := range []string{"insufficient_stock", "available_qty", "Недостаточно остатка"} {
		if !strings.Contains(appScript, marker) {
			t.Fatalf("app.js does not render insufficient_stock error: missing %q", marker)
		}
	}
}
