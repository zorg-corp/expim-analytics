package analytics

import (
	"fmt"
	"sort"
)

const (
	eventLot = iota
	eventSale
	eventReturn
)

type journalEvent struct {
	date string
	kind int
	id   int64
	lot  *Lot
	sale *Sale
	ret  *Return
}

type supplyBatch struct {
	lotID      int64
	productID  int64
	receivedAt string
	qty        int64
	remaining  int64
	unitCost   int64
}

func Replay(lots []Lot, sales []Sale, returns []Return) ([]Allocation, error) {
	allocations, _, err := simulate(lots, sales, returns, "")
	return allocations, err
}

func snapshotAt(lots []Lot, sales []Sale, returns []Return, asOf string) ([]supplyBatch, error) {
	productSet := make(map[int64]struct{}, len(lots))
	for _, lot := range lots {
		productSet[lot.ProductID] = struct{}{}
	}
	for _, sale := range sales {
		productSet[sale.ProductID] = struct{}{}
	}
	productIDs := make([]int64, 0, len(productSet))
	for productID := range productSet {
		productIDs = append(productIDs, productID)
	}
	sort.Slice(productIDs, func(i, j int) bool {
		return productIDs[i] < productIDs[j]
	})

	saleProduct := make(map[int64]int64, len(sales))
	for _, sale := range sales {
		saleProduct[sale.ID] = sale.ProductID
	}

	batches := make([]supplyBatch, 0, len(lots)+len(returns))
	for _, productID := range productIDs {
		productSales := make([]Sale, 0, len(sales))
		for _, sale := range sales {
			if sale.ProductID == productID {
				productSales = append(productSales, sale)
			}
		}
		productReturns := make([]Return, 0, len(returns))
		for _, ret := range returns {
			if saleProduct[ret.SaleID] == productID {
				productReturns = append(productReturns, ret)
			}
		}
		_, productBatches, err := simulate(lotsByProduct(lots, productID), productSales, productReturns, asOf)
		if err != nil {
			return nil, err
		}
		batches = append(batches, productBatches...)
	}
	return batches, nil
}

func lotsByProduct(lots []Lot, productID int64) []Lot {
	filtered := make([]Lot, 0, len(lots))
	for _, lot := range lots {
		if lot.ProductID == productID {
			filtered = append(filtered, lot)
		}
	}
	return filtered
}

