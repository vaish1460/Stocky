package services

import (
	"github.com/shopspring/decimal"
	"stocky/config"
	"stocky/models"
	"testing"
	"time"
)

func d(s string) decimal.Decimal { return decimal.RequireFromString(s) }
func TestCharges(t *testing.T) {
	fees := charges(d("2500"), config.Fees{Brokerage: d(".001"), STT: d(".0005"), GST: d(".18"), Stamp: d(".0001")})
	for i, w := range []string{"2.5000", "1.2500", "0.4500", "0.2500"} {
		if fees[i].amount.StringFixed(4) != w {
			t.Fatal(fees)
		}
	}
}
func TestLedgerDenominations(t *testing.T) {
	for _, v := range []struct {
		a, b int64
		qty  string
		ok   bool
	}{{0, 0, "1.0001", true}, {1, 1, ".000001", true}, {1, 2, "2", false}, {0, 1, "2", false}, {0, 0, ".000001", false}, {1, 1, ".0000001", false}, {1, 1, "0", false}} {
		entries := []models.Entry{{Direction: "DEBIT", Stock: v.a, Amount: d(v.qty)}, {Direction: "CREDIT", Stock: v.b, Amount: d(v.qty)}}
		if (validate(entries) == nil) != v.ok {
			t.Fatal(v)
		}
	}
}
func TestQuantity(t *testing.T) {
	now := time.Now().Truncate(time.Microsecond)
	for s, ok := range map[string]bool{"0.000001": true, "999999999999.999999": true, "0.0000001": false, "0": false, "-1": false, "1e4": false, "1000000000000": false} {
		r := models.Request{Quantity: s, At: now, Type: "REFERRAL", Symbol: "TCS", UserID: 101}
		_, e := normalize(&r, now)
		if (e == nil) != ok {
			t.Fatal(s, e)
		}
	}
}
func TestMidnight(t *testing.T) {
	a := time.Date(2025, 1, 1, 18, 30, 0, 0, time.UTC)
	if !midnight(a).Equal(a) || !midnight(a.Add(-time.Microsecond)).Equal(a.Add(-24*time.Hour)) {
		t.Fatal(a)
	}
}
func TestValuation(t *testing.T) {
	now := time.Now()
	past := now.Add(-3 * time.Hour)
	price := "1.2345"
	h := []models.Holding{{Quantity: "0.500000", Price: &price, At: &past}}
	p, e := valuation(1, h, now, 2*time.Hour)
	if e != nil || !p.Stale || !p.Complete || *p.Total != "0.6173" {
		t.Fatal(p, e)
	}
	p, e = valuation(1, append(h, models.Holding{Quantity: "1"}), now, time.Hour)
	if e != nil || p.Complete || p.Total != nil {
		t.Fatal(p, e)
	}
}
