package analytics

import (
	"context"

	"expim-analytics/internal/shared/apperr"
)

type Metrics struct {
	RevenueCents   int64   `json:"revenue_cents"`
	COGSCents      int64   `json:"cogs_cents"`
	ExpensesCents  int64   `json:"expenses_cents"`
	NetProfitCents int64   `json:"net_profit_cents"`
	MarginPercent  float64 `json:"margin_percent"`
}

type KPISummary struct {
	Metrics
	InventoryValueCents int64 `json:"inventory_value_cents"`
}

type ProductBreakdown struct {
	ProductID int64  `json:"product_id"`
	SKU       string `json:"sku"`
	Name      string `json:"name"`
	Metrics
	InventoryValueCents int64 `json:"inventory_value_cents"`
}

type MarketplaceBreakdown struct {
	Marketplace Marketplace `json:"marketplace"`
	Metrics
}

type ExpenseCategoryTotal struct {
	Category    ExpenseCategory `json:"category"`
	AmountCents int64           `json:"amount_cents"`
}

type DashboardReport struct {
	From             string                 `json:"from"`
	To               string                 `json:"to"`
	KPI              KPISummary             `json:"kpi"`
	ByProduct        []ProductBreakdown     `json:"by_product"`
	ByMarketplace    []MarketplaceBreakdown `json:"by_marketplace"`
	ExpenseStructure []ExpenseCategoryTotal `json:"expense_structure"`
}

type InventoryLot struct {
	LotID               int64  `json:"lot_id"`
	ReceivedAt          string `json:"received_at"`
	Qty                 int64  `json:"qty"`
	RemainingQty        int64  `json:"remaining_qty"`
	UnitCostCents       int64  `json:"unit_cost_cents"`
	RemainingValueCents int64  `json:"remaining_value_cents"`
}

type InventoryProduct struct {
	ProductID  int64          `json:"product_id"`
	SKU        string         `json:"sku"`
	Name       string         `json:"name"`
	Qty        int64          `json:"qty"`
	ValueCents int64          `json:"value_cents"`
	Lots       []InventoryLot `json:"lots"`
}

type InventoryReport struct {
	AsOf            string             `json:"as_of"`
	TotalQty        int64              `json:"total_qty"`
	TotalValueCents int64              `json:"total_value_cents"`
	Products        []InventoryProduct `json:"products"`
}

type PurchaseJournalEntry struct {
	ID                  int64  `json:"id"`
	ProductID           int64  `json:"product_id"`
	SKU                 string `json:"sku"`
	ProductName         string `json:"product_name"`
	Qty                 int64  `json:"qty"`
	UnitCostCents       int64  `json:"unit_cost_cents"`
	TotalCents          int64  `json:"total_cents"`
	ReceivedAt          string `json:"received_at"`
	Supplier            string `json:"supplier"`
	ExternalDocument    string `json:"external_document"`
	RemainingQty        int64  `json:"remaining_qty"`
	RemainingValueCents int64  `json:"remaining_value_cents"`
}

type PurchasesJournal struct {
	From      string                 `json:"from"`
	To        string                 `json:"to"`
	Purchases []PurchaseJournalEntry `json:"purchases"`
}

type AllocationEntry struct {
	LotID         int64 `json:"lot_id"`
	Qty           int64 `json:"qty"`
	UnitCostCents int64 `json:"unit_cost_cents"`
	CostCents     int64 `json:"cost_cents"`
}

type ExpenseEntry struct {
	Category    ExpenseCategory `json:"category"`
	AmountCents int64           `json:"amount_cents"`
}

type SaleJournalEntry struct {
	ID             int64             `json:"id"`
	ProductID      int64             `json:"product_id"`
	SKU            string            `json:"sku"`
	ProductName    string            `json:"product_name"`
	Marketplace    Marketplace       `json:"marketplace"`
	Qty            int64             `json:"qty"`
	UnitPriceCents int64             `json:"unit_price_cents"`
	SoldAt         string            `json:"sold_at"`
	RevenueCents   int64             `json:"revenue_cents"`
	COGSCents      int64             `json:"cogs_cents"`
	ExpensesCents  int64             `json:"expenses_cents"`
	NetProfitCents int64             `json:"net_profit_cents"`
	MarginPercent  float64           `json:"margin_percent"`
	Allocations    []AllocationEntry `json:"allocations"`
	Expenses       []ExpenseEntry    `json:"expenses"`
}

