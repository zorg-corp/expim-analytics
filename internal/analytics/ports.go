package analytics

import "context"

type ProductRepository interface {
	Create(ctx context.Context, product NewProduct) (Product, error)
	Get(ctx context.Context, id int64) (Product, error)
	List(ctx context.Context) ([]Product, error)
	Count(ctx context.Context) (int64, error)
}

type LotRepository interface {
	Create(ctx context.Context, lot NewLot) (Lot, error)
	List(ctx context.Context) ([]Lot, error)
	ListByProduct(ctx context.Context, productID int64) ([]Lot, error)
}

type SaleRepository interface {
	Create(ctx context.Context, sale NewSale) (Sale, error)
	Get(ctx context.Context, id int64) (Sale, error)
	ListRange(ctx context.Context, from, to string) ([]Sale, error)
	ListByProduct(ctx context.Context, productID int64) ([]Sale, error)
}

type ExpenseRepository interface {
	CreateMany(ctx context.Context, expenses []NewExpense) error
	ListRange(ctx context.Context, from, to string) ([]Expense, error)
	ListForSales(ctx context.Context, saleIDs []int64) ([]Expense, error)
	ListBySale(ctx context.Context, saleID int64) ([]Expense, error)
	ListByProduct(ctx context.Context, productID int64) ([]Expense, error)
}

type AllocationRepository interface {
	ReplaceForProduct(ctx context.Context, productID int64, allocations []Allocation) error
	ListBySaleRange(ctx context.Context, from, to string) ([]Allocation, error)
	ListBySale(ctx context.Context, saleID int64) ([]Allocation, error)
	ListByProduct(ctx context.Context, productID int64) ([]Allocation, error)
}

type ReturnRepository interface {
	Create(ctx context.Context, ret NewReturn) (Return, error)
	ListRange(ctx context.Context, from, to string) ([]Return, error)
	ListByProduct(ctx context.Context, productID int64) ([]Return, error)
}

type Repositories struct {
	Products    ProductRepository
	Lots        LotRepository
	Sales       SaleRepository
	Expenses    ExpenseRepository
	Allocations AllocationRepository
	Returns     ReturnRepository
}

type Store interface {
	Repositories() Repositories
	InTransaction(ctx context.Context, fn func(context.Context, Repositories) error) error
}

func Recompute(ctx context.Context, repos Repositories, productID int64) error {
	lots, err := repos.Lots.ListByProduct(ctx, productID)
	if err != nil {
		return err
	}
	sales, err := repos.Sales.ListByProduct(ctx, productID)
	if err != nil {
		return err
	}
	returns, err := repos.Returns.ListByProduct(ctx, productID)
	if err != nil {
		return err
	}
	allocations, err := Replay(lots, sales, returns)
	if err != nil {
		return err
	}
	return repos.Allocations.ReplaceForProduct(ctx, productID, allocations)
}
