package app

import (
	"database/sql"
	"errors"
	"net/http"
)

type Event struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"createdAt"`
}

type historyPage struct {
	Events []Event `json:"events"`
	Total  int     `json:"total"`
	Limit  int     `json:"limit"`
	Offset int     `json:"offset"`
}

func (s *Server) itemHistory(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedItemRecord(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
	limit, offset, err := pageParams(r.URL.Query())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	page := historyPage{Events: []Event{}, Limit: limit, Offset: offset}
	if err = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM events WHERE item_id=?`, item.ID).Scan(&page.Total); err != nil {
		fail(w, 500, "history unavailable")
		return
	}
	// Preserve write order when several actions share a second, rather than
	// ordering those actions by their random IDs.
	rows, err := s.db.QueryContext(r.Context(), `SELECT id,type,detail,created_at FROM events WHERE item_id=? ORDER BY created_at DESC,rowid DESC LIMIT ? OFFSET ?`, item.ID, limit, offset)
	if err != nil {
		fail(w, 500, "history unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var event Event
		if err = rows.Scan(&event.ID, &event.Type, &event.Detail, &event.CreatedAt); err != nil {
			fail(w, 500, "history unavailable")
			return
		}
		page.Events = append(page.Events, event)
	}
	if rows.Err() != nil {
		fail(w, 500, "history unavailable")
		return
	}
	jsonOut(w, 200, page)
}

func (s *Server) restoreItem(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	iid := r.PathValue("id")
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	var archived sql.NullString
	err = tx.QueryRowContext(r.Context(), `SELECT i.archived_at FROM items i JOIN collections c ON c.id=i.collection_id WHERE i.id=? AND c.owner_id=?`, iid, uid).Scan(&archived)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, 404, "item not found")
		return
	}
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	// Retrying a successful restore does not add another history event. Restoring
	// only removes the archive flag: stock, sale records, and listing state stay intact.
	if archived.Valid {
		var returned int
		if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM trade_incoming i JOIN trades t ON t.id=i.trade_id WHERE i.item_id=? AND t.reversed_at<>''`, iid).Scan(&returned); err != nil {
			fail(w, 500, "database error")
			return
		}
		if returned != 0 {
			fail(w, 409, "this item was returned when its trade was reversed")
			return
		}
		if _, err = tx.ExecContext(r.Context(), `UPDATE items SET archived_at=NULL WHERE id=?`, iid); err == nil {
			err = insertEvent(r.Context(), tx, iid, "restored", "")
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			fail(w, 500, "could not restore item")
			return
		}
	}
	jsonOut(w, 200, map[string]string{"id": iid})
}