type SalesJournal struct {
	From  string             `json:"from"`
	To    string             `json:"to"`
	Sales []SaleJournalEntry `json:"sales"`
}

type Service struct {
	store Store
}

func NewService(store Store) *Service {
	return &Service{store: store}
}

func (s *Service) Products(ctx context.Context) ([]Product, error) {
	return s.store.Repositories().Products.List(ctx)
}

func (s *Service) Dashboard(ctx context.Context, from, to string) (DashboardReport, error) {
	from, to, err := normalizePeriod(from, to)
	if err != nil {
		return DashboardReport{}, err
	}

	var report DashboardReport
	err = s.store.InTransaction(ctx, func(ctx context.Context, repos Repositories) error {
		built, err := buildDashboard(ctx, repos, from, to)
		if err != nil {
			return err
		}
		report = built
		return nil
	})
	if err != nil {
		return DashboardReport{}, err
	}
	return report, nil
}

func (s *Service) Inventory(ctx context.Context, asOf string) (InventoryReport, error) {
	asOf, err := normalizeAsOf(asOf)
	if err != nil {
		return InventoryReport{}, err
	}

	var report InventoryReport
	err = s.store.InTransaction(ctx, func(ctx context.Context, repos Repositories) error {
		built, err := buildInventory(ctx, repos, asOf)
		if err != nil {
			return err
		}
		report = built
		return nil
	})
	if err != nil {
		return InventoryReport{}, err
	}
	return report, nil
}

func (s *Service) Purchases(ctx context.Context, from, to string) (PurchasesJournal, error) {
	from, to, err := normalizePeriod(from, to)
	if err != nil {
		return PurchasesJournal{}, err
	}

	var journal PurchasesJournal
	err = s.store.InTransaction(ctx, func(ctx context.Context, repos Repositories) error {
		built, err := buildPurchasesJournal(ctx, repos, from, to)
		if err != nil {
			return err
		}
		journal = built
		return nil
	})
	if err != nil {
		return PurchasesJournal{}, err
	}
	return journal, nil
}

func (s *Service) Sales(ctx context.Context, from, to string) (SalesJournal, error) {
	from, to, err := normalizePeriod(from, to)
	if err != nil {
		return SalesJournal{}, err
	}

	var journal SalesJournal
	err = s.store.InTransaction(ctx, func(ctx context.Context, repos Repositories) error {
		built, err := buildSalesJournal(ctx, repos, from, to)
		if err != nil {
			return err
		}
		journal = built
		return nil
	})
	if err != nil {
		return SalesJournal{}, err
	}
	return journal, nil
}

