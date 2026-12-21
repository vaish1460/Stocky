package repository

import (
	"context"
	"database/sql"
	"stocky/models"
	"time"
)

func Today(ctx context.Context, tx *sql.Tx, user int64, start, end time.Time) ([]models.Reward, error) {
	rows, e := tx.QueryContext(ctx, `SELECT id,symbol_at_reward,quantity,reward_type,rewarded_at,status FROM reward_events
 WHERE user_id=$1 AND rewarded_at >= $2 AND rewarded_at < $3 ORDER BY rewarded_at,id`, user, start, end)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.Reward{}
	for rows.Next() {
		r := models.Reward{}
		r.UserID = user
		if e = rows.Scan(&r.ID, &r.Symbol, &r.Quantity, &r.Type, &r.At, &r.Status); e != nil {
			return nil, e
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
func Groups(ctx context.Context, tx *sql.Tx, user int64, start, end time.Time) ([]models.Group, error) {
	rows, e := tx.QueryContext(ctx, `SELECT s.symbol,sum(r.quantity) FROM reward_events r JOIN stocks s ON s.id=r.stock_id WHERE user_id=$1 AND rewarded_at >= $2 AND rewarded_at < $3 GROUP BY s.symbol ORDER BY s.symbol`, user, start, end)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.Group{}
	for rows.Next() {
		var g models.Group
		if e = rows.Scan(&g.Symbol, &g.Quantity); e != nil {
			return nil, e
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
func Holdings(ctx context.Context, tx *sql.Tx, user int64, now time.Time) ([]models.Holding, error) {
	rows, e := tx.QueryContext(ctx, `SELECT s.symbol,h.quantity,p.price,p.price_at FROM user_holdings h JOIN stocks s ON s.id=h.stock_id
 LEFT JOIN LATERAL(SELECT price,price_at FROM stock_prices WHERE stock_id=h.stock_id AND price_at<=$2 ORDER BY price_at DESC LIMIT 1)p ON true
 WHERE h.user_id=$1 AND h.quantity>0 ORDER BY s.symbol`, user, now)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.Holding{}
	for rows.Next() {
		var h models.Holding
		if e = rows.Scan(&h.Symbol, &h.Quantity, &h.Price, &h.At); e != nil {
			return nil, e
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
func History(ctx context.Context, tx *sql.Tx, user int64, start time.Time) ([]models.Day, error) {
	rows, e := tx.QueryContext(ctx, `WITH quantities AS (
 SELECT (rewarded_at AT TIME ZONE 'Asia/Kolkata')::date AS day,stock_id,sum(quantity) AS qty
 FROM reward_events WHERE user_id=$1 AND rewarded_at<$2 GROUP BY 1,2
 ), days AS (
 SELECT generate_series((SELECT min(day) FROM quantities)::timestamp,
 ($2::timestamptz AT TIME ZONE 'Asia/Kolkata')-interval '1 day',interval '1 day') AS day
 )
 SELECT to_char(d.day,'YYYY-MM-DD'),
 CASE WHEN count(q.stock_id)=count(p.price) THEN coalesce(sum(round(q.qty*p.price,4)),0.0000)::text END
 FROM days d LEFT JOIN quantities q ON d.day=q.day
 LEFT JOIN LATERAL(SELECT price FROM stock_prices WHERE stock_id=q.stock_id
 AND price_at >= (d.day AT TIME ZONE 'Asia/Kolkata') AND price_at < ((d.day+interval '1 day') AT TIME ZONE 'Asia/Kolkata')
 ORDER BY price_at DESC LIMIT 1)p ON true GROUP BY d.day ORDER BY d.day`, user, start)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	out := []models.Day{}
	for rows.Next() {
		var d models.Day
		if e = rows.Scan(&d.Date, &d.Value); e != nil {
			return nil, e
		}
		d.Complete = d.Value != nil
		out = append(out, d)
	}
	return out, rows.Err()
}
