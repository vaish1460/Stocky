package repository

import (
	"context"
	"database/sql"
	"fmt"
	"stocky/models"
)

func Post(ctx context.Context, tx *sql.Tx, reward, kind string, entries []models.Entry) error {
	var id string
	if err := tx.QueryRowContext(ctx, "INSERT INTO ledger_transactions(reward_event_id,transaction_type) VALUES($1,$2) RETURNING id", reward, kind).Scan(&id); err != nil {
		return err
	}
	for _, e := range entries {
		unit := "INR"
		if e.Stock != 0 {
			unit = "SHARE"
		}
		key := fmt.Sprintf("%s/%d/%d", e.Account, e.Stock, e.User)
		_, err := tx.ExecContext(ctx, `INSERT INTO ledger_accounts(account_key,account_type,unit_type,user_id,stock_id)
 VALUES($1,$2,$3,NULLIF($4::bigint,0),NULLIF($5::bigint,0)) ON CONFLICT(account_key) DO NOTHING`, key, e.Account, unit, e.User, e.Stock)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO ledger_entries(transaction_id,account_id,direction,amount)
 VALUES($1,(SELECT id FROM ledger_accounts WHERE account_key=$2),$3,$4)`, id, key, e.Direction, e.Amount)
		if err != nil {
			return err
		}
	}
	return nil
}
