# Stocky

Stocky is a Go API for rewarding users with fractional shares. If a user earns half a TCS share for a referral, their holdings go up by exactly half a share. Stocky pays the purchase price and fees and records them in its own ledger.

## Run locally

```sh
docker compose up --build -d
curl http://localhost:8080/health
```

On the first run, Compose creates the PostgreSQL schema and loads the sample data. Once the API is ready, the health check returns `{"status":"ok"}`. To change the local settings, copy `.env.example` to `.env` before starting Compose.

### Without Docker

Install Go 1.25+ and PostgreSQL 16+. Start PostgreSQL and set the credentials in `.env` to match a local role that can create a database. For a fresh setup, run these commands in a POSIX shell, editing the credentials after the copy step if needed.

```sh
cp .env.example .env
set -a
. ./.env
set +a
export PGHOST="$DB_HOST" PGPORT="$DB_PORT" PGUSER="$DB_USER" PGPASSWORD="$DB_PASSWORD"
createdb "$DB_NAME"
psql -v ON_ERROR_STOP=1 -d "$DB_NAME" -f migrations/001_schema.sql
psql -v ON_ERROR_STOP=1 -d "$DB_NAME" -f migrations/002_seed.sql
go run .
```

The default database is `assignment`. The seed includes users 101–103 and three stocks (RELIANCE, TCS and INFY). Each has a mock price at midnight IST for today and each of the past seven days, so you can try a backdated reward right away.

## API

Run the requests in `postman_collection.json` in order. The first request saves its timestamp and idempotency key for the retry examples. To try the same flow in a shell, run the block below once, then repeat just the `curl` command.

```sh
at=$(date -u +%Y-%m-%dT%H:%M:%SZ)
key="demo-101-$at"
curl -i http://localhost:8080/reward -H 'Content-Type: application/json' \
  -H "Idempotency-Key: $key" \
  -d "{\"userId\":101,\"stockSymbol\":\"TCS\",\"quantity\":\"0.500000\",\"rewardType\":\"REFERRAL\",\"rewardedAt\":\"$at\"}"
```

| Endpoint | What it does |
|---|---|
| `POST /reward` | Records an onboarding, referral or trading milestone reward. Use `ONBOARDING`, `REFERRAL` or `TRADING_MILESTONE` for `rewardType`. |
| `GET /today-stocks/:userId` | Lists today's rewards in timestamp order. |
| `GET /historical-inr/:userId` | Shows the daily INR value of shares earned through yesterday. |
| `GET /stats/:userId` | Groups today's rewards by symbol and gives the current value of all holdings. |
| `GET /portfolio/:userId` | Breaks the portfolio down by stock, with the quantity, latest price and INR value of each holding. |
| `GET /health` | Returns 200 when PostgreSQL responds and 503 when it's unavailable. |

These examples follow user 101's first reward, half a TCS share at a mock price of ₹3,900 per share.

**`POST /reward` — 201 Created**

```json
{
  "rewardId": "81af5c29-13e0-48a2-af45-a178eda2be98",
  "userId": 101,
  "stockSymbol": "TCS",
  "quantity": "0.500000",
  "rewardType": "REFERRAL",
  "rewardedAt": "2026-12-21T04:30:00Z",
  "status": "SUCCESS"
}
```

**`GET /today-stocks/101` — 200 OK**

```json
{
  "userId": 101,
  "date": "2026-12-21",
  "rewards": [
    {
      "rewardId": "81af5c29-13e0-48a2-af45-a178eda2be98",
      "userId": 101,
      "stockSymbol": "TCS",
      "quantity": "0.500000",
      "rewardType": "REFERRAL",
      "rewardedAt": "2026-12-21T04:30:00Z",
      "status": "SUCCESS"
    }
  ]
}
```

**`GET /stats/101` — 200 OK**

```json
{
  "userId": 101,
  "todayRewards": [
    {
      "stockSymbol": "TCS",
      "quantity": "0.500000"
    }
  ],
  "portfolioValueInr": "1950.0000",
  "hasStalePrices": false,
  "valuationComplete": true
}
```

**`GET /portfolio/101` — 200 OK**

```json
{
  "userId": 101,
  "holdings": [
    {
      "stockSymbol": "TCS",
      "quantity": "0.500000",
      "currentPrice": "3900.0000",
      "valueInr": "1950.0000",
      "priceAt": "2026-12-21T04:30:00Z",
      "isStale": false
    }
  ],
  "totalValueInr": "1950.0000",
  "valuationComplete": true,
  "hasStalePrices": false
}
```

An empty portfolio has `holdings: []` and a total of `"0.0000"`. If a holding has no price, its price, timestamp and value are `null`, as is the portfolio total. If the latest price is more than two hours old (the default threshold), the API uses it and marks it stale.

