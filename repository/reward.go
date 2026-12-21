package repository

import (
	"context"
	"database/sql"
	"errors"
	"github.com/shopspring/decimal"
	"stocky/models"
)

type Store struct{ DB *sql.DB }
type reader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func User(ctx context.Context, q reader, id int64) error {
	var ok bool
	err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT FROM users WHERE id=$1)", id).Scan(&ok)
	if err == nil && !ok {
		return models.UnknownUser
	}
	return err
}
func Existing(ctx context.Context, tx *sql.Tx, key, fp string) (models.Reward, bool, error) {
	var r models.Reward
	var saved string
	err := tx.QueryRowContext(ctx, `SELECT request_fingerprint,id,user_id,symbol_at_reward,quantity,reward_type,rewarded_at,status FROM reward_events WHERE idempotency_key=$1`, key).Scan(&saved, &r.ID, &r.UserID, &r.Symbol, &r.Quantity, &r.Type, &r.At, &r.Status)
	if errors.Is(err, sql.ErrNoRows) {
		return r, false, nil
	}
	if err == nil && saved != fp {
		return r, true, models.Conflict
	}
	r.At = r.At.UTC()
	return r, true, err
}
func Acquisition(ctx context.Context, tx *sql.Tx, r models.Request) (int64, decimal.Decimal, error) {
	var id int64
	var status string
	var price decimal.Decimal
	err := tx.QueryRowContext(ctx, "SELECT id,status FROM stocks WHERE symbol=$1 FOR SHARE", r.Symbol).Scan(&id, &status)
	if errors.Is(err, sql.ErrNoRows) {
		err = models.UnknownStock
	}
	if err != nil {
		return id, price, err
	}
	if status != "ACTIVE" {
		return id, price, models.Inactive
	}
	err = tx.QueryRowContext(ctx, "SELECT price FROM stock_prices WHERE stock_id=$1 AND price_at<=$2 ORDER BY price_at DESC LIMIT 1", id, r.At).Scan(&price)
	if errors.Is(err, sql.ErrNoRows) {
		err = models.MissingPrice
	}
	return id, price, err
}
func Insert(ctx context.Context, tx *sql.Tx, r models.Request, key, fp string, id int64, price decimal.Decimal) (string, error) {
	var uuid string
	err := tx.QueryRowContext(ctx, `INSERT INTO reward_events(idempotency_key,request_fingerprint,user_id,stock_id,symbol_at_reward,quantity,purchase_price,reward_type,rewarded_at)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9) ON CONFLICT(idempotency_key) DO NOTHING RETURNING id`, key, fp, r.UserID, id, r.Symbol, r.Quantity, price, r.Type, r.At).Scan(&uuid)
	return uuid, err
}
func AddHolding(ctx context.Context, tx *sql.Tx, user, stock int64, qty string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO user_holdings(user_id,stock_id,quantity) VALUES($1,$2,$3) ON CONFLICT(user_id,stock_id)
 DO UPDATE SET quantity=user_holdings.quantity+excluded.quantity,updated_at=now()`, user, stock, qty)
	return err
}
