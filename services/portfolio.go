package services

import (
	"context"
	"database/sql"
	"github.com/shopspring/decimal"
	"stocky/models"
	"stocky/repository"
	"time"
	_ "time/tzdata"
)

var IST = func() *time.Location {
	z, e := time.LoadLocation("Asia/Kolkata")
	if e != nil {
		panic(e)
	}
	return z
}()

func midnight(t time.Time) time.Time {
	y, m, d := t.In(IST).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, IST)
}
func valuation(user int64, h []models.Holding, now time.Time, stale time.Duration) (models.Portfolio, error) {
	p := models.Portfolio{User: user, Holdings: h, Complete: true}
	sum := decimal.Zero
	for i := range h {
		item := &h[i]
		if item.Price == nil || item.At == nil {
			p.Complete = false
			continue
		}
		price, e := decimal.NewFromString(*item.Price)
		if e != nil {
			return p, e
		}
		qty, e := decimal.NewFromString(item.Quantity)
		if e != nil {
			return p, e
		}
		v := qty.Mul(price).Round(4)
		formatted := v.StringFixed(4)
		item.Value = &formatted
		sum = sum.Add(v)
		item.Stale = now.Sub(*item.At) > stale
		p.Stale = p.Stale || item.Stale
	}
	if p.Complete {
		s := sum.StringFixed(4)
		p.Total = &s
	}
	return p, nil
}
func (s Service) Report(ctx context.Context, kind string, user int64) (any, error) {
	tx, e := s.Store.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true, Isolation: sql.LevelRepeatableRead})
	if e != nil {
		return nil, e
	}
	defer tx.Rollback()
	if e = repository.User(ctx, tx, user); e != nil {
		return nil, e
	}
	now := time.Now()
	start := midnight(now)
	end := start.AddDate(0, 0, 1)
	switch kind {
	case "today-stocks":
		r, e := repository.Today(ctx, tx, user, start, end)
		return map[string]any{"userId": user, "date": start.Format(time.DateOnly), "rewards": r}, e
	case "historical-inr":
		h, e := repository.History(ctx, tx, user, start)
		return map[string]any{"userId": user, "history": h}, e
	}
	h, e := repository.Holdings(ctx, tx, user, now)
	if e != nil {
		return nil, e
	}
	p, e := valuation(user, h, now, s.Stale)
	if e != nil || kind == "portfolio" {
		return p, e
	}
	groups, e := repository.Groups(ctx, tx, user, start, end)
	return map[string]any{"userId": user, "todayRewards": groups, "portfolioValueInr": p.Total, "valuationComplete": p.Complete, "hasStalePrices": p.Stale}, e
}
