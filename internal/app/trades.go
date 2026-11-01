package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

func migrateTrades(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS trades(id TEXT PRIMARY KEY,owner_id TEXT NOT NULL REFERENCES users(id),trade_date TEXT NOT NULL,counterparty TEXT NOT NULL,notes TEXT NOT NULL,currency TEXT NOT NULL,cash_paid_minor INTEGER NOT NULL,cash_received_minor INTEGER NOT NULL,created_at TEXT NOT NULL,reversed_at TEXT NOT NULL DEFAULT '',reversal_reason TEXT NOT NULL DEFAULT '',payload_hash TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS trades_owner_date ON trades(owner_id,trade_date DESC,id)`,
		`CREATE TABLE IF NOT EXISTS trade_outgoing(trade_id TEXT NOT NULL REFERENCES trades(id),item_id TEXT NOT NULL REFERENCES items(id),quantity INTEGER NOT NULL CHECK(quantity>0),prior_status TEXT NOT NULL,title TEXT NOT NULL,sku TEXT NOT NULL,PRIMARY KEY(trade_id,item_id))`,
		`CREATE INDEX IF NOT EXISTS trade_outgoing_item ON trade_outgoing(item_id,trade_id)`,
		`CREATE TABLE IF NOT EXISTS trade_incoming(trade_id TEXT NOT NULL REFERENCES trades(id),item_id TEXT NOT NULL REFERENCES items(id),quantity INTEGER NOT NULL CHECK(quantity>0),title TEXT NOT NULL,PRIMARY KEY(trade_id,item_id),UNIQUE(item_id))`,
		`PRAGMA user_version=11`,
	} {
		if _, err = tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const activeTradeUnits = `SELECT COALESCE(SUM(o.quantity),0) FROM trade_outgoing o JOIN trades t ON t.id=o.trade_id WHERE o.item_id=? AND t.reversed_at=''`

type TradeLine struct {
	ItemID   string `json:"itemId"`
	Quantity int    `json:"quantity"`
	Title    string `json:"title"`
	SKU      string `json:"sku,omitempty"`
}
type Trade struct {
	ID             string      `json:"id"`
	TradeDate      string      `json:"tradeDate"`
	Counterparty   string      `json:"counterparty"`
	Notes          string      `json:"notes"`
	Currency       string      `json:"currency"`
	CashPaid       int64       `json:"cashPaidMinor"`
	CashReceived   int64       `json:"cashReceivedMinor"`
	CreatedAt      string      `json:"createdAt"`
	ReversedAt     string      `json:"reversedAt"`
	ReversalReason string      `json:"reversalReason"`
	Outgoing       []TradeLine `json:"outgoing,omitempty"`
	Incoming       []TradeLine `json:"incoming,omitempty"`
}

const tradeSelect = `SELECT id,trade_date,counterparty,notes,currency,cash_paid_minor,cash_received_minor,created_at,reversed_at,reversal_reason FROM trades`

func scanTrade(row interface{ Scan(...any) error }) (Trade, error) {
	var t Trade
	err := row.Scan(&t.ID, &t.TradeDate, &t.Counterparty, &t.Notes, &t.Currency, &t.CashPaid, &t.CashReceived, &t.CreatedAt, &t.ReversedAt, &t.ReversalReason)
	return t, err
}

type tradeInput struct {
	ID           string `json:"id"`
	TradeDate    string `json:"tradeDate"`
	Counterparty string `json:"counterparty"`
	Notes        string `json:"notes"`
	Currency     string `json:"currency"`
	CashPaid     int64  `json:"cashPaidMinor"`
	CashReceived int64  `json:"cashReceivedMinor"`
	Outgoing     []struct {
		ItemID            string `json:"itemId"`
		Quantity          int    `json:"quantity"`
		ExpectedRemaining int    `json:"expectedRemaining"`
	} `json:"outgoing"`
	Incoming []struct {
		CollectionID string `json:"collectionId"`
		Title        string `json:"title"`
		Kind         string `json:"kind"`
		Condition    string `json:"condition"`
		Quantity     int    `json:"quantity"`
		Notes        string `json:"notes"`
		Cost         *int64 `json:"costMinor"`
	} `json:"incoming"`
}

func validateTradeInput(in *tradeInput) string {
	in.Counterparty = strings.TrimSpace(in.Counterparty)
	in.Notes = strings.TrimSpace(in.Notes)
	day, err := time.Parse("2006-01-02", in.TradeDate)
	if !validOperationID(in.ID) || err != nil || day.Format("2006-01-02") != in.TradeDate || len(in.Counterparty) > 100 || strings.ContainsAny(in.Counterparty, "\r\n\t") || len(in.Notes) > 10000 || !validCurrency(in.Currency) || in.CashPaid < 0 || in.CashPaid > 100000000000 || in.CashReceived < 0 || in.CashReceived > 100000000000 || (in.CashPaid > 0 && in.CashReceived > 0) || len(in.Outgoing) > 100 || len(in.Incoming) > 100 {
		return "invalid trade details"
	}
	if (len(in.Outgoing) == 0 && in.CashPaid == 0) || (len(in.Incoming) == 0 && in.CashReceived == 0) {
		return "record something given and something received"
	}
	seen := map[string]bool{}
	for _, line := range in.Outgoing {
		if line.ItemID == "" || line.Quantity < 1 || line.Quantity > 1000000 || line.ExpectedRemaining < line.Quantity || seen[line.ItemID] {
			return "invalid outgoing items"
		}
		seen[line.ItemID] = true
	}
	for i := range in.Incoming {
		line := &in.Incoming[i]
		item := Item{Title: line.Title, Kind: line.Kind, Condition: line.Condition, Status: "owned", Quantity: line.Quantity, Notes: line.Notes, Cost: line.Cost, Currency: in.Currency, Details: map[string]string{}}
		if msg := validateItemFields(&item); msg != "" || line.CollectionID == "" {
			return "invalid received item: " + msg
		}
		line.Title = item.Title
		line.Kind = item.Kind
	}
	return ""
}
func (s *Server) trades(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	if r.Method == "GET" {
		limit, offset, err := pageParams(r.URL.Query())
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		page := struct {
			Trades []Trade `json:"trades"`
			Total  int     `json:"total"`
			Limit  int     `json:"limit"`
			Offset int     `json:"offset"`
		}{Trades: []Trade{}, Limit: limit, Offset: offset}
		if err = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM trades WHERE owner_id=?`, uid).Scan(&page.Total); err != nil {
			fail(w, 500, "trades unavailable")
			return
		}
		rows, err := s.db.QueryContext(r.Context(), tradeSelect+` WHERE owner_id=? ORDER BY trade_date DESC,created_at DESC,id DESC LIMIT ? OFFSET ?`, uid, limit, offset)
		if err != nil {
			fail(w, 500, "trades unavailable")
			return
		}
		defer rows.Close()
		for rows.Next() {
			trade, e := scanTrade(rows)
			if e != nil {
				fail(w, 500, "trades unavailable")
				return
			}
			page.Trades = append(page.Trades, trade)
		}
		if rows.Err() != nil {
			fail(w, 500, "trades unavailable")
			return
		}
		jsonOut(w, 200, page)
		return
	}
	var input tradeInput
	if !decode(w, r, &input) {
		return
	}
	if msg := validateTradeInput(&input); msg != "" {
		fail(w, 400, msg)
		return
	}
	payload, _ := json.Marshal(input)
	digest := hash(string(payload))
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	defer tx.Rollback()
	var priorOwner, priorHash string
	err = tx.QueryRowContext(r.Context(), `SELECT owner_id,payload_hash FROM trades WHERE id=?`, input.ID).Scan(&priorOwner, &priorHash)
	if err == nil {
		if priorOwner != uid || priorHash != digest {
			fail(w, 409, "trade ID already used")
			return
		}
		jsonOut(w, 200, map[string]string{"id": input.ID})
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		fail(w, 500, "trade unavailable")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = tx.ExecContext(r.Context(), `INSERT INTO trades(id,owner_id,trade_date,counterparty,notes,currency,cash_paid_minor,cash_received_minor,created_at,payload_hash) VALUES(?,?,?,?,?,?,?,?,?,?)`, input.ID, uid, input.TradeDate, input.Counterparty, input.Notes, input.Currency, input.CashPaid, input.CashReceived, now, digest)
	if err != nil {
		fail(w, 500, "could not record trade")
		return
	}
	for _, line := range input.Outgoing {
		var status, title, sku string
		var remaining int
		var archived sql.NullString
		err = tx.QueryRowContext(r.Context(), `SELECT i.status,i.title,i.sku,i.remaining_quantity,i.archived_at FROM items i JOIN collections c ON c.id=i.collection_id WHERE i.id=? AND c.owner_id=?`, line.ItemID, uid).Scan(&status, &title, &sku, &remaining, &archived)
		if err == sql.ErrNoRows {
			fail(w, 404, "outgoing item not found")
			return
		}
		if err != nil {
			fail(w, 500, "trade unavailable")
			return
		}
		if archived.Valid || status == "sold" || status == "traded" || remaining != line.ExpectedRemaining || remaining < line.Quantity {
			fail(w, 409, "outgoing stock changed; reload and review the trade")
			return
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO trade_outgoing VALUES(?,?,?,?,?,?)`, input.ID, line.ItemID, line.Quantity, status, title, sku)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `UPDATE items SET remaining_quantity=remaining_quantity-?,status=CASE WHEN remaining_quantity=? THEN 'traded' ELSE status END WHERE id=?`, line.Quantity, line.Quantity, line.ItemID)
		}
		if err == nil && remaining == line.Quantity {
			_, err = tx.ExecContext(r.Context(), `UPDATE listings SET state='ended',updated_at=? WHERE item_id=? AND state IN ('ready','posted')`, now, line.ItemID)
		}
		if err == nil {
			err = insertEvent(r.Context(), tx, line.ItemID, "trade given", input.ID)
		}
		if err != nil {
			fail(w, 500, "could not record trade")
			return
		}
	}
	for _, line := range input.Incoming {
		var n int
		err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM collections WHERE id=? AND owner_id=?`, line.CollectionID, uid).Scan(&n)
		if err != nil {
			fail(w, 500, "trade unavailable")
			return
		}
		if n != 1 {
			fail(w, 404, "received item collection not found")
			return
		}
		iid := id()
		_, err = tx.ExecContext(r.Context(), `INSERT INTO items(id,collection_id,family_id,title,kind,condition,status,notes,quantity,remaining_quantity,created_at,details_json,cost_minor,currency) VALUES(?,?,?,?,?,?,'owned',?,?,?,?,'{}',?,?)`, iid, line.CollectionID, iid, line.Title, line.Kind, line.Condition, line.Notes, line.Quantity, line.Quantity, now, line.Cost, input.Currency)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO trade_incoming VALUES(?,?,?,?)`, input.ID, iid, line.Quantity, line.Title)
		}
		if err == nil {
			err = insertEvent(r.Context(), tx, iid, "trade received", input.ID)
		}
		if err != nil {
			fail(w, 500, "could not record trade")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, "could not record trade")
		return
	}
	jsonOut(w, 201, map[string]string{"id": input.ID})
}
func (s *Server) trade(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	t, err := scanTrade(s.db.QueryRowContext(r.Context(), tradeSelect+` WHERE id=? AND owner_id=?`, r.PathValue("id"), uid))
	if err == sql.ErrNoRows {
		fail(w, 404, "trade not found")
		return
	}
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	t.Outgoing = []TradeLine{}
	t.Incoming = []TradeLine{}
	rows, err := s.db.QueryContext(r.Context(), `SELECT item_id,quantity,title,sku FROM trade_outgoing WHERE trade_id=? ORDER BY item_id`, t.ID)
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	for rows.Next() {
		var line TradeLine
		if err = rows.Scan(&line.ItemID, &line.Quantity, &line.Title, &line.SKU); err != nil {
			break
		}
		t.Outgoing = append(t.Outgoing, line)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	rows, err = s.db.QueryContext(r.Context(), `SELECT item_id,quantity,title FROM trade_incoming WHERE trade_id=? ORDER BY item_id`, t.ID)
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	for rows.Next() {
		var line TradeLine
		if err = rows.Scan(&line.ItemID, &line.Quantity, &line.Title); err != nil {
			break
		}
		t.Incoming = append(t.Incoming, line)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	jsonOut(w, 200, t)
}

func (s *Server) reverseTrade(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	var input struct {
		Reason string `json:"reason"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Reason = strings.TrimSpace(input.Reason)
	if input.Reason == "" || len(input.Reason) > 1000 {
		fail(w, 400, "enter a reversal reason of 1–1000 characters")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	defer tx.Rollback()
	var reversed, reason string
	err = tx.QueryRowContext(r.Context(), `SELECT reversed_at,reversal_reason FROM trades WHERE id=? AND owner_id=?`, r.PathValue("id"), uid).Scan(&reversed, &reason)
	if err == sql.ErrNoRows {
		fail(w, 404, "trade not found")
		return
	}
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	if reversed != "" {
		if reason != input.Reason {
			fail(w, 409, "trade was already reversed with a different reason")
			return
		}
		jsonOut(w, 200, map[string]bool{"reversed": true})
		return
	}
	type line struct {
		item     string
		quantity int
		prior    string
	}
	outgoing := []line{}
	incoming := []line{}
	rows, err := tx.QueryContext(r.Context(), `SELECT item_id,quantity,prior_status FROM trade_outgoing WHERE trade_id=?`, r.PathValue("id"))
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	for rows.Next() {
		var l line
		if err = rows.Scan(&l.item, &l.quantity, &l.prior); err != nil {
			break
		}
		outgoing = append(outgoing, l)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	rows, err = tx.QueryContext(r.Context(), `SELECT item_id,quantity FROM trade_incoming WHERE trade_id=?`, r.PathValue("id"))
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	for rows.Next() {
		var l line
		if err = rows.Scan(&l.item, &l.quantity); err != nil {
			break
		}
		incoming = append(incoming, l)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "trade unavailable")
		return
	}
	for _, l := range outgoing {
		var total, remaining, sold, split, traded int
		var archived sql.NullString
		var status string
		err = tx.QueryRowContext(r.Context(), `SELECT quantity,remaining_quantity,status,archived_at FROM items WHERE id=?`, l.item).Scan(&total, &remaining, &status, &archived)
		if err == nil {
			err = tx.QueryRowContext(r.Context(), `SELECT COALESCE(SUM(quantity),0) FROM sales WHERE item_id=? AND NOT EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`, l.item).Scan(&sold)
		}
		if err == nil {
			err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM item_splits WHERE source_id=?`, l.item).Scan(&split)
		}
		if err == nil {
			err = tx.QueryRowContext(r.Context(), activeTradeUnits, l.item).Scan(&traded)
		}
		if err != nil {
			fail(w, 500, "trade unavailable")
			return
		}
		if archived.Valid || remaining != total-sold-split-traded || remaining+l.quantity > total-sold-split {
			fail(w, 409, "outgoing item stock changed; restore and review it before reversing")
			return
		}
	}
	for _, l := range incoming {
		var total, remaining, sold, split, traded int
		var archived sql.NullString
		var status string
		err = tx.QueryRowContext(r.Context(), `SELECT quantity,remaining_quantity,status,archived_at FROM items WHERE id=?`, l.item).Scan(&total, &remaining, &status, &archived)
		if err == nil {
			err = tx.QueryRowContext(r.Context(), `SELECT COALESCE(SUM(quantity),0) FROM sales WHERE item_id=? AND NOT EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`, l.item).Scan(&sold)
		}
		if err == nil {
			err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM item_splits WHERE source_id=?`, l.item).Scan(&split)
		}
		if err == nil {
			err = tx.QueryRowContext(r.Context(), activeTradeUnits, l.item).Scan(&traded)
		}
		if err != nil {
			fail(w, 500, "trade unavailable")
			return
		}
		if archived.Valid || status == "sold" || status == "traded" || total != l.quantity || remaining != l.quantity || sold != 0 || split != 0 || traded != 0 {
			fail(w, 409, "received item stock changed; restore all received units before reversing")
			return
		}
	}
	now := time.Now().UTC().Format(time.RFC3339)
	for _, l := range outgoing {
		_, err = tx.ExecContext(r.Context(), `UPDATE items SET remaining_quantity=remaining_quantity+?,status=CASE WHEN status IN ('sold','traded') THEN ? ELSE status END WHERE id=?`, l.quantity, l.prior, l.item)
		if err == nil {
			err = insertEvent(r.Context(), tx, l.item, "trade reversed", r.PathValue("id"))
		}
		if err != nil {
			fail(w, 500, "could not reverse trade")
			return
		}
	}
	for _, l := range incoming {
		_, err = tx.ExecContext(r.Context(), `UPDATE items SET archived_at=? WHERE id=?`, now, l.item)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `UPDATE listings SET state='ended',updated_at=? WHERE item_id=? AND state IN ('ready','posted')`, now, l.item)
		}
		if err == nil {
			err = insertEvent(r.Context(), tx, l.item, "trade reversed", r.PathValue("id"))
		}
		if err != nil {
			fail(w, 500, "could not reverse trade")
			return
		}
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE trades SET reversed_at=?,reversal_reason=? WHERE id=?`, now, input.Reason, r.PathValue("id"))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not reverse trade")
		return
	}
	jsonOut(w, 200, map[string]bool{"reversed": true})
}
