package services

import (
	"context"
	"errors"
	"github.com/shopspring/decimal"
	"github.com/sirupsen/logrus"
	"math/rand/v2"
	"stocky/repository"
	"time"
)

type PriceProvider interface {
	Price(context.Context, string) (decimal.Decimal, error)
}
type MockProvider struct{}

func (MockProvider) Price(ctx context.Context, symbol string) (decimal.Decimal, error) {
	base := map[string]int64{"RELIANCE": 1450, "TCS": 3900, "INFY": 1600}[symbol]
	if base == 0 {
		base = 1000
	}
	return decimal.New(base*(9800+rand.Int64N(401)), -4), ctx.Err()
}
func RunPricing(ctx context.Context, store repository.Store, p PriceProvider, interval time.Duration, log *logrus.Logger) {
	refresh := func() {
		stocks, e := store.Active(ctx)
		if e != nil {
			log.WithError(e).Warn("list active stocks")
			return
		}
		for _, s := range stocks {
			if ctx.Err() != nil {
				return
			}
			price, e := p.Price(ctx, s.Symbol)
			if e == nil && !price.IsPositive() {
				e = errors.New("provider returned nonpositive price")
			}
			if e == nil {
				e = store.Observe(ctx, s.ID, price, time.Now().UTC())
			}
			if e != nil {
				log.WithField("stock", s.Symbol).WithError(e).Warn("price refresh failed")
			}
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	refresh()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			refresh()
		}
	}
}
