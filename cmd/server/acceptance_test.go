package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	_ "modernc.org/sqlite"
)

var acceptanceBinary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "expim-acceptance-")
	if err != nil {
		fmt.Fprintf(os.Stderr, "create acceptance temp dir: %v\n", err)
		os.Exit(1)
	}
	acceptanceBinary = filepath.Join(dir, "server")
	build := exec.Command("go", "build", "-o", acceptanceBinary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		fmt.Fprintf(os.Stderr, "build acceptance binary: %v\n%s", err, output)
		_ = os.RemoveAll(dir)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type acceptanceMetrics struct {
	RevenueCents   int64   `json:"revenue_cents"`
	COGSCents      int64   `json:"cogs_cents"`
	ExpensesCents  int64   `json:"expenses_cents"`
	NetProfitCents int64   `json:"net_profit_cents"`
	MarginPercent  float64 `json:"margin_percent"`
}

type acceptanceDashboard struct {
	From string `json:"from"`
	To   string `json:"to"`
	KPI  struct {
		acceptanceMetrics
		InventoryValueCents int64 `json:"inventory_value_cents"`
	} `json:"kpi"`
	ByProduct []struct {
		acceptanceMetrics
		ProductID           int64  `json:"product_id"`
		SKU                 string `json:"sku"`
		Name                string `json:"name"`
		InventoryValueCents int64  `json:"inventory_value_cents"`
	} `json:"by_product"`
	ByMarketplace []struct {
		acceptanceMetrics
		Marketplace string `json:"marketplace"`
	} `json:"by_marketplace"`
	ExpenseStructure []struct {
		Category    string `json:"category"`
		AmountCents int64  `json:"amount_cents"`
	} `json:"expense_structure"`
}

type acceptanceProducts struct {
	Products []struct {
		ID   int64  `json:"id"`
		SKU  string `json:"sku"`
		Name string `json:"name"`
	} `json:"products"`
}

type acceptanceInventory struct {
	AsOf            string `json:"as_of"`
	TotalQty        int64  `json:"total_qty"`
	TotalValueCents int64  `json:"total_value_cents"`
	Products        []struct {
		ProductID  int64  `json:"product_id"`
		SKU        string `json:"sku"`
		Name       string `json:"name"`
		Qty        int64  `json:"qty"`
		ValueCents int64  `json:"value_cents"`
		Lots       []struct {
			LotID               int64  `json:"lot_id"`
			ReceivedAt          string `json:"received_at"`
			Qty                 int64  `json:"qty"`
			RemainingQty        int64  `json:"remaining_qty"`
			UnitCostCents       int64  `json:"unit_cost_cents"`
			RemainingValueCents int64  `json:"remaining_value_cents"`
		} `json:"lots"`
	} `json:"products"`
}

type acceptanceInventoryWant struct {
	qty      int64
	value    int64
	lotQty   int64
	lotCost  int64
	lotValue int64
}

type acceptancePurchases struct {
	From      string `json:"from"`
	To        string `json:"to"`
	Purchases []struct {
		ID                  int64  `json:"id"`
		ProductID           int64  `json:"product_id"`
		SKU                 string `json:"sku"`
		ProductName         string `json:"product_name"`
		Qty                 int64  `json:"qty"`
		UnitCostCents       int64  `json:"unit_cost_cents"`
		TotalCents          int64  `json:"total_cents"`
		ReceivedAt          string `json:"received_at"`
		RemainingQty        int64  `json:"remaining_qty"`
		RemainingValueCents int64  `json:"remaining_value_cents"`
	} `json:"purchases"`
}

type acceptanceSales struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Sales []struct {
		ID             int64   `json:"id"`
		ProductID      int64   `json:"product_id"`
		SKU            string  `json:"sku"`
		ProductName    string  `json:"product_name"`
		Marketplace    string  `json:"marketplace"`
		Qty            int64   `json:"qty"`
		UnitPriceCents int64   `json:"unit_price_cents"`
		SoldAt         string  `json:"sold_at"`
		RevenueCents   int64   `json:"revenue_cents"`
		COGSCents      int64   `json:"cogs_cents"`
		ExpensesCents  int64   `json:"expenses_cents"`
		NetProfitCents int64   `json:"net_profit_cents"`
		MarginPercent  float64 `json:"margin_percent"`
		Allocations    []struct {
			LotID         int64 `json:"lot_id"`
			Qty           int64 `json:"qty"`
			UnitCostCents int64 `json:"unit_cost_cents"`
			CostCents     int64 `json:"cost_cents"`
		} `json:"allocations"`
		Expenses []struct {
			Category    string `json:"category"`
			AmountCents int64  `json:"amount_cents"`
		} `json:"expenses"`
	} `json:"sales"`
}