func simulate(lots []Lot, sales []Sale, returns []Return, upTo string) ([]Allocation, []supplyBatch, error) {
	events := journalEvents(lots, sales, returns, upTo)
	salesByID := make(map[int64]Sale, len(sales))
	for _, sale := range sales {
		salesByID[sale.ID] = sale
	}

	batches := make([]supplyBatch, 0, len(lots)+len(returns))
	allocations := make([]Allocation, 0, len(sales))
	saleAllocations := make(map[int64][]int, len(sales))

	for _, event := range events {
		switch event.kind {
		case eventLot:
			if event.lot.Qty <= 0 {
				continue
			}
			batches = append(batches, supplyBatch{
				lotID:      event.lot.ID,
				productID:  event.lot.ProductID,
				receivedAt: event.lot.ReceivedAt,
				qty:        event.lot.Qty,
				remaining:  event.lot.Qty,
				unitCost:   event.lot.UnitCostCents,
			})
		case eventSale:
			available := int64(0)
			for index := range batches {
				available += batches[index].remaining
			}
			if available < event.sale.Qty {
				return nil, nil, &InsufficientStockError{
					ProductID: event.sale.ProductID,
					Requested: event.sale.Qty,
					Available: available,
				}
			}
			need := event.sale.Qty
			start := len(allocations)
			for index := range batches {
				if need == 0 {
					break
				}
				if batches[index].remaining <= 0 {
					continue
				}
				take := batches[index].remaining
				if take > need {
					take = need
				}
				batches[index].remaining -= take
				need -= take
				allocations = append(allocations, Allocation{
					SaleID:        event.sale.ID,
					LotID:         batches[index].lotID,
					Qty:           take,
					UnitCostCents: batches[index].unitCost,
				})
			}
			saleAllocations[event.sale.ID] = makeRange(start, len(allocations))
		case eventReturn:
			if !event.ret.Restock {
				continue
			}
			if event.ret.Qty <= 0 {
				return nil, nil, fmt.Errorf("%w: return %d has non-positive quantity %d", ErrInvalidReturn, event.ret.ID, event.ret.Qty)
			}
			indices, ok := saleAllocations[event.ret.SaleID]
			if !ok {
				return nil, nil, fmt.Errorf("%w: return %d references sale %d not allocated before returned_at", ErrInvalidReturn, event.ret.ID, event.ret.SaleID)
			}
			sale, ok := salesByID[event.ret.SaleID]
			if !ok {
				return nil, nil, fmt.Errorf("%w: return %d references unknown sale %d", ErrInvalidReturn, event.ret.ID, event.ret.SaleID)
			}
			need := event.ret.Qty
			for index := len(indices) - 1; index >= 0 && need > 0; index-- {
				allocation := allocations[indices[index]]
				take := allocation.Qty
				if take > need {
					take = need
				}
				batches = append(batches, supplyBatch{
					productID:  sale.ProductID,
					receivedAt: event.ret.ReturnedAt,
					qty:        take,
					remaining:  take,
					unitCost:   allocation.UnitCostCents,
				})
				need -= take
			}
			if need > 0 {
				return nil, nil, fmt.Errorf("%w: return %d quantity exceeds sale %d quantity", ErrInvalidReturn, event.ret.ID, event.ret.SaleID)
			}
		}
	}

	return allocations, batches, nil
}

func journalEvents(lots []Lot, sales []Sale, returns []Return, upTo string) []journalEvent {
	events := make([]journalEvent, 0, len(lots)+len(sales)+len(returns))
	for index := range lots {
		if upTo != "" && lots[index].ReceivedAt > upTo {
			continue
		}
		events = append(events, journalEvent{date: lots[index].ReceivedAt, kind: eventLot, id: lots[index].ID, lot: &lots[index]})
	}
	for index := range sales {
		if upTo != "" && sales[index].SoldAt > upTo {
			continue
		}
		events = append(events, journalEvent{date: sales[index].SoldAt, kind: eventSale, id: sales[index].ID, sale: &sales[index]})
	}
	for index := range returns {
		if upTo != "" && returns[index].ReturnedAt > upTo {
			continue
		}
		events = append(events, journalEvent{date: returns[index].ReturnedAt, kind: eventReturn, id: returns[index].ID, ret: &returns[index]})
	}
	sort.SliceStable(events, func(i, j int) bool {
		if events[i].date != events[j].date {
			return events[i].date < events[j].date
		}
		if events[i].kind != events[j].kind {
			return events[i].kind < events[j].kind
		}
		return events[i].id < events[j].id
	})
	return events
}

func makeRange(start, end int) []int {
	indices := make([]int, 0, end-start)
	for index := start; index < end; index++ {
		indices = append(indices, index)
	}
	return indices
}

func LotBalances(lots []Lot, allocations []Allocation) []LotBalance {
	allocated := make(map[int64]int64, len(lots))
	for _, allocation := range allocations {
		if allocation.LotID == 0 {
			continue
		}
		allocated[allocation.LotID] += allocation.Qty
	}

	balances := make([]LotBalance, 0, len(lots))
	for _, lot := range lots {
		used := allocated[lot.ID]
		remaining := lot.Qty - used
		if remaining < 0 {
			remaining = 0
		}
		balances = append(balances, LotBalance{
			LotID:               lot.ID,
			ProductID:           lot.ProductID,
			ReceivedAt:          lot.ReceivedAt,
			UnitCostCents:       lot.UnitCostCents,
			Qty:                 lot.Qty,
			AllocatedQty:        used,
			RemainingQty:        remaining,
			RemainingValueCents: remaining * lot.UnitCostCents,
		})
	}
	return balances
}
