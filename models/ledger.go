package models

import "github.com/shopspring/decimal"

type Entry struct {
	Account, Direction string
	Stock, User        int64
	Amount             decimal.Decimal
}
