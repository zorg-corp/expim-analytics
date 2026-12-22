package sqlite

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"expim-analytics/internal/analytics"
)

func TestArchitectureDocumentation(t *testing.T) {
	doc := readRepositoryFile(t, filepath.Join("docs", "architecture.md"))

	if !strings.Contains(doc, "```mermaid") {
		t.Fatal("docs/architecture.md must contain Mermaid diagrams")
	}

	for _, table := range []string{
		"app_meta",
		"schema_migrations",
		"products",
		"marketplace_sku_map",
		"purchase_lots",
		"sales",
		"returns",
		"sale_allocations",
		"expenses",
		"financial_operations",
		"marketplace_documents",
		"sync_state",
	} {
		if !strings.Contains(doc, "CREATE TABLE IF NOT EXISTS "+table) {
			t.Fatalf("docs/architecture.md must contain DDL for %s", table)
		}
	}

	for _, section := range []string{"Идемпотентность", "Ретро", "Расширяемость"} {
		if !strings.Contains(doc, section) {
			t.Fatalf("docs/architecture.md must contain %q section", section)
		}
	}
}

func TestOperationsAndQADocumentation(t *testing.T) {
	doc := readRepositoryFile(t, filepath.Join("docs", "operations-and-qa.md"))

	for _, phrase := range []string{"40 с", "CI/CD", "ИИ-агент"} {
		if !strings.Contains(doc, phrase) {
			t.Fatalf("docs/operations-and-qa.md must mention %q", phrase)
		}
	}

	lower := strings.ToLower(doc)
	for _, risk := range []string{"возврат", "спп", "хранени", "налог"} {
		if !strings.Contains(lower, risk) {
			t.Fatalf("docs/operations-and-qa.md must describe risk %q", risk)
		}
	}
}

type expectedProfitability struct {
	revenueCents  int64
	cogsCents     int64
	expensesCents int64
	profitCents   int64
	marginPercent float64
}

func TestReportQueriesOnSeedDatabase(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "analytics.db"))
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
	if err := NewStore(db).Seed(ctx, analytics.DefaultSeed()); err != nil {
		t.Fatalf("Seed() error: %v", err)
	}

	statements := reportStatements(t)
	if len(statements) != 2 {
		t.Fatalf("docs/report-queries.sql statements = %d, want 2", len(statements))
	}

	var revenue, cogs, expenses, profit int64
	var margin float64
	if err := db.sql.QueryRowContext(ctx, statements[0]).Scan(&revenue, &cogs, &expenses, &profit, &margin); err != nil {
		t.Fatalf("execute KPI query: %v", err)
	}
	assertCents(t, "KPI revenue_cents", revenue, 690000)
	assertCents(t, "KPI cogs_cents", cogs, 400000)
	assertCents(t, "KPI expenses_cents", expenses, 129000)
	assertCents(t, "KPI net_profit_cents", profit, 161000)
	assertMargin(t, "KPI margin_percent", margin, 23.33)

	want := map[string]expectedProfitability{
		"A|ozon": {revenueCents: 300000, cogsCents: 180000, expensesCents: 55000, profitCents: 65000, marginPercent: 21.67},
		"A|wb":   {revenueCents: 150000, cogsCents: 100000, expensesCents: 30000, profitCents: 20000, marginPercent: 13.33},
		"B|ozon": {revenueCents: 240000, cogsCents: 120000, expensesCents: 44000, profitCents: 76000, marginPercent: 31.67},
	}

	rows, err := db.sql.QueryContext(ctx, statements[1])
	if err != nil {
		t.Fatalf("execute profitability query: %v", err)
	}
	defer func() {
		_ = rows.Close()
	}()

	found := 0
	for rows.Next() {
		var sku, productName, marketplace string
		var item expectedProfitability
		if err := rows.Scan(&sku, &productName, &marketplace, &item.revenueCents, &item.cogsCents, &item.expensesCents, &item.profitCents, &item.marginPercent); err != nil {
			t.Fatalf("scan profitability row: %v", err)
		}
		key := sku + "|" + marketplace
		expected, ok := want[key]
		if !ok {
			t.Fatalf("unexpected profitability row %s (%s)", key, productName)
		}
		assertCents(t, key+" revenue_cents", item.revenueCents, expected.revenueCents)
		assertCents(t, key+" cogs_cents", item.cogsCents, expected.cogsCents)
		assertCents(t, key+" expenses_cents", item.expensesCents, expected.expensesCents)
		assertCents(t, key+" net_profit_cents", item.profitCents, expected.profitCents)
		assertMargin(t, key+" margin_percent", item.marginPercent, expected.marginPercent)
		found++
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("iterate profitability rows: %v", err)
	}
	if found != len(want) {
		t.Fatalf("profitability rows = %d, want %d", found, len(want))
	}
}

func TestReadmeLaunchCommands(t *testing.T) {
	readme := readRepositoryFile(t, "README.md")
	makefile := readRepositoryFile(t, "Makefile")

	targets := make(map[string]bool)
	for _, match := range regexp.MustCompile(`(?m)^([a-z][a-z0-9-]*):`).FindAllStringSubmatch(makefile, -1) {
		targets[match[1]] = true
	}

	used := regexp.MustCompile(`make ([a-z][a-z0-9-]*)`).FindAllStringSubmatch(readme, -1)
	if len(used) == 0 {
		t.Fatal("README.md must document make commands")
	}

	hasRun := false
	for _, match := range used {
		target := match[1]
		if !targets[target] {
			t.Fatalf("README.md references missing Makefile target %q", target)
		}
		if target == "run" {
			hasRun = true
		}
	}
	if !hasRun {
		t.Fatal("README.md must document make run")
	}

	for _, command := range []string{"npm run", "npm test"} {
		if strings.Contains(readme, command) {
			t.Fatalf("README.md must not instruct %q", command)
		}
	}
}

func readRepositoryFile(t *testing.T, path string) string {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("..", "..", "..", path))
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(body)
}

func reportStatements(t *testing.T) []string {
	t.Helper()
	body := readRepositoryFile(t, filepath.Join("docs", "report-queries.sql"))
	statements := make([]string, 0, 2)
	for _, part := range strings.Split(body, ";") {
		statement := strings.TrimSpace(part)
		if statement != "" {
			statements = append(statements, statement)
		}
	}
	return statements
}

func assertCents(t *testing.T, name string, got, want int64) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %d, want %d", name, got, want)
	}
}

func assertMargin(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 0.005 {
		t.Fatalf("%s = %.2f, want %.2f", name, got, want)
	}
}
