package app

import (
	"net/http"
	"time"
)

func (s *Server) duplicates(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	limit, offset, err := pageParams(r.URL.Query())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	reviewed := r.URL.Query().Get("reviewed")
	if reviewed != "" && reviewed != "true" && reviewed != "false" {
		fail(w, 400, "invalid review filter")
		return
	}
	decision := `NOT EXISTS`
	if reviewed == "true" {
		decision = `EXISTS`
	}
	from := ` FROM items a JOIN items b ON a.id<b.id AND a.collection_id=b.collection_id AND a.kind=b.kind
 WHERE a.collection_id IN (SELECT id FROM collections WHERE owner_id=?) AND a.archived_at IS NULL AND b.archived_at IS NULL
 AND COALESCE(NULLIF(a.family_id,''),a.id)<>COALESCE(NULLIF(b.family_id,''),b.id)
 AND ((a.title=b.title COLLATE NOCASE) OR (a.sku<>'' AND a.sku=b.sku COLLATE NOCASE)
 OR (COALESCE(json_extract(a.details_json,'$.set'),'')<>'' AND COALESCE(json_extract(a.details_json,'$.cardNumber'),'')<>'' AND json_extract(a.details_json,'$.set')=json_extract(b.details_json,'$.set') COLLATE NOCASE AND json_extract(a.details_json,'$.cardNumber')=json_extract(b.details_json,'$.cardNumber') COLLATE NOCASE))
 AND ` + decision + `(SELECT 1 FROM duplicate_decisions d WHERE d.first_id=a.id AND d.second_id=b.id)`
	type pair struct {
		First  Item   `json:"first"`
		Second Item   `json:"second"`
		Reason string `json:"reason"`
	}
	page := struct {
		Pairs  []pair `json:"pairs"`
		Total  int    `json:"total"`
		Limit  int    `json:"limit"`
		Offset int    `json:"offset"`
	}{Pairs: []pair{}, Limit: limit, Offset: offset}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "duplicate review unavailable")
		return
	}
	defer tx.Rollback()
	if tx.QueryRowContext(r.Context(), `SELECT count(*)`+from, uid).Scan(&page.Total) != nil {
		fail(w, 500, "duplicate review unavailable")
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT a.id,b.id`+from+` ORDER BY a.title COLLATE NOCASE,a.id,b.id LIMIT ? OFFSET ?`, uid, limit, offset)
	if err != nil {
		fail(w, 500, "duplicate review unavailable")
		return
	}
	ids := [][2]string{}
	for rows.Next() {
		var v [2]string
		if err = rows.Scan(&v[0], &v[1]); err != nil {
			break
		}
		ids = append(ids, v)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "duplicate review unavailable")
		return
	}
	for _, v := range ids {
		a, e := scanItem(tx.QueryRowContext(r.Context(), itemSelect+` WHERE id=?`, v[0]))
		if e != nil {
			fail(w, 500, "duplicate review unavailable")
			return
		}
		b, e := scanItem(tx.QueryRowContext(r.Context(), itemSelect+` WHERE id=?`, v[1]))
		if e != nil {
			fail(w, 500, "duplicate review unavailable")
			return
		}
		reason := "Same title and type"
		if a.SKU != "" && a.SKU == b.SKU {
			reason = "Same SKU"
		} else if a.Details["set"] != "" && a.Details["set"] == b.Details["set"] && a.Details["cardNumber"] == b.Details["cardNumber"] {
			reason = "Same set and card number"
		}
		page.Pairs = append(page.Pairs, pair{a, b, reason})
	}
	jsonOut(w, 200, page)
}
func (s *Server) intentionalCopies(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	var input struct {
		First  string `json:"firstId"`
		Second string `json:"secondId"`
	}
	if !decode(w, r, &input) {
		return
	}
	if input.First == input.Second || input.First == "" || input.Second == "" {
		fail(w, 400, "choose two distinct items")
		return
	}
	if input.First > input.Second {
		input.First, input.Second = input.Second, input.First
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "review unavailable")
		return
	}
	defer tx.Rollback()
	var n int
	if tx.QueryRowContext(r.Context(), `SELECT count(*) FROM items WHERE id IN (?,?) AND collection_id IN (SELECT id FROM collections WHERE owner_id=?)`, input.First, input.Second, uid).Scan(&n) != nil || n != 2 {
		fail(w, 404, "items not found")
		return
	}
	if r.Method == "DELETE" {
		_, err = tx.ExecContext(r.Context(), `DELETE FROM duplicate_decisions WHERE first_id=? AND second_id=?`, input.First, input.Second)
	} else {
		_, err = tx.ExecContext(r.Context(), `INSERT OR IGNORE INTO duplicate_decisions VALUES(?,?,?)`, input.First, input.Second, time.Now().UTC().Format(time.RFC3339))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not save review")
		return
	}
	w.WriteHeader(204)
}