type acceptanceErrorDetails struct {
	ProductID    int64  `json:"product_id"`
	RequestedQty int64  `json:"requested_qty"`
	AvailableQty int64  `json:"available_qty"`
	Field        string `json:"field"`
}

type acceptanceErrorResponse struct {
	Error struct {
		Code    string                 `json:"code"`
		Message string                 `json:"message"`
		Details acceptanceErrorDetails `json:"details"`
	} `json:"error"`
}

type acceptanceServer struct {
	baseURL string
	stop    func()
}

func startAcceptanceServer(t *testing.T, dbPath string) *acceptanceServer {
	t.Helper()

	addr := freeAcceptanceAddr(t)
	cmd := exec.Command(acceptanceBinary, "--addr", addr, "--db", dbPath)
	cmd.Dir = t.TempDir()
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start server: %v", err)
	}

	wait := make(chan error, 1)
	go func() {
		wait <- cmd.Wait()
	}()

	stopped := false
	stop := func() {
		if stopped {
			return
		}
		stopped = true
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case err := <-wait:
			if err != nil {
				t.Errorf("server exited with error: %v; stderr: %s", err, stderr.String())
			}
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			<-wait
			t.Errorf("server did not stop gracefully; stderr: %s", stderr.String())
		}
	}
	t.Cleanup(stop)

	baseURL := "http://" + addr
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := client.Get(baseURL + "/api/health")
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return &acceptanceServer{baseURL: baseURL, stop: stop}
			}
		}
		time.Sleep(50 * time.Millisecond)
	}

	stop()
	t.Fatalf("server did not become ready; stderr: %s", stderr.String())
	return nil
}

func freeAcceptanceAddr(t *testing.T) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen on ephemeral port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatalf("close ephemeral listener: %v", err)
	}
	return addr
}

func acceptanceRequest(t *testing.T, client *http.Client, method, url string, payload any) (int, http.Header, []byte) {
	t.Helper()

	var body io.Reader
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			t.Fatalf("%s %s marshal payload: %v", method, url, err)
		}
		body = bytes.NewReader(data)
	}
	request, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatalf("%s %s build request: %v", method, url, err)
	}
	request.Header.Set("Accept", "application/json")
	if payload != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	resp, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s request: %v", method, url, err)
	}
	defer func() {
		_ = resp.Body.Close()
	}()
	responseBody, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("%s %s read body: %v", method, url, err)
	}
	return resp.StatusCode, resp.Header, responseBody
}

func acceptanceGetJSON(t *testing.T, client *http.Client, url string, target any) (int, http.Header) {
	t.Helper()

	status, headers, body := acceptanceRequest(t, client, http.MethodGet, url, nil)
	if err := json.Unmarshal(body, target); err != nil {
		t.Fatalf("GET %s decode: %v (body %s)", url, err, body)
	}
	return status, headers
}

func acceptancePostJSON(t *testing.T, client *http.Client, url string, payload any) (int, []byte) {
	t.Helper()

	status, _, body := acceptanceRequest(t, client, http.MethodPost, url, payload)
	return status, body
}

func acceptanceDecodeError(t *testing.T, body []byte) acceptanceErrorResponse {
	t.Helper()

	var decoded acceptanceErrorResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		t.Fatalf("decode error body: %v (body %s)", err, body)
	}
	if decoded.Error.Code == "" || decoded.Error.Message == "" {
		t.Fatalf("error payload is missing code or message: %s", body)
	}
	return decoded
}

func acceptanceAssertJSONContentType(t *testing.T, path string, headers http.Header) {
	t.Helper()

	if contentType := headers.Get("Content-Type"); !strings.HasPrefix(contentType, "application/json") {
		t.Fatalf("%s Content-Type = %q, want application/json", path, contentType)
	}
}

