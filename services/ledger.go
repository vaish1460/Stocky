package services

import (
	"context"
	"database/sql"
	"errors"
	"github.com/shopspring/decimal"
	"stocky/config"
	"stocky/models"
	"stocky/repository"
)

type charge struct {
	name   string
	amount decimal.Decimal
}

func charges(cost decimal.Decimal, r config.Fees) []charge {
	brokerage := cost.Mul(r.Brokerage).Round(4)
	return []charge{{"brokerage", brokerage}, {"stt", cost.Mul(r.STT).Round(4)}, {"gst", brokerage.Mul(r.GST).Round(4)}, {"stamp_duty", cost.Mul(r.Stamp).Round(4)}}
}
func validate(entries []models.Entry) error {
	balance := map[int64]decimal.Decimal{}
	if len(entries) == 0 {
		return models.ErrUnbalanced
	}
	for _, e := range entries {
		scale := int32(4)
		if e.Stock != 0 {
			scale = 6
		}
		if !e.Amount.IsPositive() || !e.Amount.Equal(e.Amount.Round(scale)) {
			return errors.New("invalid ledger amount")
		}
		switch e.Direction {
		case "DEBIT":
			balance[e.Stock] = balance[e.Stock].Add(e.Amount)
		case "CREDIT":
			balance[e.Stock] = balance[e.Stock].Sub(e.Amount)
		default:
			return errors.New("invalid ledger direction")
		}
	}
	for _, v := range balance {
		if !v.IsZero() {
			return models.ErrUnbalanced
		}
	}
	return nil
}
func postReward(ctx context.Context, tx *sql.Tx, id string, user, stock int64, qty, price decimal.Decimal, rates config.Fees) error {
	cost := qty.Mul(price).Round(4)
	cash := cost
	var buy, give []models.Entry
	add := func(lines *[]models.Entry, account, direction string, s, u int64, amount decimal.Decimal) {
		if amount.IsPositive() {
			*lines = append(*lines, models.Entry{Account: account, Direction: direction, Stock: s, User: u, Amount: amount})
		}
	}
	add(&buy, "inventory_asset", "DEBIT", 0, 0, cost)
	for _, fee := range charges(cost, rates) {
		add(&buy, fee.name, "DEBIT", 0, 0, fee.amount)
		cash = cash.Add(fee.amount)
	}
	if cash.GreaterThanOrEqual(decimal.New(1, 14)) {
		return models.Range
	}
	add(&buy, "cash", "CREDIT", 0, 0, cash)
	add(&buy, "inventory_units", "DEBIT", stock, 0, qty)
	add(&buy, "external_clearing", "CREDIT", stock, 0, qty)
	add(&give, "reward_expense", "DEBIT", 0, 0, cost)
	add(&give, "inventory_asset", "CREDIT", 0, 0, cost)
	add(&give, "user_holdings", "DEBIT", stock, user, qty)
	add(&give, "inventory_units", "CREDIT", stock, 0, qty)
	for _, batch := range []struct {
		kind  string
		lines []models.Entry
	}{{"ACQUISITION", buy}, {"DISTRIBUTION", give}} {
		if err := validate(batch.lines); err != nil {
			return err
		}
		if err := repository.Post(ctx, tx, id, batch.kind, batch.lines); err != nil {
			return err
		}
	}
	return nil
}