func buildDashboard(ctx context.Context, repos Repositories, from, to string) (DashboardReport, error) {
	products, err := repos.Products.List(ctx)
	if err != nil {
		return DashboardReport{}, err
	}
	lots, err := repos.Lots.List(ctx)
	if err != nil {
		return DashboardReport{}, err
	}
	salesUpTo, err := repos.Sales.ListRange(ctx, "", to)
	if err != nil {
		return DashboardReport{}, err
	}
	returnsUpTo, err := repos.Returns.ListRange(ctx, "", to)
	if err != nil {
		return DashboardReport{}, err
	}
	allocations, err := repos.Allocations.ListBySaleRange(ctx, from, to)
	if err != nil {
		return DashboardReport{}, err
	}
	expenses, err := repos.Expenses.ListRange(ctx, from, to)
	if err != nil {
		return DashboardReport{}, err
	}
	batches, err := snapshotAt(lots, salesUpTo, returnsUpTo, to)
	if err != nil {
		return DashboardReport{}, err
	}

	salesByID := make(map[int64]Sale, len(salesUpTo))
	for _, sale := range salesUpTo {
		salesByID[sale.ID] = sale
	}
	cogsBySale := make(map[int64]int64, len(allocations))
	for _, allocation := range allocations {
		cogsBySale[allocation.SaleID] += allocation.Qty * allocation.UnitCostCents
	}

	productMetrics := make(map[int64]*Metrics, len(products))
	for _, product := range products {
		productMetrics[product.ID] = &Metrics{}
	}
	marketplaceMetrics := map[Marketplace]*Metrics{
		MarketplaceOzon: {},
		MarketplaceWB:   {},
	}
	total := &Metrics{}

	for _, sale := range salesUpTo {
		if sale.SoldAt < from {
			continue
		}
		revenue := sale.Qty * sale.UnitPriceCents
		cogs := cogsBySale[sale.ID]
		total.RevenueCents += revenue
		total.COGSCents += cogs
		if metrics, ok := productMetrics[sale.ProductID]; ok {
			metrics.RevenueCents += revenue
			metrics.COGSCents += cogs
		}
		if metrics, ok := marketplaceMetrics[sale.Marketplace]; ok {
			metrics.RevenueCents += revenue
			metrics.COGSCents += cogs
		}
	}

	expenseTotals := make(map[ExpenseCategory]int64)
	for _, expense := range expenses {
		total.ExpensesCents += expense.AmountCents
		expenseTotals[expense.Category] += expense.AmountCents

		productID := expense.ProductID
		if productID == 0 {
			if sale, ok := salesByID[expense.SaleID]; ok {
				productID = sale.ProductID
			}
		}
		if metrics, ok := productMetrics[productID]; ok {
			metrics.ExpensesCents += expense.AmountCents
		}
		if metrics, ok := marketplaceMetrics[expenseMarketplace(expense, salesByID)]; ok {
			metrics.ExpensesCents += expense.AmountCents
		}
	}

	finalizeMetrics(total)

	inventoryValue, inventoryByProduct := inventorySummary(batches)
	report := DashboardReport{
		From: from,
		To:   to,
		KPI: KPISummary{
			Metrics:             *total,
			InventoryValueCents: inventoryValue,
		},
		ByProduct:        make([]ProductBreakdown, 0, len(products)),
		ByMarketplace:    make([]MarketplaceBreakdown, 0, len(marketplaceMetrics)),
		ExpenseStructure: make([]ExpenseCategoryTotal, 0, len(expenseTotals)),
	}

	for _, product := range products {
		metrics := *productMetrics[product.ID]
		finalizeMetrics(&metrics)
		report.ByProduct = append(report.ByProduct, ProductBreakdown{
			ProductID:           product.ID,
			SKU:                 product.SKU,
			Name:                product.Name,
			Metrics:             metrics,
			InventoryValueCents: inventoryByProduct[product.ID],
		})
	}

	for _, marketplace := range []Marketplace{MarketplaceOzon, MarketplaceWB} {
		metrics := *marketplaceMetrics[marketplace]
		finalizeMetrics(&metrics)
		report.ByMarketplace = append(report.ByMarketplace, MarketplaceBreakdown{
			Marketplace: marketplace,
			Metrics:     metrics,
		})
	}

	for _, category := range expenseCategoryOrder() {
		amount := expenseTotals[category]
		if amount == 0 {
			continue
		}
		report.ExpenseStructure = append(report.ExpenseStructure, ExpenseCategoryTotal{
			Category:    category,
			AmountCents: amount,
		})
	}

	return report, nil
}

func buildInventory(ctx context.Context, repos Repositories, asOf string) (InventoryReport, error) {
	products, err := repos.Products.List(ctx)
	if err != nil {
		return InventoryReport{}, err
	}
	lots, err := repos.Lots.List(ctx)
	if err != nil {
		return InventoryReport{}, err
	}
	salesUpTo, err := repos.Sales.ListRange(ctx, "", asOf)
	if err != nil {
		return InventoryReport{}, err
	}
	returnsUpTo, err := repos.Returns.ListRange(ctx, "", asOf)
	if err != nil {
		return InventoryReport{}, err
	}
	batches, err := snapshotAt(lots, salesUpTo, returnsUpTo, asOf)
	if err != nil {
		return InventoryReport{}, err
	}

	byProduct := make(map[int64][]InventoryLot, len(products))
	for _, batch := range batches {
		if batch.remaining <= 0 {
			continue
		}
		byProduct[batch.productID] = append(byProduct[batch.productID], InventoryLot{
			LotID:               batch.lotID,
			ReceivedAt:          batch.receivedAt,
			Qty:                 batch.qty,
			RemainingQty:        batch.remaining,
			UnitCostCents:       batch.unitCost,
			RemainingValueCents: batch.remaining * batch.unitCost,
		})
	}

	report := InventoryReport{
		AsOf:     asOf,
		Products: make([]InventoryProduct, 0, len(products)),
	}
	for _, product := range products {
		productLots := byProduct[product.ID]
		if len(productLots) == 0 {
			continue
		}
		item := InventoryProduct{
			ProductID: product.ID,
			SKU:       product.SKU,
			Name:      product.Name,
			Lots:      productLots,
		}
		for _, lot := range productLots {
			item.Qty += lot.RemainingQty
			item.ValueCents += lot.RemainingValueCents
		}
		report.TotalQty += item.Qty
		report.TotalValueCents += item.ValueCents
		report.Products = append(report.Products, item)
	}
	return report, nil
}

