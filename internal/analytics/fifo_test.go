package analytics

import (
	"errors"
	"reflect"
	"testing"
)

func TestReplayFIFOAcrossLots(t *testing.T) {
	tests := []struct {
		name  string
		lots  []Lot
		sales []Sale
		want  []Allocation
	}{
		{
			name: "spans two lots chronologically",
			lots: []Lot{
				{ID: 1, ProductID: 1, Qty: 2, UnitCostCents: 50000, ReceivedAt: "2026-12-01"},
				{ID: 2, ProductID: 1, Qty: 3, UnitCostCents: 70000, ReceivedAt: "2026-12-03"},
			},
			sales: []Sale{{ID: 10, ProductID: 1, Qty: 3, SoldAt: "2026-12-04"}},
			want: []Allocation{
				{SaleID: 10, LotID: 1, Qty: 2, UnitCostCents: 50000},
				{SaleID: 10, LotID: 2, Qty: 1, UnitCostCents: 70000},
			},
		},
		{
			name: "consumes first lot exactly at boundary",
			lots: []Lot{
				{ID: 1, ProductID: 1, Qty: 3, UnitCostCents: 100000, ReceivedAt: "2026-12-03"},
				{ID: 2, ProductID: 1, Qty: 5, UnitCostCents: 60000, ReceivedAt: "2026-12-04"},
			},
			sales: []Sale{{ID: 11, ProductID: 1, Qty: 3, SoldAt: "2026-12-05"}},
			want: []Allocation{
				{SaleID: 11, LotID: 1, Qty: 3, UnitCostCents: 100000},
			},
		},
		{
			name: "later lot is not available for earlier sale",
			lots: []Lot{
				{ID: 1, ProductID: 1, Qty: 2, UnitCostCents: 50000, ReceivedAt: "2026-12-01"},
				{ID: 2, ProductID: 1, Qty: 3, UnitCostCents: 70000, ReceivedAt: "2026-12-03"},
			},
			sales: []Sale{{ID: 12, ProductID: 1, Qty: 2, SoldAt: "2026-12-02"}},
			want: []Allocation{
				{SaleID: 12, LotID: 1, Qty: 2, UnitCostCents: 50000},
			},
		},
		{
			name: "same date lots are ordered by id",
			lots: []Lot{
				{ID: 2, ProductID: 1, Qty: 1, UnitCostCents: 90000, ReceivedAt: "2026-12-01"},
				{ID: 1, ProductID: 1, Qty: 1, UnitCostCents: 80000, ReceivedAt: "2026-12-01"},
			},
			sales: []Sale{{ID: 13, ProductID: 1, Qty: 2, SoldAt: "2026-12-02"}},
			want: []Allocation{
				{SaleID: 13, LotID: 1, Qty: 1, UnitCostCents: 80000},
				{SaleID: 13, LotID: 2, Qty: 1, UnitCostCents: 90000},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Replay(tt.lots, tt.sales, nil)
			if err != nil {
				t.Fatalf("Replay() error: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Replay() = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestReplayInsufficientStock(t *testing.T) {
	lots := []Lot{
		{ID: 1, ProductID: 7, Qty: 2, UnitCostCents: 50000, ReceivedAt: "2026-12-01"},
		{ID: 2, ProductID: 7, Qty: 1, UnitCostCents: 70000, ReceivedAt: "2026-12-03"},
	}

	tests := []struct {
		name          string
		sales         []Sale
		wantRequested int64
		wantAvailable int64
	}{
		{
			name:          "request exceeds total stock",
			sales:         []Sale{{ID: 20, ProductID: 7, Qty: 4, SoldAt: "2026-12-04"}},
			wantRequested: 4,
			wantAvailable: 3,
		},
		{
			name: "request exceeds stock left after earlier sale",
			sales: []Sale{
				{ID: 21, ProductID: 7, Qty: 2, SoldAt: "2026-12-02"},
				{ID: 22, ProductID: 7, Qty: 2, SoldAt: "2026-12-04"},
			},
			wantRequested: 2,
			wantAvailable: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			allocations, err := Replay(lots, tt.sales, nil)
			if !errors.Is(err, ErrInsufficientStock) {
				t.Fatalf("Replay() error = %v, want ErrInsufficientStock", err)
			}
			if allocations != nil {
				t.Fatalf("Replay() allocations = %+v, want nil", allocations)
			}

			var stockErr *InsufficientStockError
			if !errors.As(err, &stockErr) {
				t.Fatalf("Replay() error type = %T, want *InsufficientStockError", err)
			}
			if stockErr.Requested != tt.wantRequested || stockErr.Available != tt.wantAvailable {
				t.Fatalf("InsufficientStockError = %+v, want requested %d and available %d", stockErr, tt.wantRequested, tt.wantAvailable)
			}
		})
	}
}

func TestReplayRetroSaleRecomputesDeterministically(t *testing.T) {
	lots := []Lot{
		{ID: 1, ProductID: 1, Qty: 1, UnitCostCents: 80000, ReceivedAt: "2026-12-01"},
		{ID: 2, ProductID: 1, Qty: 3, UnitCostCents: 100000, ReceivedAt: "2026-12-03"},
	}
	laterSale := Sale{ID: 2, ProductID: 1, Qty: 2, SoldAt: "2026-12-05"}
	retroSale := Sale{ID: 1, ProductID: 1, Qty: 2, SoldAt: "2026-12-03"}

	before, err := Replay(lots, []Sale{laterSale}, nil)
	if err != nil {
		t.Fatalf("Replay() before retro error: %v", err)
	}
	wantBefore := []Allocation{
		{SaleID: 2, LotID: 1, Qty: 1, UnitCostCents: 80000},
		{SaleID: 2, LotID: 2, Qty: 1, UnitCostCents: 100000},
	}
	if !reflect.DeepEqual(before, wantBefore) {
		t.Fatalf("Replay() before retro = %+v, want %+v", before, wantBefore)
	}

	after, err := Replay(lots, []Sale{laterSale, retroSale}, nil)
	if err != nil {
		t.Fatalf("Replay() after retro error: %v", err)
	}
	wantAfter := []Allocation{
		{SaleID: 1, LotID: 1, Qty: 1, UnitCostCents: 80000},
		{SaleID: 1, LotID: 2, Qty: 1, UnitCostCents: 100000},
		{SaleID: 2, LotID: 2, Qty: 2, UnitCostCents: 100000},
	}
	if !reflect.DeepEqual(after, wantAfter) {
		t.Fatalf("Replay() after retro = %+v, want %+v", after, wantAfter)
	}
	if reflect.DeepEqual(before, after) {
		t.Fatalf("retro sale did not change allocations: before %+v, after %+v", before, after)
	}

	reordered, err := Replay(
		[]Lot{lots[1], lots[0]},
		[]Sale{retroSale, laterSale},
		nil,
	)
	if err != nil {
		t.Fatalf("Replay() reordered error: %v", err)
	}
	if !reflect.DeepEqual(reordered, after) {
		t.Fatalf("Replay() reordered = %+v, want %+v", reordered, after)
	}
}
