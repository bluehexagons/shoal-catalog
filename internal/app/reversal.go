package app

import (
	"database/sql"
	"net/http"
	"strings"
	"time"
)

func (s *Server) reverseSale(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedListingItem(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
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
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	sale, err := scanSale(tx.QueryRowContext(r.Context(), saleSelect+` WHERE id=? AND item_id=?`, r.PathValue("saleId"), item.ID))
	if err != nil {
		fail(w, 404, "sale not found")
		return
	}
	if sale.ReversedAt != "" {
		if sale.ReversalReason != input.Reason {
			fail(w, 409, "sale was already reversed with a different reason")
			return
		}
		jsonOut(w, 200, sale)
		return
	}
	var total, remaining int
	var status string
	var archived sql.NullString
	if err = tx.QueryRowContext(r.Context(), `SELECT quantity,remaining_quantity,status,archived_at FROM items WHERE id=?`, item.ID).Scan(&total, &remaining, &status, &archived); err != nil {
		fail(w, 500, "database error")
		return
	}
	var sold int
	if err = tx.QueryRowContext(r.Context(), `SELECT COALESCE(SUM(quantity),0) FROM sales WHERE item_id=? AND NOT EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`, item.ID).Scan(&sold); err != nil {
		fail(w, 500, "database error")
		return
	}
	var transferred int
	if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM item_splits WHERE source_id=?`, item.ID).Scan(&transferred); err != nil {
		fail(w, 500, "database error")
		return
	}
	var traded int
	if err = tx.QueryRowContext(r.Context(), activeTradeUnits, item.ID).Scan(&traded); err != nil {
		fail(w, 500, "database error")
		return
	}
	if archived.Valid || remaining != total-sold-transferred-traded || remaining+sale.Quantity > total-transferred-traded {
		fail(w, 409, "item stock or status changed; review it before reversing this sale")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = tx.ExecContext(r.Context(), `INSERT INTO sale_reversals(sale_id,reason,created_at) VALUES(?,?,?)`, sale.ID, input.Reason, now)
	if status == "sold" || status == "traded" {
		status = sale.PriorStatus
		if status != "available" && status != "reserved" {
			status = "owned"
		}
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE items SET remaining_quantity=remaining_quantity+?,status=? WHERE id=?`, sale.Quantity, status, item.ID)
	}
	if err == nil {
		err = insertEvent(r.Context(), tx, item.ID, "sale reversed", input.Reason)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not reverse sale")
		return
	}
	sale.ReversedAt = now
	sale.ReversalReason = input.Reason
	jsonOut(w, 200, sale)
}
