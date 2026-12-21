BEGIN;
CREATE TABLE users (
 id bigint PRIMARY KEY, name text NOT NULL, created_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE stocks (
 id bigint PRIMARY KEY, symbol text UNIQUE NOT NULL, company_name text NOT NULL,
 status text NOT NULL CHECK(status IN ('ACTIVE','INACTIVE','DELISTED')),
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE TABLE stock_prices (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, stock_id bigint NOT NULL REFERENCES stocks,
 price numeric(18,4) NOT NULL CHECK(price>0), price_at timestamptz NOT NULL,
 fetched_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX price_lookup ON stock_prices(stock_id,price_at DESC);
CREATE TABLE reward_events (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), idempotency_key varchar(200) UNIQUE NOT NULL,
 request_fingerprint text NOT NULL, user_id bigint NOT NULL REFERENCES users, stock_id bigint NOT NULL REFERENCES stocks,
 symbol_at_reward text NOT NULL, quantity numeric(18,6) NOT NULL CHECK(quantity>0),
 purchase_price numeric(18,4) NOT NULL CHECK(purchase_price>0),
 reward_type text NOT NULL CHECK(reward_type IN ('ONBOARDING','REFERRAL','TRADING_MILESTONE')),
 status text NOT NULL DEFAULT 'SUCCESS' CHECK(status='SUCCESS'), rewarded_at timestamptz NOT NULL,
 created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX user_reward_time ON reward_events(user_id,rewarded_at);
CREATE TABLE user_holdings (
 user_id bigint REFERENCES users, stock_id bigint REFERENCES stocks, quantity numeric(18,6) NOT NULL CHECK(quantity>=0),
 updated_at timestamptz NOT NULL DEFAULT now(), PRIMARY KEY(user_id,stock_id)
);
CREATE TABLE ledger_accounts (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, account_key text UNIQUE NOT NULL, account_type text NOT NULL,
 unit_type text NOT NULL CHECK(unit_type IN ('INR','SHARE')), user_id bigint REFERENCES users, stock_id bigint REFERENCES stocks,
 CHECK((unit_type='SHARE')=(stock_id IS NOT NULL))
);
CREATE TABLE ledger_transactions (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(), reward_event_id uuid REFERENCES reward_events,
 transaction_type text NOT NULL, reference_id uuid REFERENCES ledger_transactions, created_at timestamptz NOT NULL DEFAULT now(),
 UNIQUE(reward_event_id,transaction_type)
);
CREATE TABLE ledger_entries (
 id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY, transaction_id uuid NOT NULL REFERENCES ledger_transactions,
 account_id bigint NOT NULL REFERENCES ledger_accounts, direction text NOT NULL CHECK(direction IN ('DEBIT','CREDIT')),
 amount numeric(24,6) NOT NULL CHECK(amount>0), created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX entry_transaction ON ledger_entries(transaction_id);
CREATE INDEX entry_account ON ledger_entries(account_id);
CREATE FUNCTION reject_edit() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN RAISE EXCEPTION 'posted records are immutable'; END; $$;
DO $$ DECLARE t text; BEGIN
 FOREACH t IN ARRAY ARRAY['reward_events','ledger_entries','ledger_transactions','ledger_accounts','stock_prices'] LOOP
 EXECUTE format('CREATE TRIGGER immutable BEFORE UPDATE OR DELETE OR TRUNCATE ON %I FOR EACH STATEMENT EXECUTE FUNCTION reject_edit()',t);
 END LOOP;
END; $$;
COMMIT;