func buildPurchasesJournal(ctx context.Context, repos Repositories, from, to string) (PurchasesJournal, error) {
	products, err := repos.Products.List(ctx)
	if err != nil {
		return PurchasesJournal{}, err
	}
	lots, err := repos.Lots.List(ctx)
	if err != nil {
		return PurchasesJournal{}, err
	}
	salesUpTo, err := repos.Sales.ListRange(ctx, "", to)
	if err != nil {
		return PurchasesJournal{}, err
	}
	returnsUpTo, err := repos.Returns.ListRange(ctx, "", to)
	if err != nil {
		return PurchasesJournal{}, err
	}
	batches, err := snapshotAt(lots, salesUpTo, returnsUpTo, to)
	if err != nil {
		return PurchasesJournal{}, err
	}

	remainingByLot := make(map[int64]int64, len(batches))
	for _, batch := range batches {
		if batch.lotID == 0 {
			continue
		}
		remainingByLot[batch.lotID] = batch.remaining
	}

	productNames := make(map[int64]Product, len(products))
	for _, product := range products {
		productNames[product.ID] = product
	}

	journal := PurchasesJournal{
		From:      from,
		To:        to,
		Purchases: make([]PurchaseJournalEntry, 0, len(lots)),
	}
	for _, lot := range lots {
		if lot.ReceivedAt < from || lot.ReceivedAt > to {
			continue
		}
		product, ok := productNames[lot.ProductID]
		if !ok {
			continue
		}
		remaining := remainingByLot[lot.ID]
		journal.Purchases = append(journal.Purchases, PurchaseJournalEntry{
			ID:                  lot.ID,
			ProductID:           lot.ProductID,
			SKU:                 product.SKU,
			ProductName:         product.Name,
			Qty:                 lot.Qty,
			UnitCostCents:       lot.UnitCostCents,
			TotalCents:          lot.Qty * lot.UnitCostCents,
			ReceivedAt:          lot.ReceivedAt,
			Supplier:            lot.Supplier,
			ExternalDocument:    lot.ExternalDocument,
			RemainingQty:        remaining,
			RemainingValueCents: remaining * lot.UnitCostCents,
		})
	}
	return journal, nil
}

