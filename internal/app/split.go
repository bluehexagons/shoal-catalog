package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

func (s *Server) splitLot(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedItemRecord(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
	var input struct {
		ID                string `json:"id"`
		Count             int    `json:"count"`
		ExpectedRemaining int    `json:"expectedRemaining"`
		ExpectedCost      *int64 `json:"expectedCostMinor"`
	}
	if !decode(w, r, &input) {
		return
	}
	if !validOperationID(input.ID) || input.Count < 1 || input.Count > 200 {
		fail(w, 400, "split between 1 and 200 copies with a unique request ID")
		return
	}
	payload, _ := json.Marshal(input)
	digest := hash(string(payload))
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "split unavailable")
		return
	}
	defer tx.Rollback()
	var oldSource, oldHash, result string
	err = tx.QueryRowContext(r.Context(), `SELECT source_id,payload_hash,result_json FROM split_requests WHERE id=?`, input.ID).Scan(&oldSource, &oldHash, &result)
	if err == nil {
		if oldSource != item.ID || oldHash != digest {
			fail(w, 409, "split ID already used")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(result))
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		fail(w, 500, "split unavailable")
		return
	}
	item, err = scanItem(tx.QueryRowContext(r.Context(), itemSelect+` WHERE id=?`, item.ID))
	if err != nil {
		fail(w, 500, "split unavailable")
		return
	}
	if item.ArchivedAt != nil || item.Status == "sold" || item.Status == "traded" || item.Remaining != input.ExpectedRemaining || !equalMinor(item.Cost, input.ExpectedCost) || input.Count > item.Remaining || input.Count > item.Quantity-item.Transferred || item.Quantity <= 1 {
		fail(w, 409, "lot changed or has too few units; reload before splitting")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	ids := []string{}
	var allocated *int64
	if item.Cost != nil {
		amount := *item.Cost * int64(input.Count) / int64(item.Quantity-item.Transferred)
		allocated = &amount
	}
	for n := 0; n < input.Count; n++ {
		child := id()
		ids = append(ids, child)
		var cost *int64
		if allocated != nil {
			amount := *allocated / int64(input.Count)
			if int64(n) < *allocated%int64(input.Count) {
				amount++
			}
			cost = &amount
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO items(id,collection_id,family_id,title,kind,condition,status,location_id,notes,quantity,remaining_quantity,created_at,details_json,cost_minor,currency) SELECT ?,collection_id,COALESCE(NULLIF(family_id,''),id),title,kind,condition,status,location_id,notes,1,1,?,details_json,?,currency FROM items WHERE id=?`, child, now, cost, item.ID)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO item_tags(item_id,tag) SELECT ?,tag FROM item_tags WHERE item_id=?`, child, item.ID)
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO item_field_values(item_id,field_id,value_json) SELECT ?,field_id,value_json FROM item_field_values WHERE item_id=?`, child, item.ID)
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO item_splits VALUES(?,?,?,?)`, child, item.ID, cost, now)
		}
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO acquisition_items(item_id,acquisition_id) SELECT ?,acquisition_id FROM acquisition_items WHERE item_id=?`, child, item.ID)
		}
		if err == nil {
			err = insertEvent(r.Context(), tx, child, "split from lot", item.ID)
		}
		if err != nil {
			fail(w, 500, "could not split lot")
			return
		}
	}
	var retained *int64
	if item.Cost != nil {
		amount := *item.Cost - *allocated
		retained = &amount
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE items SET remaining_quantity=remaining_quantity-?,cost_minor=?,archived_at=CASE WHEN remaining_quantity=? THEN ? ELSE archived_at END WHERE id=?`, input.Count, retained, input.Count, now, item.ID)
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE listings SET state='ended',updated_at=? WHERE item_id=? AND state IN ('ready','posted')`, now, item.ID)
	}
	if err == nil {
		costText := "unknown"
		if allocated != nil {
			costText = fmt.Sprintf("%s %d.%02d", item.Currency, *allocated/100, *allocated%100)
		}
		err = insertEvent(r.Context(), tx, item.ID, "lot split", fmt.Sprintf("%d units split into individual copies; allocated cost %s", input.Count, costText))
	}
	body, _ := json.Marshal(map[string]any{"itemIds": ids, "sourceItemId": item.ID})
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO split_requests VALUES(?,?,?,?)`, input.ID, item.ID, digest, string(body))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not split lot")
		return
	}
	jsonOut(w, 201, json.RawMessage(body))
}
