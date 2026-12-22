package analytics_test

import (
	"errors"
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"expim-analytics/internal/analytics"
)

func TestReplayRandomSequencesPreserveInvariants(t *testing.T) {
	for seed := int64(1); seed <= 25; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("seed_%d", seed), func(t *testing.T) {
			rng := rand.New(rand.NewSource(seed))
			lots, sales := randomJournal(rng)

			allocations, err := analytics.Replay(lots, sales, nil)
			if err != nil {
				t.Fatalf("Replay() error = %v", err)
			}
			assertJournalInvariants(t, lots, sales, allocations)

			shuffledLots := append([]analytics.Lot(nil), lots...)
			shuffledSales := append([]analytics.Sale(nil), sales...)
			shuffle := rand.New(rand.NewSource(seed + 1000))
			shuffle.Shuffle(len(shuffledLots), func(i, j int) {
				shuffledLots[i], shuffledLots[j] = shuffledLots[j], shuffledLots[i]
			})
			shuffle.Shuffle(len(shuffledSales), func(i, j int) {
				shuffledSales[i], shuffledSales[j] = shuffledSales[j], shuffledSales[i]
			})

			repeated, err := analytics.Replay(shuffledLots, shuffledSales, nil)
			if err != nil {
				t.Fatalf("Replay() shuffled error = %v", err)
			}
			if !reflect.DeepEqual(repeated, allocations) {
				t.Fatalf("Replay() shuffled = %+v, want %+v", repeated, allocations)
			}
		})
	}
}

func TestReplayStockBoundary(t *testing.T) {
	tests := []struct {
		name          string
		lots          []analytics.Lot
		sales         []analytics.Sale
		wantErr       bool
		want          []analytics.Allocation
		wantRequested int64
		wantAvailable int64
	}{
		{
			name: "exact quantity is allowed",
			lots: []analytics.Lot{
				{ID: 1, ProductID: 1, Qty: 5, UnitCostCents: 50000, ReceivedAt: "2026-12-01"},
			},
			sales: []analytics.Sale{
				{ID: 10, ProductID: 1, Qty: 5, UnitPriceCents: 100000, SoldAt: "2026-12-02"},
			},
			want: []analytics.Allocation{
				{SaleID: 10, LotID: 1, Qty: 5, UnitCostCents: 50000},
			},
		},
		{
			name: "one unit over stock is rejected",
			lots: []analytics.Lot{
				{ID: 1, ProductID: 1, Qty: 5, UnitCostCents: 50000, ReceivedAt: "2026-12-01"},
			},
			sales: []analytics.Sale{
				{ID: 10, ProductID: 1, Qty: 6, UnitPriceCents: 100000, SoldAt: "2026-12-02"},
			},
			wantErr:       true,
			wantRequested: 6,
			wantAvailable: 5,
		},
		{
			name: "exact remaining quantity after earlier sale is allowed",
			lots: []analytics.Lot{
				{ID: 1, ProductID: 1, Qty: 3, UnitCostCents: 10000, ReceivedAt: "2026-12-01"},
				{ID: 2, ProductID: 1, Qty: 2, UnitCostCents: 20000, ReceivedAt: "2026-12-01"},
			},
			sales: []analytics.Sale{
				{ID: 10, ProductID: 1, Qty: 2, UnitPriceCents: 100000, SoldAt: "2026-12-02"},
				{ID: 11, ProductID: 1, Qty: 3, UnitPriceCents: 100000, SoldAt: "2026-12-03"},
			},
			want: []analytics.Allocation{
				{SaleID: 10, LotID: 1, Qty: 2, UnitCostCents: 10000},
				{SaleID: 11, LotID: 1, Qty: 1, UnitCostCents: 10000},
				{SaleID: 11, LotID: 2, Qty: 2, UnitCostCents: 20000},
			},
		},
		{
			name: "one unit over remaining quantity is rejected",
			lots: []analytics.Lot{
				{ID: 1, ProductID: 1, Qty: 3, UnitCostCents: 10000, ReceivedAt: "2026-12-01"},
				{ID: 2, ProductID: 1, Qty: 2, UnitCostCents: 20000, ReceivedAt: "2026-12-01"},
			},
			sales: []analytics.Sale{
				{ID: 10, ProductID: 1, Qty: 2, UnitPriceCents: 100000, SoldAt: "2026-12-02"},
				{ID: 11, ProductID: 1, Qty: 4, UnitPriceCents: 100000, SoldAt: "2026-12-03"},
			},
			wantErr:       true,
			wantRequested: 4,
			wantAvailable: 3,
		},
		{
			name: "lot received after sale date gives zero available",
			lots: []analytics.Lot{
				{ID: 1, ProductID: 1, Qty: 3, UnitCostCents: 10000, ReceivedAt: "2026-12-03"},
			},
			sales: []analytics.Sale{
				{ID: 10, ProductID: 1, Qty: 1, UnitPriceCents: 100000, SoldAt: "2026-12-02"},
			},
			wantErr:       true,
			wantRequested: 1,
			wantAvailable: 0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocations, err := analytics.Replay(tt.lots, tt.sales, nil)
			if tt.wantErr {
				if !errors.Is(err, analytics.ErrInsufficientStock) {
					t.Fatalf("Replay() error = %v, want ErrInsufficientStock", err)
				}
				if allocations != nil {
					t.Fatalf("Replay() allocations = %+v, want nil", allocations)
				}
				var stockErr *analytics.InsufficientStockError
				if !errors.As(err, &stockErr) {
					t.Fatalf("Replay() error type = %T, want *InsufficientStockError", err)
				}
				if stockErr.Requested != tt.wantRequested || stockErr.Available != tt.wantAvailable {
					t.Fatalf("InsufficientStockError = %+v, want requested %d available %d", stockErr, tt.wantRequested, tt.wantAvailable)
				}
				return
			}
			if err != nil {
				t.Fatalf("Replay() error = %v", err)
			}
			if !reflect.DeepEqual(allocations, tt.want) {
				t.Fatalf("Replay() = %+v, want %+v", allocations, tt.want)
			}
		})
	}
}

