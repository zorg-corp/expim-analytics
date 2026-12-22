package analytics

import (
	"fmt"
	"time"
)

const (
	SeedYear  = 2026
	SeedMonth = 12
)

func SeedPeriod() (string, string) {
	start := time.Date(SeedYear, time.Month(SeedMonth), 1, 0, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, -1)
	return start.Format(dateLayout), end.Format(dateLayout)
}

type SeedProduct struct {
	SKU  string
	Name string
}

type SeedLot struct {
	ProductSKU    string
	Qty           int64
	UnitCostCents int64
	ReceivedAt    string
}

type SeedExpense struct {
	Category    ExpenseCategory
	AmountCents int64
}

type SeedSale struct {
	ProductSKU     string
	Marketplace    Marketplace
	Qty            int64
	UnitPriceCents int64
	SoldAt         string
	Expenses       []SeedExpense
}

type SeedData struct {
	Products []SeedProduct
	Lots     []SeedLot
	Sales    []SeedSale
}

func DefaultSeed() SeedData {
	day := func(number int) string {
		return fmt.Sprintf("%04d-%02d-%02d", SeedYear, SeedMonth, number)
	}

	return SeedData{
		Products: []SeedProduct{
			{SKU: "A", Name: "Товар А"},
			{SKU: "B", Name: "Товар Б"},
		},
		Lots: []SeedLot{
			{ProductSKU: "A", Qty: 1, UnitCostCents: 80000, ReceivedAt: day(1)},
			{ProductSKU: "A", Qty: 3, UnitCostCents: 100000, ReceivedAt: day(3)},
			{ProductSKU: "B", Qty: 5, UnitCostCents: 60000, ReceivedAt: day(4)},
		},
		Sales: []SeedSale{
			{
				ProductSKU:     "A",
				Marketplace:    MarketplaceOzon,
				Qty:            2,
				UnitPriceCents: 150000,
				SoldAt:         day(5),
				Expenses: []SeedExpense{
					{Category: ExpenseCommission, AmountCents: 30000},
					{Category: ExpenseLogistics, AmountCents: 10000},
					{Category: ExpenseAds, AmountCents: 15000},
				},
			},
			{
				ProductSKU:     "A",
				Marketplace:    MarketplaceWB,
				Qty:            1,
				UnitPriceCents: 150000,
				SoldAt:         day(6),
				Expenses: []SeedExpense{
					{Category: ExpenseCommission, AmountCents: 15000},
					{Category: ExpenseLogistics, AmountCents: 5000},
					{Category: ExpenseAds, AmountCents: 10000},
				},
			},
			{
				ProductSKU:     "B",
				Marketplace:    MarketplaceOzon,
				Qty:            2,
				UnitPriceCents: 120000,
				SoldAt:         day(7),
				Expenses: []SeedExpense{
					{Category: ExpenseCommission, AmountCents: 24000},
					{Category: ExpenseLogistics, AmountCents: 12000},
					{Category: ExpenseAds, AmountCents: 8000},
				},
			},
		},
	}
}
