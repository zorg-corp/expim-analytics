package api

import (
	"context"
	"net/http"

	"expim-analytics/internal/analytics"
	"expim-analytics/internal/shared/apperr"
)

type Reports interface {
	Products(ctx context.Context) ([]analytics.Product, error)
	Dashboard(ctx context.Context, from, to string) (analytics.DashboardReport, error)
	Inventory(ctx context.Context, asOf string) (analytics.InventoryReport, error)
	Purchases(ctx context.Context, from, to string) (analytics.PurchasesJournal, error)
	Sales(ctx context.Context, from, to string) (analytics.SalesJournal, error)
}

type Commands interface {
	AddLot(ctx context.Context, lot analytics.NewLot) (analytics.Lot, error)
	AddSale(ctx context.Context, sale analytics.NewSale, expenses []analytics.NewExpense) (analytics.Sale, error)
}

type productDTO struct {
	ID   int64  `json:"id"`
	SKU  string `json:"sku"`
	Name string `json:"name"`
}

type productsResponse struct {
	Products []productDTO `json:"products"`
}

type purchaseDTO struct {
	ID               int64  `json:"id"`
	ProductID        int64  `json:"product_id"`
	Qty              int64  `json:"qty"`
	UnitCostCents    int64  `json:"unit_cost_cents"`
	TotalCents       int64  `json:"total_cents"`
	ReceivedAt       string `json:"received_at"`
	Supplier         string `json:"supplier"`
	ExternalDocument string `json:"external_document"`
}

type purchaseResponse struct {
	Purchase purchaseDTO `json:"purchase"`
}

type saleDTO struct {
	ID             int64  `json:"id"`
	ProductID      int64  `json:"product_id"`
	Marketplace    string `json:"marketplace"`
	Qty            int64  `json:"qty"`
	UnitPriceCents int64  `json:"unit_price_cents"`
	SoldAt         string `json:"sold_at"`
	RevenueCents   int64  `json:"revenue_cents"`
}

type saleResponse struct {
	Sale saleDTO `json:"sale"`
}

type createPurchaseRequest struct {
	ProductID        int64  `json:"product_id"`
	Qty              int64  `json:"qty"`
	UnitCostCents    int64  `json:"unit_cost_cents"`
	ReceivedAt       string `json:"received_at"`
	Supplier         string `json:"supplier"`
	ExternalDocument string `json:"external_document"`
}

type createSaleRequest struct {
	ProductID       int64  `json:"product_id"`
	Marketplace     string `json:"marketplace"`
	Qty             int64  `json:"qty"`
	UnitPriceCents  int64  `json:"unit_price_cents"`
	SoldAt          string `json:"sold_at"`
	CommissionCents int64  `json:"commission_cents"`
	LogisticsCents  int64  `json:"logistics_cents"`
	AdsCents        int64  `json:"ads_cents"`
	ExternalID      string `json:"external_id"`
}

func (s *server) handleProducts(w http.ResponseWriter, r *http.Request) {
	products, err := s.reports.Products(r.Context())
	if err != nil {
		respondError(w, err)
		return
	}
	list := make([]productDTO, 0, len(products))
	for _, product := range products {
		list = append(list, productDTO{ID: product.ID, SKU: product.SKU, Name: product.Name})
	}
	writeJSON(w, http.StatusOK, productsResponse{Products: list})
}

func (s *server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	report, err := s.reports.Dashboard(r.Context(), query.Get("from"), query.Get("to"))
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *server) handleInventory(w http.ResponseWriter, r *http.Request) {
	report, err := s.reports.Inventory(r.Context(), r.URL.Query().Get("as_of"))
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *server) handlePurchases(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	journal, err := s.reports.Purchases(r.Context(), query.Get("from"), query.Get("to"))
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, journal)
}

func (s *server) handleSales(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	journal, err := s.reports.Sales(r.Context(), query.Get("from"), query.Get("to"))
	if err != nil {
		respondError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, journal)
}

func (s *server) handleCreatePurchase(w http.ResponseWriter, r *http.Request) {
	var request createPurchaseRequest
	if err := decodeJSON(w, r, &request); err != nil {
		respondError(w, err)
		return
	}

	lot, err := s.commands.AddLot(r.Context(), analytics.NewLot{
		ProductID:        request.ProductID,
		Qty:              request.Qty,
		UnitCostCents:    request.UnitCostCents,
		ReceivedAt:       request.ReceivedAt,
		Supplier:         request.Supplier,
		ExternalDocument: request.ExternalDocument,
	})
	if err != nil {
		respondError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, purchaseResponse{Purchase: purchaseDTO{
		ID:               lot.ID,
		ProductID:        lot.ProductID,
		Qty:              lot.Qty,
		UnitCostCents:    lot.UnitCostCents,
		TotalCents:       lot.Qty * lot.UnitCostCents,
		ReceivedAt:       lot.ReceivedAt,
		Supplier:         lot.Supplier,
		ExternalDocument: lot.ExternalDocument,
	}})
}

func (s *server) handleCreateSale(w http.ResponseWriter, r *http.Request) {
	var request createSaleRequest
	if err := decodeJSON(w, r, &request); err != nil {
		respondError(w, err)
		return
	}

	for _, amount := range []struct {
		field string
		value int64
	}{
		{field: "commission_cents", value: request.CommissionCents},
		{field: "logistics_cents", value: request.LogisticsCents},
		{field: "ads_cents", value: request.AdsCents},
	} {
		if amount.value < 0 {
			respondError(w, apperr.Validation("invalid sale", map[string]any{"field": amount.field}))
			return
		}
	}

	expenses := make([]analytics.NewExpense, 0, 3)
	for _, item := range []struct {
		category analytics.ExpenseCategory
		amount   int64
	}{
		{category: analytics.ExpenseCommission, amount: request.CommissionCents},
		{category: analytics.ExpenseLogistics, amount: request.LogisticsCents},
		{category: analytics.ExpenseAds, amount: request.AdsCents},
	} {
		if item.amount == 0 {
			continue
		}
		expenses = append(expenses, analytics.NewExpense{
			Category:    item.category,
			AmountCents: item.amount,
		})
	}

	sale, err := s.commands.AddSale(r.Context(), analytics.NewSale{
		ProductID:      request.ProductID,
		Marketplace:    analytics.Marketplace(request.Marketplace),
		Qty:            request.Qty,
		UnitPriceCents: request.UnitPriceCents,
		SoldAt:         request.SoldAt,
		ExternalID:     request.ExternalID,
	}, expenses)
	if err != nil {
		respondError(w, err)
		return
	}

	writeJSON(w, http.StatusCreated, saleResponse{Sale: saleDTO{
		ID:             sale.ID,
		ProductID:      sale.ProductID,
		Marketplace:    string(sale.Marketplace),
		Qty:            sale.Qty,
		UnitPriceCents: sale.UnitPriceCents,
		SoldAt:         sale.SoldAt,
		RevenueCents:   sale.Qty * sale.UnitPriceCents,
	}})
}
