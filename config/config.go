package config

import (
	"fmt"
	"github.com/shopspring/decimal"
	"github.com/sirupsen/logrus"
	"net"
	"net/url"
	"os"
	"time"
)

type Fees struct{ Brokerage, STT, GST, Stamp decimal.Decimal }
type Config struct {
	Port, DSN      string
	Refresh, Stale time.Duration
	Fees           Fees
	Level          logrus.Level
}

func env(k, d string) string {
	if v, ok := os.LookupEnv(k); ok {
		return v
	}
	return d
}
func Load() (Config, error) {
	var c Config
	c.Port = env("APP_PORT", "8080")
	u := url.URL{Scheme: "postgres", Host: net.JoinHostPort(env("DB_HOST", "localhost"), env("DB_PORT", "5432")), User: url.UserPassword(env("DB_USER", "postgres"), env("DB_PASSWORD", "postgres")), Path: "/" + env("DB_NAME", "assignment")}
	q := u.Query()
	q.Set("sslmode", env("DB_SSLMODE", "disable"))
	u.RawQuery = q.Encode()
	c.DSN = u.String()
	var e error
	for _, v := range []struct {
		k, d string
		p    *time.Duration
	}{{"PRICE_REFRESH_INTERVAL", "1h", &c.Refresh}, {"PRICE_STALE_THRESHOLD", "2h", &c.Stale}} {
		*v.p, e = time.ParseDuration(env(v.k, v.d))
		if e != nil || *v.p <= 0 {
			return c, fmt.Errorf("invalid %s", v.k)
		}
	}
	for _, v := range []struct {
		k, d string
		p    *decimal.Decimal
	}{{"BROKERAGE_RATE", "0.001", &c.Fees.Brokerage}, {"STT_RATE", "0.0005", &c.Fees.STT}, {"GST_RATE", "0.18", &c.Fees.GST}, {"STAMP_RATE", "0.0001", &c.Fees.Stamp}} {
		*v.p, e = decimal.NewFromString(env(v.k, v.d))
		if e != nil || v.p.IsNegative() || v.p.GreaterThan(decimal.NewFromInt(1)) {
			return c, fmt.Errorf("invalid %s", v.k)
		}
	}
	c.Level, e = logrus.ParseLevel(env("LOG_LEVEL", "info"))
	return c, e
}
