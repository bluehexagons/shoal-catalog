package app

import (
	"context"
	"database/sql"
	"fmt"
)

func mergeTrades(ctx context.Context, source *sql.DB, tx *sql.Tx, uid string, items map[string]string) (map[string]string, error) {
	ids := map[string]string{}
	rows, err := source.QueryContext(ctx, `SELECT id,trade_date,counterparty,notes,currency,cash_paid_minor,cash_received_minor,created_at,reversed_at,reversal_reason FROM trades`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		t, e := scanTrade(rows)
		if e != nil {
			err = e
			break
		}
		old := t.ID
		t.ID = id()
		ids[old] = t.ID
		_, err = tx.ExecContext(ctx, `INSERT INTO trades(id,owner_id,trade_date,counterparty,notes,currency,cash_paid_minor,cash_received_minor,created_at,reversed_at,reversal_reason,payload_hash) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, t.ID, uid, t.TradeDate, t.Counterparty, t.Notes, t.Currency, t.CashPaid, t.CashReceived, t.CreatedAt, t.ReversedAt, t.ReversalReason, "imported:"+t.ID)
		if err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = source.QueryContext(ctx, `SELECT trade_id,item_id,quantity,prior_status,title,sku FROM trade_outgoing`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tradeID, itemID, prior, title, sku string
		var qty int
		if err = rows.Scan(&tradeID, &itemID, &qty, &prior, &title, &sku); err != nil {
			break
		}
		if ids[tradeID] == "" || items[itemID] == "" {
			err = fmt.Errorf("missing outgoing trade reference")
			break
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO trade_outgoing VALUES(?,?,?,?,?,?)`, ids[tradeID], items[itemID], qty, prior, title, sku)
		if err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = source.QueryContext(ctx, `SELECT trade_id,item_id,quantity,title FROM trade_incoming`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var tradeID, itemID, title string
		var qty int
		if err = rows.Scan(&tradeID, &itemID, &qty, &title); err != nil {
			break
		}
		if ids[tradeID] == "" || items[itemID] == "" {
			err = fmt.Errorf("missing received trade reference")
			break
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO trade_incoming VALUES(?,?,?,?)`, ids[tradeID], items[itemID], qty, title)
		if err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	return ids, err
}
