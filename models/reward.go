package models

import (
	"errors"
	"net/http"
	"time"
)

type Problem struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (p *Problem) Error() string     { return p.Message }
func Invalid(code, msg string) error { return &Problem{http.StatusBadRequest, code, msg} }

var UnknownUser = &Problem{404, "USER_NOT_FOUND", "User does not exist."}
var UnknownStock = &Problem{404, "STOCK_NOT_FOUND", "Stock does not exist."}
var Inactive = &Problem{422, "STOCK_INACTIVE", "Stock is inactive or delisted."}
var MissingPrice = &Problem{422, "PRICE_UNAVAILABLE", "No price exists at or before the reward timestamp."}
var Conflict = &Problem{409, "IDEMPOTENCY_CONFLICT", "This key belongs to a different request."}
var Range = &Problem{422, "NUMERIC_LIMIT", "Allocation exceeds the supported numeric range."}
var ErrUnbalanced = errors.New("ledger entries do not balance")

type Request struct {
	UserID   int64     `json:"userId"`
	Symbol   string    `json:"stockSymbol"`
	Quantity string    `json:"quantity"`
	Type     string    `json:"rewardType"`
	At       time.Time `json:"rewardedAt"`
}
type Reward struct {
	Request
	ID     string `json:"rewardId"`
	Status string `json:"status"`
}
