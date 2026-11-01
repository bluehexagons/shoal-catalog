package app

import (
	"database/sql"
	"net/http"
	"time"
)

func (s *Server) bulkItems(w http.ResponseWriter, r *http.Request) {
	var input struct {
		IDs        []string `json:"ids"`
		Status     *string  `json:"status"`
		LocationID *string  `json:"locationId"`
		Archive    bool     `json:"archive"`
	}
	if !decode(w, r, &input) {
		return
	}
	if len(input.IDs) == 0 || len(input.IDs) > 1000 || (input.Status == nil && input.LocationID == nil && !input.Archive) {
		fail(w, 400, "choose 1–1000 items and a change")
		return
	}
	if input.Status != nil {
		switch *input.Status {
		case "owned", "available", "reserved", "sold", "traded":
		default:
			fail(w, 400, "invalid status")
			return
		}
	}
	uid := s.userID(r)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	changed := 0
	seen := map[string]bool{}
	for _, iid := range input.IDs {
		if seen[iid] {
			fail(w, 400, "duplicate item selection")
			return
		}
		seen[iid] = true
		var cid, status string
		var total, remaining int
		var archived sql.NullString
		if err = tx.QueryRowContext(r.Context(), `SELECT i.collection_id,i.status,i.quantity,i.remaining_quantity,i.archived_at FROM items i JOIN collections c ON c.id=i.collection_id WHERE i.id=? AND c.owner_id=?`, iid, uid).Scan(&cid, &status, &total, &remaining, &archived); err != nil {
			fail(w, 404, "selected item not found or archived")
			return
		}
		if archived.Valid {
			if input.Archive && input.Status == nil && input.LocationID == nil {
				continue // Archive-only retries and mixed imports are idempotent.
			}
			fail(w, 404, "selected item not found or archived")
			return
		}
		changed++
		if input.LocationID != nil && *input.LocationID != "" {
			var n int
			if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM locations WHERE id=? AND collection_id=?`, *input.LocationID, cid).Scan(&n); err != nil || n != 1 {
				fail(w, 400, "selected location must belong to every selected item's collection")
				return
			}
		}
		if input.Status != nil {
			status = *input.Status
			var sold int
			if err = tx.QueryRowContext(r.Context(), `SELECT COALESCE(SUM(quantity),0) FROM sales WHERE item_id=? AND NOT EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`, iid).Scan(&sold); err != nil {
				fail(w, 500, "database error")
				return
			}
			var transferred int
			if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM item_splits WHERE source_id=?`, iid).Scan(&transferred); err != nil {
				fail(w, 500, "database error")
				return
			}
			var traded int
			if err = tx.QueryRowContext(r.Context(), activeTradeUnits, iid).Scan(&traded); err != nil {
				fail(w, 500, "database error")
				return
			}
			remaining = total - sold - transferred - traded
			if status == "sold" || status == "traded" {
				remaining = 0
			} else if remaining <= 0 {
				fail(w, 409, "a selected item has no stock remaining")
				return
			}
			_, err = tx.ExecContext(r.Context(), `UPDATE items SET status=?,remaining_quantity=? WHERE id=?`, status, remaining, iid)
		}
		if err == nil && input.LocationID != nil {
			var old sql.NullString
			err = tx.QueryRowContext(r.Context(), `SELECT location_id FROM items WHERE id=?`, iid).Scan(&old)
			if err == nil {
				_, err = tx.ExecContext(r.Context(), `UPDATE items SET location_id=NULLIF(?,'') WHERE id=?`, *input.LocationID, iid)
			}
			if err == nil && old.String != *input.LocationID {
				err = insertEvent(r.Context(), tx, iid, "moved", old.String+" -> "+*input.LocationID)
			}
		}
		now := time.Now().UTC().Format(time.RFC3339)
		if err == nil && input.Archive {
			_, err = tx.ExecContext(r.Context(), `UPDATE items SET archived_at=? WHERE id=?`, now, iid)
		}
		if err == nil && (input.Archive || status == "sold" || status == "traded") {
			_, err = tx.ExecContext(r.Context(), `UPDATE listings SET state='ended',updated_at=? WHERE item_id=? AND state IN ('ready','posted')`, now, iid)
		}
		if err == nil {
			kind := "bulk updated"
			if input.Archive {
				kind = "archived"
			}
			err = insertEvent(r.Context(), tx, iid, kind, "")
		}
		if err != nil {
			fail(w, 500, "bulk change failed")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, 500, "bulk change failed")
		return
	}
	jsonOut(w, 200, map[string]int{"changed": changed})
}
