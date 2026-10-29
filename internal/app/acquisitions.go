package app

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

type Acquisition struct {
	ID          string `json:"id"`
	PurchasedOn string `json:"purchasedOn"`
	Source      string `json:"source"`
	Notes       string `json:"notes"`
	Currency    string `json:"currency"`
	Total       *int64 `json:"totalMinor"`
	CreatedAt   string `json:"createdAt"`
	ItemCount   int    `json:"itemCount"`
}

const acquisitionSelect = `SELECT id,purchased_on,source,notes,currency,total_minor,created_at,(SELECT count(*) FROM acquisition_items WHERE acquisition_id=acquisitions.id) FROM acquisitions`

func scanAcquisition(row interface{ Scan(...any) error }) (Acquisition, error) {
	var a Acquisition
	err := row.Scan(&a.ID, &a.PurchasedOn, &a.Source, &a.Notes, &a.Currency, &a.Total, &a.CreatedAt, &a.ItemCount)
	return a, err
}
func (s *Server) acquisitions(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	if r.Method == "POST" {
		var input struct {
			Acquisition
			ItemIDs  []string `json:"itemIds"`
			Allocate bool     `json:"allocate"`
		}
		if !decode(w, r, &input) {
			return
		}
		input.Source = strings.TrimSpace(input.Source)
		input.Notes = strings.TrimSpace(input.Notes)
		_, dateErr := time.Parse("2006-01-02", input.PurchasedOn)
		if !validOperationID(input.ID) || dateErr != nil || input.Source == "" || len(input.Source) > 200 || len(input.Notes) > 10000 || !validCurrency(input.Currency) || (input.Total != nil && (*input.Total < 0 || *input.Total > 100000000000)) || len(input.ItemIDs) > 200 || input.Allocate && (input.Total == nil || len(input.ItemIDs) == 0) {
			fail(w, 400, "invalid purchase details")
			return
		}
		// Server-generated response fields must not change retry identity.
		input.CreatedAt = ""
		input.ItemCount = 0
		payload, _ := json.Marshal(input)
		digest := hash(string(payload))
		tx, err := s.db.BeginTx(r.Context(), nil)
		if err != nil {
			fail(w, 500, "purchase unavailable")
			return
		}
		defer tx.Rollback()
		var owner, oldHash string
		err = tx.QueryRowContext(r.Context(), `SELECT owner_id,payload_hash FROM acquisitions WHERE id=?`, input.ID).Scan(&owner, &oldHash)
		if err == nil {
			if owner != uid || oldHash != digest {
				fail(w, 409, "purchase ID already used")
				return
			}
			stored, readErr := scanAcquisition(tx.QueryRowContext(r.Context(), acquisitionSelect+` WHERE id=?`, input.ID))
			if readErr != nil {
				fail(w, 500, "purchase unavailable")
				return
			}
			jsonOut(w, 200, stored)
			return
		}
		if !errors.Is(err, sql.ErrNoRows) {
			fail(w, 500, "purchase unavailable")
			return
		}
		now := time.Now().UTC().Format(time.RFC3339)
		_, err = tx.ExecContext(r.Context(), `INSERT INTO acquisitions VALUES(?,?,?,?,?,?,?,?,?)`, input.ID, uid, input.PurchasedOn, input.Source, input.Notes, input.Currency, input.Total, now, digest)
		if err == nil {
			err = attachPurchaseItems(r, tx, uid, input.ID, input.Currency, input.ItemIDs, input.Allocate, input.Total)
		}
		var stored Acquisition
		if err == nil {
			stored, err = scanAcquisition(tx.QueryRowContext(r.Context(), acquisitionSelect+` WHERE id=?`, input.ID))
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			purchaseFailure(w, err)
			return
		}
		jsonOut(w, 201, stored)
		return
	}
	limit, offset, err := pageParams(r.URL.Query())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	where := ` WHERE owner_id=?`
	args := []any{uid}
	if item := r.URL.Query().Get("item"); item != "" {
		where += ` AND id IN (SELECT acquisition_id FROM acquisition_items WHERE item_id=?)`
		args = append(args, item)
	}
	page := struct {
		Acquisitions []Acquisition `json:"acquisitions"`
		Total        int           `json:"total"`
		Limit        int           `json:"limit"`
		Offset       int           `json:"offset"`
	}{Acquisitions: []Acquisition{}, Limit: limit, Offset: offset}
	if s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM acquisitions`+where, args...).Scan(&page.Total) != nil {
		fail(w, 500, "purchases unavailable")
		return
	}
	rows, err := s.db.QueryContext(r.Context(), acquisitionSelect+where+` ORDER BY purchased_on DESC,id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		fail(w, 500, "purchases unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		a, err := scanAcquisition(rows)
		if err != nil {
			fail(w, 500, "purchases unavailable")
			return
		}
		page.Acquisitions = append(page.Acquisitions, a)
	}
	if rows.Err() != nil {
		fail(w, 500, "purchases unavailable")
		return
	}
	jsonOut(w, 200, page)
}
func attachPurchaseItems(r *http.Request, tx *sql.Tx, uid, aid, currency string, ids []string, allocate bool, total *int64) error {
	seen := map[string]bool{}
	items := []Item{}
	units := int64(0)
	for _, iid := range ids {
		if seen[iid] {
			return errPurchase("duplicate item selection")
		}
		seen[iid] = true
		item, err := scanItem(tx.QueryRowContext(r.Context(), itemSelect+` WHERE id=? AND collection_id IN (SELECT id FROM collections WHERE owner_id=?) AND archived_at IS NULL`, iid, uid))
		if errors.Is(err, sql.ErrNoRows) {
			return errPurchase("selected item is unavailable")
		}
		if err != nil {
			return err
		}
		if item.Currency != currency {
			return errPurchase("item currency must match purchase currency")
		}
		var old string
		err = tx.QueryRowContext(r.Context(), `SELECT acquisition_id FROM acquisition_items WHERE item_id=?`, iid).Scan(&old)
		if err == nil {
			if old == aid && !allocate {
				continue
			}
			return errPurchase("an item already belongs to a purchase")
		}
		if err != sql.ErrNoRows {
			return err
		}
		if allocate && (item.Cost != nil || item.Transferred > 0) {
			return errPurchase("allocate only to items with unknown cost that have not been split")
		}
		items = append(items, item)
		units += int64(item.Quantity)
	}
	cumulative := int64(0)
	for _, item := range items {
		if _, err := tx.ExecContext(r.Context(), `INSERT INTO acquisition_items VALUES(?,?)`, item.ID, aid); err != nil {
			return err
		}
		if allocate {
			q := int64(item.Quantity)
			cost := *total/units*q + (*total%units*(cumulative+q)/units - *total%units*cumulative/units)
			cumulative += q
			if _, err := tx.ExecContext(r.Context(), `UPDATE items SET cost_minor=? WHERE id=?`, cost, item.ID); err != nil {
				return err
			}
		}
		if err := insertEvent(r.Context(), tx, item.ID, "purchase linked", aid); err != nil {
			return err
		}
	}
	return nil
}

