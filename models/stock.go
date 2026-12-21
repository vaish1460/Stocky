package models

import "time"

type Holding struct {
	Symbol   string     `json:"stockSymbol"`
	Quantity string     `json:"quantity"`
	Price    *string    `json:"currentPrice"`
	Value    *string    `json:"valueInr"`
	At       *time.Time `json:"priceAt"`
	Stale    bool       `json:"isStale"`
}
type Portfolio struct {
	User     int64     `json:"userId"`
	Holdings []Holding `json:"holdings"`
	Total    *string   `json:"totalValueInr"`
	Complete bool      `json:"valuationComplete"`
	Stale    bool      `json:"hasStalePrices"`
}
type Group struct {
	Symbol   string `json:"stockSymbol"`
	Quantity string `json:"quantity"`
}
type Day struct {
	Date     string  `json:"date"`
	Value    *string `json:"valueInr"`
	Complete bool    `json:"valuationComplete"`
}
