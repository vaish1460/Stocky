package repository

import (
	"context"
	"github.com/shopspring/decimal"
	"time"
)

type Stock struct {
	ID     int64
	Symbol string
}

func (s Store) Active(ctx context.Context) ([]Stock, error) {
	rows, e := s.DB.QueryContext(ctx, "SELECT id,symbol FROM stocks WHERE status='ACTIVE' ORDER BY id")
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	var stocks []Stock
	for rows.Next() {
		var stock Stock
		if e = rows.Scan(&stock.ID, &stock.Symbol); e != nil {
			return nil, e
		}
		stocks = append(stocks, stock)
	}
	return stocks, rows.Err()
}
func (s Store) Observe(ctx context.Context, id int64, p decimal.Decimal, at time.Time) error {
	_, e := s.DB.ExecContext(ctx, "INSERT INTO stock_prices(stock_id,price,price_at) VALUES($1,$2,$3)", id, p, at)
	return e
}
