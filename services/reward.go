package services

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
	"regexp"
	"stocky/config"
	"stocky/models"
	"stocky/repository"
	"strings"
	"time"
)

type Service struct {
	Store repository.Store
	Fees  config.Fees
	Stale time.Duration
}

var quantityPattern = regexp.MustCompile(`^[0-9]{1,12}(\.[0-9]{1,6})?$`)

func normalize(r *models.Request, now time.Time) (decimal.Decimal, error) {
	var q decimal.Decimal
	var err error
	if quantityPattern.MatchString(r.Quantity) {
		q, err = decimal.NewFromString(r.Quantity)
	}
	if err != nil || !q.IsPositive() {
		return q, models.Invalid("INVALID_QUANTITY", "Use a positive decimal with up to twelve integer and six fractional digits.")
	}
	r.Quantity = q.StringFixed(6)
	r.Symbol = strings.ToUpper(strings.TrimSpace(r.Symbol))
	r.Type = strings.ToUpper(strings.TrimSpace(r.Type))
	if r.UserID <= 0 || r.Symbol == "" {
		return q, models.Invalid("INVALID_REQUEST", "Provide a positive user ID and stock symbol.")
	}
	switch r.Type {
	case "ONBOARDING", "REFERRAL", "TRADING_MILESTONE":
	default:
		return q, models.Invalid("INVALID_REWARD_TYPE", "Unknown reward type.")
	}
	if r.At.IsZero() || r.At.After(now) || r.At.Nanosecond()%1000 != 0 {
		return q, models.Invalid("INVALID_TIMESTAMP", "Supply a past or current RFC3339 timestamp with at most microsecond precision.")
	}
	r.At = r.At.UTC()
	return q, nil
}
func (s Service) Allocate(ctx context.Context, key string, r models.Request) (result models.Reward, replay bool, err error) {
	if strings.TrimSpace(key) == "" || len(key) > 200 {
		return result, false, models.Invalid("INVALID_KEY", "Supply an Idempotency-Key of 1 to 200 bytes.")
	}
	qty, err := normalize(&r, time.Now())
	if err != nil {
		return result, false, err
	}
	raw, _ := json.Marshal(r)
	fp := fmt.Sprintf("%x", sha256.Sum256(raw))
	tx, err := s.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return result, false, err
	}
	defer tx.Rollback()
	// Serialize same-key requests before consulting mutable stock eligibility.
	// The unique index remains the final value of insert conflicts.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", key); err != nil {
		return result, false, err
	}
	if saved, found, e := repository.Existing(ctx, tx, key, fp); found || e != nil {
		return saved, found, e
	}
	if err = repository.User(ctx, tx, r.UserID); err != nil {
		return result, false, err
	}
	stock, price, err := repository.Acquisition(ctx, tx, r)
	if err != nil {
		return result, false, err
	}
	id, err := repository.Insert(ctx, tx, r, key, fp, stock, price)
	if errors.Is(err, sql.ErrNoRows) {
		return repository.Existing(ctx, tx, key, fp)
	}
	if err != nil {
		return result, false, err
	}
	if err = postReward(ctx, tx, id, r.UserID, stock, qty, price, s.Fees); err != nil {
		return result, false, err
	}
	if err = repository.AddHolding(ctx, tx, r.UserID, stock, r.Quantity); err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "22003" {
			err = models.Range
		}
		return result, false, err
	}
	result = models.Reward{Request: r, ID: id, Status: "SUCCESS"}
	return result, false, tx.Commit()
}