func acceptanceAssertMetrics(t *testing.T, name string, got, want acceptanceMetrics) {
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

func acceptanceProductID(t *testing.T, products acceptanceProducts, sku string) int64 {
	t.Helper()

	for _, product := range products.Products {
		if product.SKU == sku {
			return product.ID
		}
	}
	t.Fatalf("product with SKU %q not found", sku)
	return 0
}

func acceptanceFetchDashboard(t *testing.T, client *http.Client, baseURL string) acceptanceDashboard {
	t.Helper()

	var report acceptanceDashboard
	status, headers := acceptanceGetJSON(t, client, baseURL+"/api/dashboard", &report)
	if status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertJSONContentType(t, "/api/dashboard", headers)
	return report
}

func acceptanceAssertSeedDashboard(t *testing.T, report acceptanceDashboard) {
	t.Helper()

	if report.From != "2026-12-01" || report.To != "2026-12-31" {
		t.Fatalf("dashboard period = %s..%s, want 2026-12-01..2026-12-31", report.From, report.To)
	}
	acceptanceAssertMetrics(t, "seed kpi", report.KPI.acceptanceMetrics, acceptanceMetrics{
		RevenueCents:   690000,
		COGSCents:      400000,
		ExpensesCents:  129000,
		NetProfitCents: 161000,
		MarginPercent:  23.33,
	})
	if report.KPI.InventoryValueCents != 280000 {
		t.Fatalf("seed inventory_value_cents = %d, want 280000", report.KPI.InventoryValueCents)
	}

	if len(report.ByProduct) != 2 {
		t.Fatalf("by_product count = %d, want 2", len(report.ByProduct))
	}
	wantProducts := map[string]struct {
		metrics   acceptanceMetrics
		inventory int64
	}{
		"A": {
			metrics:   acceptanceMetrics{RevenueCents: 450000, COGSCents: 280000, ExpensesCents: 85000, NetProfitCents: 85000, MarginPercent: 18.89},
			inventory: 100000,
		},
		"B": {
			metrics:   acceptanceMetrics{RevenueCents: 240000, COGSCents: 120000, ExpensesCents: 44000, NetProfitCents: 76000, MarginPercent: 31.67},
			inventory: 180000,
		},
	}
	for _, product := range report.ByProduct {
		want, ok := wantProducts[product.SKU]
		if !ok {
			t.Fatalf("unexpected product SKU %q in by_product", product.SKU)
		}
		acceptanceAssertMetrics(t, "product "+product.SKU, product.acceptanceMetrics, want.metrics)
		if product.InventoryValueCents != want.inventory {
			t.Fatalf("product %s inventory_value_cents = %d, want %d", product.SKU, product.InventoryValueCents, want.inventory)
		}
	}

	if len(report.ByMarketplace) != 2 {
		t.Fatalf("by_marketplace count = %d, want 2", len(report.ByMarketplace))
	}
	wantMarketplaces := map[string]acceptanceMetrics{
		"ozon": {RevenueCents: 540000, COGSCents: 300000, ExpensesCents: 99000, NetProfitCents: 141000, MarginPercent: 26.11},
		"wb":   {RevenueCents: 150000, COGSCents: 100000, ExpensesCents: 30000, NetProfitCents: 20000, MarginPercent: 13.33},
	}
	for _, marketplace := range report.ByMarketplace {
		want, ok := wantMarketplaces[marketplace.Marketplace]
		if !ok {
			t.Fatalf("unexpected marketplace %q in by_marketplace", marketplace.Marketplace)
		}
		acceptanceAssertMetrics(t, "marketplace "+marketplace.Marketplace, marketplace.acceptanceMetrics, want)
	}

	wantExpenses := []struct {
		category string
		amount   int64
	}{
		{category: "commission", amount: 69000},
		{category: "logistics", amount: 27000},
		{category: "ads", amount: 33000},
	}
	if len(report.ExpenseStructure) != len(wantExpenses) {
		t.Fatalf("expense_structure count = %d, want %d", len(report.ExpenseStructure), len(wantExpenses))
	}
	for index, want := range wantExpenses {
		got := report.ExpenseStructure[index]
		if got.Category != want.category || got.AmountCents != want.amount {
			t.Fatalf("expense_structure[%d] = %+v, want category %s amount %d", index, got, want.category, want.amount)
		}
	}
}

func acceptanceAssertSeedInventory(t *testing.T, report acceptanceInventory) {
	t.Helper()

	if report.AsOf != "2026-12-31" {
		t.Fatalf("inventory as_of = %q, want 2026-12-31", report.AsOf)
	}
	if report.TotalQty != 4 || report.TotalValueCents != 280000 {
		t.Fatalf("inventory totals = qty %d value %d, want qty 4 value 280000", report.TotalQty, report.TotalValueCents)
	}
	if len(report.Products) != 2 {
		t.Fatalf("inventory products count = %d, want 2", len(report.Products))
	}
	want := map[string]acceptanceInventoryWant{
		"A": {qty: 1, value: 100000, lotQty: 1, lotCost: 100000, lotValue: 100000},
		"B": {qty: 3, value: 180000, lotQty: 3, lotCost: 60000, lotValue: 180000},
	}
	for _, product := range report.Products {
		expected, ok := want[product.SKU]
		if !ok {
			t.Fatalf("unexpected product SKU %q in inventory", product.SKU)
		}
		if product.Qty != expected.qty || product.ValueCents != expected.value {
			t.Fatalf("inventory product %s = qty %d value %d, want qty %d value %d", product.SKU, product.Qty, product.ValueCents, expected.qty, expected.value)
		}
		if len(product.Lots) != 1 {
			t.Fatalf("inventory product %s lots = %d, want 1", product.SKU, len(product.Lots))
		}
		lot := product.Lots[0]
		if lot.RemainingQty != expected.lotQty || lot.UnitCostCents != expected.lotCost || lot.RemainingValueCents != expected.lotValue {
			t.Fatalf("inventory product %s lot = %+v, want remaining %d cost %d value %d", product.SKU, lot, expected.lotQty, expected.lotCost, expected.lotValue)
		}
	}
}

func TestAcceptanceGetEndpointsContractAndCodes(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "analytics.db")
	server := startAcceptanceServer(t, dbPath)
	client := &http.Client{Timeout: 5 * time.Second}

	status, headers, body := acceptanceRequest(t, client, http.MethodGet, server.baseURL+"/api/health", nil)
	if status != http.StatusOK {
		t.Fatalf("GET /api/health status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertJSONContentType(t, "/api/health", headers)
	var health struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(body, &health); err != nil {
		t.Fatalf("decode /api/health: %v", err)
	}
	if health.Status != "ok" {
		t.Fatalf("health status = %q, want ok", health.Status)
	}

	var products acceptanceProducts
	status, headers = acceptanceGetJSON(t, client, server.baseURL+"/api/products", &products)
	if status != http.StatusOK {
		t.Fatalf("GET /api/products status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertJSONContentType(t, "/api/products", headers)
	if len(products.Products) != 2 {
		t.Fatalf("products count = %d, want 2", len(products.Products))
	}
	for _, product := range products.Products {
		if product.ID <= 0 || product.SKU == "" || product.Name == "" {
			t.Fatalf("product payload is incomplete: %+v", product)
		}
	}
	if acceptanceProductID(t, products, "A") == acceptanceProductID(t, products, "B") {
		t.Fatalf("seed products A and B share the same id")
	}

	var dashboard acceptanceDashboard
	status, headers = acceptanceGetJSON(t, client, server.baseURL+"/api/dashboard", &dashboard)
	if status != http.StatusOK {
		t.Fatalf("GET /api/dashboard status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertJSONContentType(t, "/api/dashboard", headers)
	if dashboard.From != "2026-12-01" || dashboard.To != "2026-12-31" {
		t.Fatalf("dashboard period = %s..%s, want 2026-12-01..2026-12-31", dashboard.From, dashboard.To)
	}
	if len(dashboard.ByProduct) != 2 || len(dashboard.ByMarketplace) != 2 || len(dashboard.ExpenseStructure) != 3 {
		t.Fatalf("dashboard breakdowns are incomplete: products %d marketplaces %d expenses %d", len(dashboard.ByProduct), len(dashboard.ByMarketplace), len(dashboard.ExpenseStructure))
	}

	var inventory acceptanceInventory
	status, headers = acceptanceGetJSON(t, client, server.baseURL+"/api/inventory?as_of=2026-12-31", &inventory)
	if status != http.StatusOK {
		t.Fatalf("GET /api/inventory status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertJSONContentType(t, "/api/inventory", headers)
	if inventory.AsOf != "2026-12-31" || inventory.TotalQty != 4 || len(inventory.Products) != 2 {
		t.Fatalf("inventory payload is incomplete: as_of %q qty %d products %d", inventory.AsOf, inventory.TotalQty, len(inventory.Products))
	}

	var purchases acceptancePurchases
	status, headers = acceptanceGetJSON(t, client, server.baseURL+"/api/purchases?from=2026-12-01&to=2026-12-31", &purchases)
	if status != http.StatusOK {
		t.Fatalf("GET /api/purchases status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertJSONContentType(t, "/api/purchases", headers)
	if purchases.From != "2026-12-01" || purchases.To != "2026-12-31" || len(purchases.Purchases) != 3 {
		t.Fatalf("purchases payload is incomplete: period %s..%s count %d", purchases.From, purchases.To, len(purchases.Purchases))
	}
	for _, purchase := range purchases.Purchases {
		if purchase.ID <= 0 || purchase.ProductID <= 0 || purchase.SKU == "" || purchase.ProductName == "" {
			t.Fatalf("purchase entry is incomplete: %+v", purchase)
		}
		if purchase.TotalCents != purchase.Qty*purchase.UnitCostCents {
			t.Fatalf("purchase %d total_cents = %d, want %d", purchase.ID, purchase.TotalCents, purchase.Qty*purchase.UnitCostCents)
		}
	}

	var sales acceptanceSales
	status, headers = acceptanceGetJSON(t, client, server.baseURL+"/api/sales?from=2026-12-01&to=2026-12-31", &sales)
	if status != http.StatusOK {
		t.Fatalf("GET /api/sales status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertJSONContentType(t, "/api/sales", headers)
	if sales.From != "2026-12-01" || sales.To != "2026-12-31" || len(sales.Sales) != 3 {
		t.Fatalf("sales payload is incomplete: period %s..%s count %d", sales.From, sales.To, len(sales.Sales))
	}
	for _, sale := range sales.Sales {
		if sale.ID <= 0 || sale.ProductID <= 0 || sale.SKU == "" || sale.ProductName == "" {
			t.Fatalf("sale entry is incomplete: %+v", sale)
		}
		if sale.RevenueCents != sale.Qty*sale.UnitPriceCents {
			t.Fatalf("sale %d revenue_cents = %d, want %d", sale.ID, sale.RevenueCents, sale.Qty*sale.UnitPriceCents)
		}
		if sale.NetProfitCents != sale.RevenueCents-sale.COGSCents-sale.ExpensesCents {
			t.Fatalf("sale %d net_profit_cents = %d, want revenue-cogs-expenses", sale.ID, sale.NetProfitCents)
		}
		var allocated int64
		for _, allocation := range sale.Allocations {
			allocated += allocation.Qty
			if allocation.CostCents != allocation.Qty*allocation.UnitCostCents {
				t.Fatalf("sale %d allocation cost_cents = %d, want %d", sale.ID, allocation.CostCents, allocation.Qty*allocation.UnitCostCents)
			}
		}
		if allocated != sale.Qty {
			t.Fatalf("sale %d allocated qty = %d, want %d", sale.ID, allocated, sale.Qty)
		}
		if len(sale.Expenses) == 0 {
			t.Fatalf("sale %d expenses are missing", sale.ID)
		}
	}

	var singleDay acceptanceSales
	status, _ = acceptanceGetJSON(t, client, server.baseURL+"/api/sales?from=2026-12-06&to=2026-12-06", &singleDay)
	if status != http.StatusOK || len(singleDay.Sales) != 1 {
		t.Fatalf("inclusive sales filter returned status %d with %d entries, want status 200 with 1 entry", status, len(singleDay.Sales))
	}
	if singleDay.Sales[0].Marketplace != "wb" || singleDay.Sales[0].SoldAt != "2026-12-06" {
		t.Fatalf("inclusive sales filter returned %+v, want wb sale on 2026-12-06", singleDay.Sales[0])
	}

	var singleLot acceptancePurchases
	status, _ = acceptanceGetJSON(t, client, server.baseURL+"/api/purchases?from=2026-12-03&to=2026-12-03", &singleLot)
	if status != http.StatusOK || len(singleLot.Purchases) != 1 {
		t.Fatalf("inclusive purchases filter returned status %d with %d entries, want status 200 with 1 entry", status, len(singleLot.Purchases))
	}
	if singleLot.Purchases[0].Qty != 3 || singleLot.Purchases[0].UnitCostCents != 100000 {
		t.Fatalf("inclusive purchases filter returned %+v, want lot 3x100000", singleLot.Purchases[0])
	}

	status, _, body = acceptanceRequest(t, client, http.MethodGet, server.baseURL+"/api/unknown", nil)
	if status != http.StatusNotFound {
		t.Fatalf("GET /api/unknown status = %d, want %d", status, http.StatusNotFound)
	}
	if problem := acceptanceDecodeError(t, body); problem.Error.Code != "not_found" {
		t.Fatalf("GET /api/unknown error code = %q, want not_found", problem.Error.Code)
	}

	status, _, body = acceptanceRequest(t, client, http.MethodPost, server.baseURL+"/api/dashboard", map[string]any{})
	if status != http.StatusMethodNotAllowed {
		t.Fatalf("POST /api/dashboard status = %d, want %d", status, http.StatusMethodNotAllowed)
	}
	if problem := acceptanceDecodeError(t, body); problem.Error.Code != "method_not_allowed" {
		t.Fatalf("POST /api/dashboard error code = %q, want method_not_allowed", problem.Error.Code)
	}

	status, _, body = acceptanceRequest(t, client, http.MethodGet, server.baseURL+"/api/dashboard?from=2026-13-01", nil)
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("GET /api/dashboard with invalid period status = %d, want %d", status, http.StatusUnprocessableEntity)
	}
	if problem := acceptanceDecodeError(t, body); problem.Error.Code != "validation_error" {
		t.Fatalf("invalid period error code = %q, want validation_error", problem.Error.Code)
	}

	status, body = acceptancePostJSON(t, client, server.baseURL+"/api/purchases", map[string]any{
		"product_id":      1,
		"qty":             1,
		"unit_cost_cents": 1000,
		"received_at":     "2026-12-08",
		"unexpected":      true,
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("POST /api/purchases with unknown field status = %d, want %d", status, http.StatusUnprocessableEntity)
	}
	if problem := acceptanceDecodeError(t, body); problem.Error.Code != "validation_error" {
		t.Fatalf("unknown field error code = %q, want validation_error", problem.Error.Code)
	}

	status, body = acceptancePostJSON(t, client, server.baseURL+"/api/sales", map[string]any{
		"product_id":       1,
		"marketplace":      "amazon",
		"qty":              1,
		"unit_price_cents": 1000,
		"sold_at":          "2026-12-08",
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("POST /api/sales with invalid marketplace status = %d, want %d", status, http.StatusUnprocessableEntity)
	}
	if problem := acceptanceDecodeError(t, body); problem.Error.Code != "validation_error" || problem.Error.Details.Field != "marketplace" {
		t.Fatalf("invalid marketplace error = %+v, want validation_error on marketplace", problem.Error)
	}

	productB := acceptanceProductID(t, products, "B")
	status, body = acceptancePostJSON(t, client, server.baseURL+"/api/sales", map[string]any{
		"product_id":       productB,
		"marketplace":      "ozon",
		"qty":              99,
		"unit_price_cents": 100000,
		"sold_at":          "2026-12-10",
		"commission_cents": 1000,
	})
	if status != http.StatusUnprocessableEntity {
		t.Fatalf("POST /api/sales over stock status = %d, want %d", status, http.StatusUnprocessableEntity)
	}
	problem := acceptanceDecodeError(t, body)
	if problem.Error.Code != "insufficient_stock" {
		t.Fatalf("over stock error code = %q, want insufficient_stock", problem.Error.Code)
	}
	if problem.Error.Details.ProductID != productB || problem.Error.Details.RequestedQty != 99 || problem.Error.Details.AvailableQty != 3 {
		t.Fatalf("over stock details = %+v, want product %d requested 99 available 3", problem.Error.Details, productB)
	}
	var afterFailure acceptanceSales
	status, _ = acceptanceGetJSON(t, client, server.baseURL+"/api/sales?from=2026-12-10&to=2026-12-10", &afterFailure)
	if status != http.StatusOK || len(afterFailure.Sales) != 0 {
		t.Fatalf("failed sale left %d journal entries, want 0", len(afterFailure.Sales))
	}

	status, body = acceptancePostJSON(t, client, server.baseURL+"/api/purchases", map[string]any{
		"product_id":      productB,
		"qty":             1,
		"unit_cost_cents": 50000,
		"received_at":     "2026-12-08",
	})
	if status != http.StatusCreated {
		t.Fatalf("POST /api/purchases status = %d, want %d (body %s)", status, http.StatusCreated, body)
	}
	var createdPurchase struct {
		Purchase struct {
			ID            int64  `json:"id"`
			ProductID     int64  `json:"product_id"`
			Qty           int64  `json:"qty"`
			UnitCostCents int64  `json:"unit_cost_cents"`
			TotalCents    int64  `json:"total_cents"`
			ReceivedAt    string `json:"received_at"`
		} `json:"purchase"`
	}
	if err := json.Unmarshal(body, &createdPurchase); err != nil {
		t.Fatalf("decode created purchase: %v", err)
	}
	if createdPurchase.Purchase.ProductID != productB || createdPurchase.Purchase.Qty != 1 || createdPurchase.Purchase.UnitCostCents != 50000 || createdPurchase.Purchase.TotalCents != 50000 || createdPurchase.Purchase.ReceivedAt != "2026-12-08" {
		t.Fatalf("created purchase = %+v, want B 1x50000 on 2026-12-08", createdPurchase.Purchase)
	}

	dashboard = acceptanceFetchDashboard(t, client, server.baseURL)
	if dashboard.KPI.InventoryValueCents != 330000 {
		t.Fatalf("inventory_value_cents after purchase = %d, want 330000", dashboard.KPI.InventoryValueCents)
	}

	status, body = acceptancePostJSON(t, client, server.baseURL+"/api/sales", map[string]any{
		"product_id":       productB,
		"marketplace":      "wb",
		"qty":              1,
		"unit_price_cents": 200000,
		"sold_at":          "2026-12-09",
		"commission_cents": 10000,
	})
	if status != http.StatusCreated {
		t.Fatalf("POST /api/sales status = %d, want %d (body %s)", status, http.StatusCreated, body)
	}

	dashboard = acceptanceFetchDashboard(t, client, server.baseURL)
	acceptanceAssertMetrics(t, "kpi after purchase and sale", dashboard.KPI.acceptanceMetrics, acceptanceMetrics{
		RevenueCents:   890000,
		COGSCents:      460000,
		ExpensesCents:  139000,
		NetProfitCents: 291000,
		MarginPercent:  32.7,
	})
	if dashboard.KPI.InventoryValueCents != 270000 {
		t.Fatalf("inventory_value_cents after sale = %d, want 270000", dashboard.KPI.InventoryValueCents)
	}
}

func TestAcceptanceSeedOracleIdempotentAcrossRestarts(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "analytics.db")
	client := &http.Client{Timeout: 5 * time.Second}

	first := startAcceptanceServer(t, dbPath)
	firstDashboard := acceptanceFetchDashboard(t, client, first.baseURL)
	acceptanceAssertSeedDashboard(t, firstDashboard)

	var firstInventory acceptanceInventory
	status, _ := acceptanceGetJSON(t, client, first.baseURL+"/api/inventory?as_of=2026-12-31", &firstInventory)
	if status != http.StatusOK {
		t.Fatalf("GET /api/inventory status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertSeedInventory(t, firstInventory)

	var firstProducts acceptanceProducts
	status, _ = acceptanceGetJSON(t, client, first.baseURL+"/api/products", &firstProducts)
	if status != http.StatusOK || len(firstProducts.Products) != 2 {
		t.Fatalf("first run products = status %d count %d, want status 200 count 2", status, len(firstProducts.Products))
	}
	var firstPurchases acceptancePurchases
	status, _ = acceptanceGetJSON(t, client, first.baseURL+"/api/purchases?from=2026-12-01&to=2026-12-31", &firstPurchases)
	if status != http.StatusOK || len(firstPurchases.Purchases) != 3 {
		t.Fatalf("first run purchases = status %d count %d, want status 200 count 3", status, len(firstPurchases.Purchases))
	}
	var firstSales acceptanceSales
	status, _ = acceptanceGetJSON(t, client, first.baseURL+"/api/sales?from=2026-12-01&to=2026-12-31", &firstSales)
	if status != http.StatusOK || len(firstSales.Sales) != 3 {
		t.Fatalf("first run sales = status %d count %d, want status 200 count 3", status, len(firstSales.Sales))
	}
	first.stop()

	second := startAcceptanceServer(t, dbPath)
	secondDashboard := acceptanceFetchDashboard(t, client, second.baseURL)
	acceptanceAssertSeedDashboard(t, secondDashboard)
	if !reflect.DeepEqual(firstDashboard, secondDashboard) {
		t.Fatalf("dashboard changed after restart: first %+v second %+v", firstDashboard, secondDashboard)
	}

	var secondInventory acceptanceInventory
	status, _ = acceptanceGetJSON(t, client, second.baseURL+"/api/inventory?as_of=2026-12-31", &secondInventory)
	if status != http.StatusOK {
		t.Fatalf("GET /api/inventory after restart status = %d, want %d", status, http.StatusOK)
	}
	acceptanceAssertSeedInventory(t, secondInventory)
	if !reflect.DeepEqual(firstInventory, secondInventory) {
		t.Fatalf("inventory changed after restart: first %+v second %+v", firstInventory, secondInventory)
	}

	var secondProducts acceptanceProducts
	status, _ = acceptanceGetJSON(t, client, second.baseURL+"/api/products", &secondProducts)
	if status != http.StatusOK || !reflect.DeepEqual(firstProducts, secondProducts) {
		t.Fatalf("products changed after restart: status %d first %+v second %+v", status, firstProducts, secondProducts)
	}
	var secondPurchases acceptancePurchases
	status, _ = acceptanceGetJSON(t, client, second.baseURL+"/api/purchases?from=2026-12-01&to=2026-12-31", &secondPurchases)
	if status != http.StatusOK || !reflect.DeepEqual(firstPurchases, secondPurchases) {
		t.Fatalf("purchases changed after restart: status %d first %+v second %+v", status, firstPurchases, secondPurchases)
	}
	var secondSales acceptanceSales
	status, _ = acceptanceGetJSON(t, client, second.baseURL+"/api/sales?from=2026-12-01&to=2026-12-31", &secondSales)
	if status != http.StatusOK || !reflect.DeepEqual(firstSales, secondSales) {
		t.Fatalf("sales changed after restart: status %d first %+v second %+v", status, firstSales, secondSales)
	}
}

func TestAcceptanceEmbeddedSPAFromBinary(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "analytics.db")
	server := startAcceptanceServer(t, dbPath)
	client := &http.Client{Timeout: 5 * time.Second}

	status, headers, body := acceptanceRequest(t, client, http.MethodGet, server.baseURL+"/", nil)
	if status != http.StatusOK {
		t.Fatalf("GET / status = %d, want %d", status, http.StatusOK)
	}
	if contentType := headers.Get("Content-Type"); !strings.HasPrefix(contentType, "text/html") {
		t.Fatalf("GET / Content-Type = %q, want text/html", contentType)
	}
	page := string(body)
	for _, marker := range []string{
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
	} {
		if !strings.Contains(page, marker) {
			t.Fatalf("served index.html is missing mount point %s", marker)
		}
	}

	external := regexp.MustCompile(`https?://`)
	if external.MatchString(page) {
		t.Fatalf("served index.html references an external resource: %s", external.FindString(page))
	}
	if strings.Contains(page, `href="//`) || strings.Contains(page, `src="//`) {
		t.Fatalf("served index.html references a protocol-relative external resource")
	}

	assets := []struct {
		path        string
		contentType string
	}{
		{path: "/styles.css", contentType: "text/css"},
		{path: "/app.js", contentType: "text/javascript"},
		{path: "/api.js", contentType: "text/javascript"},
		{path: "/money.js", contentType: "text/javascript"},
	}
	for _, asset := range assets {
		status, headers, body := acceptanceRequest(t, client, http.MethodGet, server.baseURL+asset.path, nil)
		if status != http.StatusOK {
			t.Fatalf("GET %s status = %d, want %d", asset.path, status, http.StatusOK)
		}
		if contentType := headers.Get("Content-Type"); !strings.HasPrefix(contentType, asset.contentType) {
			t.Fatalf("GET %s Content-Type = %q, want prefix %q", asset.path, contentType, asset.contentType)
		}
		if len(body) == 0 {
			t.Fatalf("GET %s returned empty body", asset.path)
		}
		if external.MatchString(string(body)) {
			t.Fatalf("GET %s references an external resource", asset.path)
		}
	}
}

func TestAcceptanceReportQueriesOnBuiltDatabase(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "analytics.db")
	server := startAcceptanceServer(t, dbPath)
	server.stop()

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open seeded database: %v", err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Errorf("close seeded database: %v", err)
		}
	})

	statements := acceptanceReportStatements(t)
	if len(statements) != 2 {
		t.Fatalf("docs/report-queries.sql statements = %d, want 2", len(statements))
	}

	var revenue, cogs, expenses, profit int64
	var margin float64
	if err := db.QueryRowContext(t.Context(), statements[0]).Scan(&revenue, &cogs, &expenses, &profit, &margin); err != nil {
		t.Fatalf("execute KPI report query: %v", err)
	}
	if revenue != 690000 || cogs != 400000 || expenses != 129000 || profit != 161000 {
		t.Fatalf("KPI report query = revenue %d cogs %d expenses %d profit %d, want 690000/400000/129000/161000", revenue, cogs, expenses, profit)
	}
	if math.Abs(margin-23.33) > 0.005 {
		t.Fatalf("KPI report margin = %v, want 23.33", margin)
	}

	want := map[string]acceptanceMetrics{
		"A|ozon": {RevenueCents: 300000, COGSCents: 180000, ExpensesCents: 55000, NetProfitCents: 65000, MarginPercent: 21.67},
		"A|wb":   {RevenueCents: 150000, COGSCents: 100000, ExpensesCents: 30000, NetProfitCents: 20000, MarginPercent: 13.33},
		"B|ozon": {RevenueCents: 240000, COGSCents: 120000, ExpensesCents: 44000, NetProfitCents: 76000, MarginPercent: 31.67},
	}

	rows, err := db.QueryContext(t.Context(), statements[1])
	if err != nil {
		t.Fatalf("execute profitability report query: %v", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	found := 0
	for rows.Next() {
		var sku, productName, marketplace string
		var item acceptanceMetrics
		if err := rows.Scan(&sku, &productName, &marketplace, &item.RevenueCents, &item.COGSCents, &item.ExpensesCents, &item.NetProfitCents, &item.MarginPercent); err != nil {
			t.Fatalf("scan profitability row: %v", err)
		}
		key := sku + "|" + marketplace
		expected, ok := want[key]
		if !ok {
			t.Fatalf("unexpected profitability row %s (%s)", key, productName)
		}
		acceptanceAssertMetrics(t, key, item, expected)
		found++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate profitability rows: %v", err)
	}
	if found != len(want) {
		t.Fatalf("profitability rows = %d, want %d", found, len(want))
	}
}

func acceptanceReportStatements(t *testing.T) []string {
	t.Helper()

	body, err := os.ReadFile(filepath.Join(acceptanceRepoRoot(t), "docs", "report-queries.sql"))
	if err != nil {
		t.Fatalf("read docs/report-queries.sql: %v", err)
	}
	statements := make([]string, 0, 2)
	for _, part := range strings.Split(string(body), ";") {
		statement := strings.TrimSpace(part)
		if statement != "" {
			statements = append(statements, statement)
		}
	}
	return statements
}

func acceptanceRepoRoot(t *testing.T) string {
	t.Helper()

	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("resolve acceptance test location")
	}
	return filepath.Dir(filepath.Dir(filepath.Dir(file)))
}