type errPurchase string

func (e errPurchase) Error() string { return string(e) }
func (s *Server) acquisition(w http.ResponseWriter, r *http.Request) {
	a, err := scanAcquisition(s.db.QueryRowContext(r.Context(), acquisitionSelect+` WHERE id=? AND owner_id=?`, r.PathValue("id"), s.userID(r)))
	if err != nil {
		fail(w, 404, "purchase not found")
		return
	}
	limit, offset, err := pageParams(r.URL.Query())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	rows, err := s.db.QueryContext(r.Context(), itemSelect+` WHERE id IN (SELECT item_id FROM acquisition_items WHERE acquisition_id=?) ORDER BY created_at,id LIMIT ? OFFSET ?`, a.ID, limit, offset)
	if err != nil {
		fail(w, 500, "purchase items unavailable")
		return
	}
	items := []Item{}
	for rows.Next() {
		item, e := scanItem(rows)
		if e != nil {
			err = e
			break
		}
		items = append(items, item)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "purchase items unavailable")
		return
	}
	receipts := []Receipt{}
	rows, err = s.db.QueryContext(r.Context(), `SELECT id,name,mime FROM receipts WHERE acquisition_id=? ORDER BY created_at,id`, a.ID)
	if err != nil {
		fail(w, 500, "receipts unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		var receipt Receipt
		if rows.Scan(&receipt.ID, &receipt.Name, &receipt.MIME) != nil {
			fail(w, 500, "receipts unavailable")
			return
		}
		receipts = append(receipts, receipt)
	}
	if rows.Err() != nil {
		fail(w, 500, "receipts unavailable")
		return
	}
	jsonOut(w, 200, map[string]any{"acquisition": a, "items": items, "receipts": receipts, "total": a.ItemCount, "limit": limit, "offset": offset})
}
func (s *Server) linkAcquisitionItems(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	a, err := scanAcquisition(s.db.QueryRowContext(r.Context(), acquisitionSelect+` WHERE id=? AND owner_id=?`, r.PathValue("id"), uid))
	if err != nil {
		fail(w, 404, "purchase not found")
		return
	}
	var input struct {
		ItemIDs []string `json:"itemIds"`
	}
	if !decode(w, r, &input) {
		return
	}
	if len(input.ItemIDs) < 1 || len(input.ItemIDs) > 200 {
		fail(w, 400, "select 1–200 items")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "purchase unavailable")
		return
	}
	defer tx.Rollback()
	if err = attachPurchaseItems(r, tx, uid, a.ID, a.Currency, input.ItemIDs, false, nil); err != nil {
		purchaseFailure(w, err)
		return
	}
	if tx.Commit() != nil {
		fail(w, 500, "could not link items")
		return
	}
	w.WriteHeader(204)
}

func validOperationID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i, c := range value {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func purchaseFailure(w http.ResponseWriter, err error) {
	var invalid errPurchase
	if errors.As(err, &invalid) {
		fail(w, 409, invalid.Error())
	} else {
		fail(w, 500, "purchase unavailable")
	}
}
