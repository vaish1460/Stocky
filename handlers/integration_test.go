package handlers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/shopspring/decimal"
	"github.com/sirupsen/logrus"
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"stocky/config"
	"stocky/repository"
	"stocky/services"
	"strings"
	"sync"
	"testing"
	"time"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("STOCKY_TEST_ADMIN_URL")
	if dsn == "" {
		t.Skip("set STOCKY_TEST_ADMIN_URL for PostgreSQL integration")
	}
	u, e := url.Parse(dsn)
	if e != nil {
		t.Fatal("invalid test URL")
	}
	admin, e := sql.Open("pgx", dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { admin.Close() })
	name := fmt.Sprintf("stocky_test_%d", time.Now().UnixNano())
	if _, e = admin.Exec("CREATE DATABASE " + name); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := admin.Exec("DROP DATABASE " + name); e != nil {
			t.Error(e)
		}
	})
	u.Path = "/" + name
	db, e := sql.Open("pgx", u.String())
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	for _, f := range []string{"001_schema.sql", "002_seed.sql"} {
		b, e := os.ReadFile(filepath.Join("..", "migrations", f))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = db.Exec(string(b)); e != nil {
			t.Fatal(e)
		}
	}
	return db
}
func TestRewardLifecycle(t *testing.T) {
	db := testDB(t)
	cfg, e := config.Load()
	if e != nil {
		t.Fatal(e)
	}
	log := logrus.New()
	log.SetOutput(io.Discard)
	router := API{services.Service{Store: repository.Store{DB: db}, Fees: cfg.Fees, Stale: 2 * time.Hour}, log}.Router()
	call := func(method, path, key, body string) (int, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Idempotency-Key", key)
		w := httptest.NewRecorder()
		router.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	now := time.Now().In(services.IST)
	y, m, day := now.Date()
	today := time.Date(y, m, day, 0, 0, 0, 0, services.IST)
	payload := func(q string, at time.Time) string {
		return fmt.Sprintf(`{"userId":101,"stockSymbol":"TCS","quantity":"%s","rewardType":"REFERRAL","rewardedAt":"%s"}`, q, at.Format(time.RFC3339))
	}
	body := payload("0.500000", today)
	var wg sync.WaitGroup
	codes := make(chan int, 12)
	ids := make(chan string, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			status, b := call("POST", "/reward", "shared", body)
			codes <- status
			var v struct {
				ID string `json:"rewardId"`
			}
			json.Unmarshal([]byte(b), &v)
			ids <- v.ID
		}()
	}
	wg.Wait()
	close(codes)
	close(ids)
	created := 0
	for c := range codes {
		if c == 201 {
			created++
		} else if c != 200 {
			t.Fatal(c)
		}
	}
	if created != 1 {
		t.Fatal(created)
	}
	var first string
	for id := range ids {
		if id == "" || first != "" && first != id {
			t.Fatal(id)
		}
		first = id
	}
	check := func(method, path, key, body string, status int, want ...string) {
		t.Helper()
		c, b := call(method, path, key, body)
		if c != status {
			t.Fatalf("%s %d: %s", path, c, b)
		}
		for _, s := range want {
			if !strings.Contains(b, s) {
				t.Fatalf("missing %s in %s", s, b)
			}
		}
	}
	check("POST", "/reward", "shared", payload("1", today), 409, "IDEMPOTENCY_CONFLICT")
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, b := call("POST", "/reward", fmt.Sprint(i), body)
			if c != 201 {
				t.Error(c, b)
			}
		}()
	}
	wg.Wait()
	check("GET", "/today-stocks/101", "", "", 200, first)
	check("GET", "/stats/101", "", "", 200, `"quantity":"3.000000"`, `"portfolioValueInr":"11700.0000"`)
	check("GET", "/portfolio/102", "", "", 200, `"holdings":[]`, `"totalValueInr":"0.0000"`)
	check("POST", "/reward", "past", payload("1", today.AddDate(0, 0, -2)), 201)
	check("GET", "/historical-inr/101", "", "", 200, `"valueInr":"3904.0000"`, `"valueInr":"0.0000"`)
	check("POST", "/reward", "missing", payload("1", today.AddDate(0, 0, -10)), 422, "PRICE_UNAVAILABLE")
	exec := func(q string, args ...any) {
		t.Helper()
		if _, e := db.Exec(q, args...); e != nil {
			t.Fatal(e)
		}
	}
	exec("INSERT INTO stocks(id,symbol,company_name,status) VALUES(4,'OTHER','Other','ACTIVE')")
	exec("INSERT INTO user_holdings(user_id,stock_id,quantity) VALUES(102,4,1)")
	check("GET", "/portfolio/102", "", "", 200, `"valuationComplete":false`, `"totalValueInr":null`)
	exec("INSERT INTO stock_prices(stock_id,price,price_at) VALUES(4,100,$1)", today.AddDate(0, 0, -5))
	check("POST", "/reward", "other", strings.ReplaceAll(payload("1", today.AddDate(0, 0, -2)), "TCS", "OTHER"), 201)
	check("GET", "/historical-inr/101", "", "", 200, `"valueInr":null`)
	check("GET", "/portfolio/102", "", "", 200, `"isStale":true`)
	exec("UPDATE stocks SET status='DELISTED' WHERE id=2")
	check("POST", "/reward", "shared", body, 200, first)
	check("POST", "/reward", "new", body, 422)
	exec("UPDATE stocks SET status='ACTIVE' WHERE id=2")
	exec("ALTER TABLE user_holdings ADD CONSTRAINT injected_failure CHECK(user_id<>101) NOT VALID")
	check("POST", "/reward", "rollback", body, 500)
	var count int
	if e := db.QueryRow("SELECT count(*) FROM reward_events WHERE idempotency_key='rollback'").Scan(&count); e != nil || count != 0 {
		t.Fatal(count, e)
	}
	var bad int
	e = db.QueryRow(`SELECT count(*) FROM (SELECT transaction_id,stock_id FROM ledger_entries JOIN ledger_accounts ON account_id=ledger_accounts.id GROUP BY 1,2 HAVING sum(CASE WHEN direction='DEBIT' THEN amount ELSE -amount END)<>0) broken`).Scan(&bad)
	if e != nil || bad != 0 {
		t.Fatal(bad, e)
	}
	if _, e = db.Exec("UPDATE ledger_entries SET amount=1"); e == nil {
		t.Fatal("posted ledger mutable")
	}
	check("GET", "/health", "", "", 200)
	check("GET", "/stats/999", "", "", 404)
}

