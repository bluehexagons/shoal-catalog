package app

import (
	"net/http"
	"strings"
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
	// Match indexed identity keys, rather than comparing every inventory pair.
	prefix := `WITH eligible AS MATERIALIZED (
 SELECT id,collection_id,kind,title,sku,details_json,COALESCE(NULLIF(family_id,''),id) AS family
 FROM items WHERE archived_at IS NULL AND collection_id IN (SELECT id FROM collections WHERE owner_id=?)
 ), identities AS MATERIALIZED (
 SELECT id,collection_id,kind,family,'title:'||lower(title) AS identity FROM eligible
 UNION ALL SELECT id,collection_id,'',family,'sku:'||lower(sku) FROM eligible WHERE sku<>''
 UNION ALL SELECT id,collection_id,kind,family,'card:'||json_array(lower(json_extract(details_json,'$.set')),lower(json_extract(details_json,'$.cardNumber')))
 FROM eligible WHERE COALESCE(json_extract(details_json,'$.set'),'')<>'' AND COALESCE(json_extract(details_json,'$.cardNumber'),'')<>''
 ), families AS MATERIALIZED (
 SELECT DISTINCT collection_id,kind,identity,family FROM identities
 ), matching_families AS MATERIALIZED (
 SELECT x.collection_id,x.kind,x.identity,x.family AS first_family,y.family AS second_family
 FROM families x JOIN families y ON x.collection_id=y.collection_id AND x.kind=y.kind
 AND x.identity=y.identity AND x.family<y.family
 ), matches AS (
 SELECT DISTINCT min(x.id,y.id) AS first_id,max(x.id,y.id) AS second_id
 FROM matching_families f JOIN identities x ON x.collection_id=f.collection_id AND x.kind=f.kind
 AND x.identity=f.identity AND x.family=f.first_family
 JOIN identities y ON y.collection_id=f.collection_id AND y.kind=f.kind
 AND y.identity=f.identity AND y.family=f.second_family
 ) `
	from := ` FROM matches JOIN eligible a ON a.id=matches.first_id JOIN eligible b ON b.id=matches.second_id
 WHERE ` + decision + `(SELECT 1 FROM duplicate_decisions d WHERE d.first_id=a.id AND d.second_id=b.id)`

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
	if tx.QueryRowContext(r.Context(), prefix+`SELECT count(*)`+from, uid).Scan(&page.Total) != nil {
		fail(w, 500, "duplicate review unavailable")
		return
	}
	rows, err := tx.QueryContext(r.Context(), prefix+`SELECT a.id,b.id`+from+` ORDER BY a.title COLLATE NOCASE,a.id,b.id LIMIT ? OFFSET ?`, uid, limit, offset)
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
		if a.SKU != "" && strings.EqualFold(a.SKU, b.SKU) {
			reason = "Same SKU"
		} else if a.Details["set"] != "" && a.Details["cardNumber"] != "" && strings.EqualFold(a.Details["set"], b.Details["set"]) && strings.EqualFold(a.Details["cardNumber"], b.Details["cardNumber"]) {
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