Errors include a code and a message, such as `{"error":{"code":"INVALID_QUANTITY","message":"Use a positive decimal with up to twelve integer and six fractional digits."}}`. Invalid input returns 400. An unknown user or stock returns 404. An inactive stock, a missing acquisition price or an allocation outside the supported range returns 422. Use the `X-Request-ID` response header to find the request in the logs.

## How prices and dates work

A reward uses the latest recorded price at or before its timestamp. Send a timestamp with a timezone and at most six fractional digits. Future timestamps are rejected. For daily reports, a new day starts at midnight in Asia/Kolkata.

Historical INR answers “What were the shares I earned that day worth?” For each stock, Stocky multiplies the quantity earned that day by the last mock price recorded that same day. The report starts on the first reward day and ends yesterday. A day with no rewards has a zero value. A day with rewards but a missing price has an unknown value. If the user has no past rewards, the history is empty.

**`GET /historical-inr/101` — example with a gap and a missing price**

```json
{
  "userId": 101,
  "history": [
    {
      "date": "2026-12-18",
      "valueInr": "1950.0000",
      "valuationComplete": true
    },
    {
      "date": "2026-12-19",
      "valueInr": "0.0000",
      "valuationComplete": true
    },
    {
      "date": "2026-12-20",
      "valueInr": null,
      "valuationComplete": false
    }
  ]
}
```

The price worker fetches one quote per active stock on startup and every hour by default. If a fetch fails, the worker logs the error and keeps the previous quote. Users who hold the same stock share its price history. Reading the latest quote when someone opens their portfolio avoids updating every user's balance each hour.

Share quantities carry six decimal places and INR amounts carry four. Stocky rounds the purchase cost, each fee and each stock's valuation half away from zero, then sums the rounded amounts. When an INR amount rounds to zero, the ledger still records the full share quantity.

## Storage and accounting

```mermaid
erDiagram
    USERS ||--o{ REWARD_EVENTS : receives
    STOCKS ||--o{ REWARD_EVENTS : identifies
    USERS ||--o{ USER_HOLDINGS : owns
    STOCKS ||--o{ USER_HOLDINGS : denominates
    STOCKS ||--o{ STOCK_PRICES : prices
    REWARD_EVENTS o|--o{ LEDGER_TRANSACTIONS : originates
    LEDGER_TRANSACTIONS ||--o{ LEDGER_ENTRIES : contains
    LEDGER_ACCOUNTS ||--o{ LEDGER_ENTRIES : records
    USERS o|--o{ LEDGER_ACCOUNTS : owns
    STOCKS o|--o{ LEDGER_ACCOUNTS : denominates
```

Each reward has two journal transactions. The table shows what happens when Stocky buys the shares and when the user receives them.

| Transaction | Debit | Credit |
|---|---|---|
| Purchase (INR) | Inventory at purchase cost and a separate expense for each fee | Company cash for the full bill |
| Purchase (shares) | Company inventory | External clearing |
| Reward (INR) | Reward expense | Inventory at purchase cost |
| Reward (shares) | User holdings | Company inventory |

The rates in `.env.example` are simulated. Brokerage, STT and stamp duty apply to the rounded purchase cost. GST applies to the rounded brokerage.

Before posting, the service checks that each entry is positive, has the right precision, and balances with the other entries in its currency or stock. PostgreSQL triggers block edits and deletions of posted records. Balance checks run in Go, so direct SQL inserts bypass them.

## What happens on a retry?

The reward, both journals and the holdings update commit in one PostgreSQL transaction. If the client loses the response, it can send the same request with the same `Idempotency-Key`. The first successful request gets 201. A matching retry gets 200 and the original reward ID. Reusing the key for a different request gets 409.

A database lock serializes requests that use the same key, and a unique constraint prevents duplicate events. Stocky compares the user ID, symbol, reward type, quantity and timestamp after normalization. It saves the symbol used at the time of the reward so a later rename or delisting doesn't change the replay.

The ledger keeps the full accounting history. The `user_holdings` table keeps one balance per user and stock so portfolio reads can skip replaying that history. PostgreSQL increments the balance atomically when two rewards arrive together. Each report reads a single database snapshot.

## Code and tests

`main.go` starts the Gin server and price worker. HTTP handlers live in `handlers/`, reward and valuation logic in `services/`, and SQL queries in `repository/`. The schema and seed data are in `migrations/`.

```sh
go fmt ./...
go vet ./...
go test ./...
go build ./...
```

To include the PostgreSQL integration tests, point `STOCKY_TEST_ADMIN_URL` at a local test cluster. The database role needs `CREATEDB`.

```sh
STOCKY_TEST_ADMIN_URL='postgres://postgres:postgres@localhost:5432/postgres?sslmode=disable' go test -count=1 -v ./...
```

The integration suite creates a fresh database, applies both migrations and drops the database when it finishes. It checks reward retries, concurrent writes, rollback, historical valuations and price refresh failures against PostgreSQL. If the connection URL is unset, Go skips the two integration tests.