type partialProvider struct{ calls chan string }

func (p partialProvider) Price(ctx context.Context, s string) (decimal.Decimal, error) {
	select {
	case p.calls <- s:
	case <-ctx.Done():
		return decimal.Zero, ctx.Err()
	}
	if s == "TCS" {
		return decimal.Zero, errors.New("simulated outage")
	}
	return decimal.NewFromInt(1700), nil
}
func TestPricingWorker(t *testing.T) {
	db := testDB(t)
	if _, err := db.Exec("UPDATE stocks SET status='INACTIVE' WHERE symbol='INFY'"); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	log := logrus.New()
	log.SetOutput(io.Discard)
	provider := partialProvider{make(chan string, 8)}
	done := make(chan struct{})
	go func() {
		defer close(done)
		services.RunPricing(ctx, repository.Store{DB: db}, provider, 100*time.Millisecond, log)
	}()
	for _, expected := range []string{"RELIANCE", "TCS", "RELIANCE", "TCS"} {
		select {
		case got := <-provider.calls:
			if got != expected {
				t.Errorf("expected %s, got %s", expected, got)
			}
		case <-time.After(5 * time.Second):
			cancel()
			<-done
			t.Fatal("price refresh timed out")
		}
	}
	cancel()
	<-done
	var successful, failed, inactive int
	if err := db.QueryRow("SELECT count(*) FILTER(WHERE stock_id=1),count(*) FILTER(WHERE stock_id=2),count(*) FILTER(WHERE stock_id=3) FROM stock_prices").Scan(&successful, &failed, &inactive); err != nil {
		t.Fatal(err)
	}
	if successful < 10 || failed != 8 || inactive != 8 {
		t.Fatal(successful, failed, inactive)
	}
}