func randomJournal(rng *rand.Rand) ([]analytics.Lot, []analytics.Sale) {
	const productID int64 = 1

	lotCount := 2 + rng.Intn(6)
	lots := make([]analytics.Lot, 0, lotCount)
	for index := 0; index < lotCount; index++ {
		lots = append(lots, analytics.Lot{
			ID:            int64(index + 1),
			ProductID:     productID,
			Qty:           int64(1 + rng.Intn(6)),
			UnitCostCents: int64(10000 * (1 + rng.Intn(10))),
			ReceivedAt:    decemberDate(1 + rng.Intn(20)),
		})
	}

	saleCount := 1 + rng.Intn(10)
	sales := make([]analytics.Sale, 0, saleCount)
	day := 1
	for index := 0; index < saleCount; index++ {
		day += rng.Intn(3)
		if day > 28 {
			day = 28
		}
		soldAt := decemberDate(day)
		available := int64(0)
		for _, lot := range lots {
			if lot.ReceivedAt <= soldAt {
				available += lot.Qty
			}
		}
		for _, sale := range sales {
			available -= sale.Qty
		}
		if available <= 0 {
			continue
		}
		sales = append(sales, analytics.Sale{
			ID:             int64(1000 + index),
			ProductID:      productID,
			Marketplace:    analytics.MarketplaceOzon,
			Qty:            int64(1 + rng.Int63n(available)),
			UnitPriceCents: 150000,
			SoldAt:         soldAt,
		})
	}
	if len(sales) == 0 {
		sales = append(sales, analytics.Sale{
			ID:             1999,
			ProductID:      productID,
			Marketplace:    analytics.MarketplaceOzon,
			Qty:            1,
			UnitPriceCents: 150000,
			SoldAt:         decemberDate(28),
		})
	}
	return lots, sales
}

func decemberDate(day int) string {
	return fmt.Sprintf("2026-12-%02d", day)
}

func assertJournalInvariants(t *testing.T, lots []analytics.Lot, sales []analytics.Sale, allocations []analytics.Allocation) {
	t.Helper()

	lotByID := make(map[int64]analytics.Lot, len(lots))
	for _, lot := range lots {
		lotByID[lot.ID] = lot
	}
	saleByID := make(map[int64]analytics.Sale, len(sales))
	for _, sale := range sales {
		saleByID[sale.ID] = sale
	}

	allocatedBySale := make(map[int64]int64, len(sales))
	allocatedByLot := make(map[int64]int64, len(lots))
	for _, allocation := range allocations {
		lot, ok := lotByID[allocation.LotID]
		if !ok {
			t.Fatalf("allocation references unknown lot %d", allocation.LotID)
		}
		sale, ok := saleByID[allocation.SaleID]
		if !ok {
			t.Fatalf("allocation references unknown sale %d", allocation.SaleID)
		}
		if allocation.Qty <= 0 {
			t.Fatalf("allocation qty = %d, want > 0", allocation.Qty)
		}
		if allocation.UnitCostCents != lot.UnitCostCents {
			t.Fatalf("allocation unit cost = %d, want %d", allocation.UnitCostCents, lot.UnitCostCents)
		}
		if lot.ReceivedAt > sale.SoldAt {
			t.Fatalf("lot %d received %s after sale %d sold %s", lot.ID, lot.ReceivedAt, sale.ID, sale.SoldAt)
		}
		allocatedBySale[sale.ID] += allocation.Qty
		allocatedByLot[lot.ID] += allocation.Qty
	}

	for _, sale := range sales {
		if allocatedBySale[sale.ID] != sale.Qty {
			t.Fatalf("sale %d allocated %d, want %d", sale.ID, allocatedBySale[sale.ID], sale.Qty)
		}
	}
	for _, lot := range lots {
		if allocatedByLot[lot.ID] > lot.Qty {
			t.Fatalf("lot %d allocated %d, exceeds qty %d", lot.ID, allocatedByLot[lot.ID], lot.Qty)
		}
	}

	balances := analytics.LotBalances(lots, allocations)
	totalLots := int64(0)
	totalAllocated := int64(0)
	totalRemaining := int64(0)
	for _, lot := range lots {
		totalLots += lot.Qty
	}
	for _, balance := range balances {
		if balance.RemainingQty < 0 {
			t.Fatalf("lot %d remaining = %d, want >= 0", balance.LotID, balance.RemainingQty)
		}
		if balance.AllocatedQty > balance.Qty {
			t.Fatalf("lot %d allocated %d, exceeds qty %d", balance.LotID, balance.AllocatedQty, balance.Qty)
		}
		if balance.RemainingValueCents != balance.RemainingQty*balance.UnitCostCents {
			t.Fatalf("lot %d remaining value = %d, want %d", balance.LotID, balance.RemainingValueCents, balance.RemainingQty*balance.UnitCostCents)
		}
		totalAllocated += balance.AllocatedQty
		totalRemaining += balance.RemainingQty
	}
	if totalAllocated+totalRemaining != totalLots {
		t.Fatalf("allocated %d + remaining %d != lots %d", totalAllocated, totalRemaining, totalLots)
	}
}