func buildSalesJournal(ctx context.Context, repos Repositories, from, to string) (SalesJournal, error) {
	products, err := repos.Products.List(ctx)
	if err != nil {
		return SalesJournal{}, err
	}
	sales, err := repos.Sales.ListRange(ctx, from, to)
	if err != nil {
		return SalesJournal{}, err
	}
	allocations, err := repos.Allocations.ListBySaleRange(ctx, from, to)
	if err != nil {
		return SalesJournal{}, err
	}

	saleIDs := make([]int64, 0, len(sales))
	for _, sale := range sales {
		saleIDs = append(saleIDs, sale.ID)
	}
	expenses, err := repos.Expenses.ListForSales(ctx, saleIDs)
	if err != nil {
		return SalesJournal{}, err
	}

	productNames := make(map[int64]Product, len(products))
	for _, product := range products {
		productNames[product.ID] = product
	}

	allocationsBySale := make(map[int64][]AllocationEntry, len(sales))
	cogsBySale := make(map[int64]int64, len(sales))
	for _, allocation := range allocations {
		allocationsBySale[allocation.SaleID] = append(allocationsBySale[allocation.SaleID], AllocationEntry{
			LotID:         allocation.LotID,
			Qty:           allocation.Qty,
			UnitCostCents: allocation.UnitCostCents,
			CostCents:     allocation.Qty * allocation.UnitCostCents,
		})
		cogsBySale[allocation.SaleID] += allocation.Qty * allocation.UnitCostCents
	}

	expensesBySale := make(map[int64][]ExpenseEntry, len(sales))
	expenseTotals := make(map[int64]int64, len(sales))
	for _, expense := range expenses {
		expensesBySale[expense.SaleID] = append(expensesBySale[expense.SaleID], ExpenseEntry{
			Category:    expense.Category,
			AmountCents: expense.AmountCents,
		})
		expenseTotals[expense.SaleID] += expense.AmountCents
	}

	journal := SalesJournal{
		From:  from,
		To:    to,
		Sales: make([]SaleJournalEntry, 0, len(sales)),
	}
	for _, sale := range sales {
		product := productNames[sale.ProductID]
		revenue := sale.Qty * sale.UnitPriceCents
		cogs := cogsBySale[sale.ID]
		saleExpenses := expensesBySale[sale.ID]
		if saleExpenses == nil {
			saleExpenses = []ExpenseEntry{}
		}
		saleAllocations := allocationsBySale[sale.ID]
		if saleAllocations == nil {
			saleAllocations = []AllocationEntry{}
		}
		netProfit := revenue - cogs - expenseTotals[sale.ID]
		journal.Sales = append(journal.Sales, SaleJournalEntry{
			ID:             sale.ID,
			ProductID:      sale.ProductID,
			SKU:            product.SKU,
			ProductName:    product.Name,
			Marketplace:    sale.Marketplace,
			Qty:            sale.Qty,
			UnitPriceCents: sale.UnitPriceCents,
			SoldAt:         sale.SoldAt,
			RevenueCents:   revenue,
			COGSCents:      cogs,
			ExpensesCents:  expenseTotals[sale.ID],
			NetProfitCents: netProfit,
			MarginPercent:  marginPercent(netProfit, revenue),
			Allocations:    saleAllocations,
			Expenses:       saleExpenses,
		})
	}
	return journal, nil
}

func inventorySummary(batches []supplyBatch) (int64, map[int64]int64) {
	total := int64(0)
	byProduct := make(map[int64]int64)
	for _, batch := range batches {
		if batch.remaining <= 0 {
			continue
		}
		value := batch.remaining * batch.unitCost
		total += value
		byProduct[batch.productID] += value
	}
	return total, byProduct
}

func expenseMarketplace(expense Expense, salesByID map[int64]Sale) Marketplace {
	if expense.Marketplace != "" {
		return expense.Marketplace
	}
	if sale, ok := salesByID[expense.SaleID]; ok {
		return sale.Marketplace
	}
	return ""
}

func finalizeMetrics(metrics *Metrics) {
	metrics.NetProfitCents = metrics.RevenueCents - metrics.COGSCents - metrics.ExpensesCents
	metrics.MarginPercent = marginPercent(metrics.NetProfitCents, metrics.RevenueCents)
}

func marginPercent(netProfit, revenue int64) float64 {
	return float64(marginHundredths(netProfit, revenue)) / 100
}

func marginHundredths(netProfit, revenue int64) int64 {
	if revenue == 0 {
		return 0
	}
	numerator := netProfit * 10000
	sign := int64(1)
	if numerator < 0 {
		sign = -1
		numerator = -numerator
	}
	rounded := (2*numerator + revenue) / (2 * revenue)
	return sign * rounded
}

func expenseCategoryOrder() []ExpenseCategory {
	return []ExpenseCategory{
		ExpenseCommission,
		ExpenseLogistics,
		ExpenseAds,
		ExpenseStorage,
		ExpenseAcquiring,
		ExpenseOther,
	}
}

func normalizePeriod(from, to string) (string, string, error) {
	defaultFrom, defaultTo := SeedPeriod()
	if from == "" {
		from = defaultFrom
	}
	if to == "" {
		to = defaultTo
	}
	if !ValidDate(from) {
		return "", "", apperr.Validation("invalid period", map[string]any{"field": "from"})
	}
	if !ValidDate(to) {
		return "", "", apperr.Validation("invalid period", map[string]any{"field": "to"})
	}
	if from > to {
		return "", "", apperr.Validation("invalid period", map[string]any{"field": "to"})
	}
	return from, to, nil
}

func normalizeAsOf(asOf string) (string, error) {
	if asOf == "" {
		_, defaultTo := SeedPeriod()
		return defaultTo, nil
	}
	if !ValidDate(asOf) {
		return "", apperr.Validation("invalid as_of", map[string]any{"field": "as_of"})
	}
	return asOf, nil
}
