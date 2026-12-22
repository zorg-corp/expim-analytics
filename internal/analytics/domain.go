package analytics

import (
	"errors"
	"fmt"
	"time"
)

const dateLayout = "2006-01-02"

var (
	ErrInsufficientStock = errors.New("insufficient stock")
	ErrInvalidReturn     = errors.New("invalid return")
)

type Marketplace string

const (
	MarketplaceOzon Marketplace = "ozon"
	MarketplaceWB   Marketplace = "wb"
)

func (m Marketplace) Valid() bool {
	return m == MarketplaceOzon || m == MarketplaceWB
}

type ExpenseCategory string

const (
	ExpenseCommission ExpenseCategory = "commission"
	ExpenseLogistics  ExpenseCategory = "logistics"
	ExpenseAds        ExpenseCategory = "ads"
	ExpenseStorage    ExpenseCategory = "storage"
	ExpenseAcquiring  ExpenseCategory = "acquiring"
	ExpenseOther      ExpenseCategory = "other"
)

func (c ExpenseCategory) Valid() bool {
	switch c {
	case ExpenseCommission, ExpenseLogistics, ExpenseAds, ExpenseStorage, ExpenseAcquiring, ExpenseOther:
		return true
	default:
		return false
	}
}

func ValidDate(value string) bool {
	parsed, err := time.Parse(dateLayout, value)
	return err == nil && parsed.Format(dateLayout) == value
}

type InsufficientStockError struct {
	ProductID int64
	Requested int64
	Available int64
}

func (e *InsufficientStockError) Error() string {
	return fmt.Sprintf("insufficient stock for product %d: requested %d, available %d", e.ProductID, e.Requested, e.Available)
}

func (e *InsufficientStockError) Unwrap() error {
	return ErrInsufficientStock
}

type Product struct {
	ID   int64
	SKU  string
	Name string
}

type NewProduct struct {
	SKU  string
	Name string
}

type Lot struct {
	ID               int64
	ProductID        int64
	Qty              int64
	UnitCostCents    int64
	ReceivedAt       string
	Supplier         string
	ExternalDocument string
}

type NewLot struct {
	ProductID        int64
	Qty              int64
	UnitCostCents    int64
	ReceivedAt       string
	Supplier         string
	ExternalDocument string
}

type Sale struct {
	ID             int64
	ProductID      int64
	Marketplace    Marketplace
	Qty            int64
	UnitPriceCents int64
	SoldAt         string
	ExternalID     string
}

type NewSale struct {
	ProductID      int64
	Marketplace    Marketplace
	Qty            int64
	UnitPriceCents int64
	SoldAt         string
	ExternalID     string
}

type Expense struct {
	ID          int64
	SaleID      int64
	ProductID   int64
	Marketplace Marketplace
	Category    ExpenseCategory
	AmountCents int64
	OccurredAt  string
	ExternalID  string
}

type NewExpense struct {
	SaleID      int64
	ProductID   int64
	Marketplace Marketplace
	Category    ExpenseCategory
	AmountCents int64
	OccurredAt  string
	ExternalID  string
}

type Allocation struct {
	SaleID        int64
	LotID         int64
	Qty           int64
	UnitCostCents int64
}

type Return struct {
	ID          int64
	SaleID      int64
	Qty         int64
	RefundCents int64
	ReturnedAt  string
	Restock     bool
}

type NewReturn struct {
	SaleID      int64
	Qty         int64
	RefundCents int64
	ReturnedAt  string
	Restock     bool
}

type LotBalance struct {
	LotID               int64
	ProductID           int64
	ReceivedAt          string
	UnitCostCents       int64
	Qty                 int64
	AllocatedQty        int64
	RemainingQty        int64
	RemainingValueCents int64
}
