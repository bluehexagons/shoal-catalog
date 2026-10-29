package app

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

// A sale is a private, immutable record. Its ID is supplied by the client so
// retrying a request after a lost response cannot consume stock twice.
type Sale struct {
	ItemTitle      string `json:"itemTitle"`
	SKU            string `json:"sku"`
	ID             string `json:"id"`
	ItemID         string `json:"itemId"`
	Quantity       int    `json:"quantity"`
	GrossMinor     int64  `json:"grossMinor"`
	FeesMinor      int64  `json:"feesMinor"`
	ShippingMinor  int64  `json:"shippingMinor"`
	CostBasis      *int64 `json:"costBasisMinor"`
	Currency       string `json:"currency"`
	Channel        string `json:"channel"`
	SoldAt         string `json:"soldAt"`
	Notes          string `json:"notes"`
	CreatedAt      string `json:"createdAt"`
	PriorStatus    string `json:"-"`
	ReversedAt     string `json:"reversedAt"`
	ReversalReason string `json:"reversalReason"`
	NetMinor       int64  `json:"netMinor"`
	ResultMinor    *int64 `json:"resultMinor"`
}

func scanSale(row interface{ Scan(...any) error }) (Sale, error) {
	var sale Sale
	var basis sql.NullInt64
	err := row.Scan(&sale.ID, &sale.ItemID, &sale.Quantity, &sale.GrossMinor, &sale.FeesMinor, &sale.ShippingMinor, &basis, &sale.Currency, &sale.Channel, &sale.SoldAt, &sale.Notes, &sale.CreatedAt, &sale.PriorStatus, &sale.ReversedAt, &sale.ReversalReason, &sale.ItemTitle, &sale.SKU)
	if err != nil {
		return sale, err
	}
	sale.NetMinor = sale.GrossMinor - sale.FeesMinor - sale.ShippingMinor
	if basis.Valid {
		sale.CostBasis = &basis.Int64
		result := sale.NetMinor - basis.Int64
		sale.ResultMinor = &result
	}
	return sale, nil
}

const saleSelect = `SELECT id,item_id,quantity,gross_minor,fees_minor,shipping_minor,cost_basis_minor,currency,channel,sold_at,notes,created_at,prior_status,COALESCE((SELECT created_at FROM sale_reversals WHERE sale_id=sales.id),''),COALESCE((SELECT reason FROM sale_reversals WHERE sale_id=sales.id),''),COALESCE((SELECT title FROM items WHERE items.id=sales.item_id),''),COALESCE((SELECT sku FROM items WHERE items.id=sales.item_id),'') FROM sales`

type salesPage struct {
	Sales  []Sale `json:"sales"`
	Total  int    `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

func (s *Server) sales(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedItemRecord(r)
	if !ok || (r.Method != "GET" && item.ArchivedAt != nil) {
		fail(w, 404, "item not found")
		return
	}
	if r.Method == "GET" {
		limit, offset, err := pageParams(r.URL.Query())
		if err != nil {
			fail(w, 400, err.Error())
			return
		}
		page := salesPage{Sales: []Sale{}, Limit: limit, Offset: offset}
		if err = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM sales WHERE item_id=?`, item.ID).Scan(&page.Total); err != nil {
			fail(w, 500, "sales unavailable")
			return
		}
		rows, err := s.db.QueryContext(r.Context(), saleSelect+` WHERE item_id=? ORDER BY sold_at DESC,id DESC LIMIT ? OFFSET ?`, item.ID, limit, offset)
		if err != nil {
			fail(w, 500, "sales unavailable")
			return
		}
		defer rows.Close()
		for rows.Next() {
			sale, scanErr := scanSale(rows)
			if scanErr != nil {
				fail(w, 500, "sales unavailable")
				return
			}
			page.Sales = append(page.Sales, sale)
		}
		if rows.Err() != nil {
			fail(w, 500, "sales unavailable")
			return
		}
		jsonOut(w, 200, page)
		return
	}
	var sale Sale
	if !decode(w, r, &sale) {
		return
	}
	sale.Channel = strings.TrimSpace(sale.Channel)
	sale.Notes = strings.TrimSpace(sale.Notes)
	if len(sale.ID) != 36 || sale.Quantity < 1 || sale.Quantity > 1000000 || sale.GrossMinor < 0 || sale.GrossMinor > 100000000000 || sale.FeesMinor < 0 || sale.FeesMinor > 100000000000 || sale.ShippingMinor < 0 || sale.ShippingMinor > 100000000000 || (sale.CostBasis != nil && (*sale.CostBasis < 0 || *sale.CostBasis > 100000000000)) || len(sale.Channel) > 100 || strings.ContainsAny(sale.Channel, "\r\n\t") || len(sale.Notes) > 10000 || !validCurrency(sale.Currency) {
		fail(w, 400, "invalid sale details")
		return
	}
	for _, char := range sale.ID {
		if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f') || char == '-') {
			fail(w, 400, "invalid sale ID")
			return
		}
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "sale unavailable")
		return
	}
	defer tx.Rollback()
	previous, err := scanSale(tx.QueryRowContext(r.Context(), saleSelect+` WHERE id=?`, sale.ID))
	if err == nil {
		if previous.ItemID == item.ID && previous.Quantity == sale.Quantity && previous.GrossMinor == sale.GrossMinor && previous.FeesMinor == sale.FeesMinor && previous.ShippingMinor == sale.ShippingMinor && equalMinor(previous.CostBasis, sale.CostBasis) && previous.Currency == sale.Currency && previous.Channel == sale.Channel && previous.Notes == sale.Notes {
			jsonOut(w, 200, previous)
		} else {
			fail(w, 409, "sale ID already used")
		}
		return
	}
	if !errors.Is(err, sql.ErrNoRows) {
		fail(w, 500, "sale unavailable")
		return
	}
	var remaining int
	var status, currency string
	if err = tx.QueryRowContext(r.Context(), `SELECT remaining_quantity,status,currency FROM items WHERE id=? AND archived_at IS NULL`, item.ID).Scan(&remaining, &status, &currency); err != nil {
		fail(w, 409, "item is no longer available")
		return
	}
	if sale.Currency != currency {
		fail(w, 400, "sale currency must match item currency")
		return
	}
	if status == "sold" || status == "traded" || sale.Quantity > remaining {
		fail(w, 409, "not enough available quantity")
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	sale.ItemID = item.ID
	sale.SoldAt = now
	sale.CreatedAt = now
	_, err = tx.ExecContext(r.Context(), `INSERT INTO sales(id,item_id,quantity,gross_minor,fees_minor,shipping_minor,cost_basis_minor,currency,channel,sold_at,notes,created_at,prior_status) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, sale.ID, sale.ItemID, sale.Quantity, sale.GrossMinor, sale.FeesMinor, sale.ShippingMinor, sale.CostBasis, sale.Currency, sale.Channel, sale.SoldAt, sale.Notes, sale.CreatedAt, status)
	if err == nil {
		var updated sql.Result
		updated, err = tx.ExecContext(r.Context(), `UPDATE items SET remaining_quantity=remaining_quantity-?,status=CASE WHEN remaining_quantity=? THEN 'sold' ELSE status END WHERE id=? AND archived_at IS NULL AND status NOT IN ('sold','traded') AND remaining_quantity>=?`, sale.Quantity, sale.Quantity, item.ID, sale.Quantity)
		if err == nil {
			var affected int64
			affected, err = updated.RowsAffected()
			if err == nil && affected != 1 {
				fail(w, 409, "not enough available quantity")
				return
			}
		}
	}
	if err == nil && sale.Quantity == remaining {
		_, err = tx.ExecContext(r.Context(), `UPDATE listings SET state='ended',updated_at=? WHERE item_id=? AND state IN ('ready','posted')`, now, item.ID)
	}
	if err == nil {
		err = insertEvent(r.Context(), tx, item.ID, "sold", sale.ID)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		log.Printf("record sale: %v", err)
		fail(w, 500, "could not record sale")
		return
	}
	sale.NetMinor = sale.GrossMinor - sale.FeesMinor - sale.ShippingMinor
	if sale.CostBasis != nil {
		result := sale.NetMinor - *sale.CostBasis
		sale.ResultMinor = &result
	}
	jsonOut(w, 201, sale)
}

func equalMinor(a, b *int64) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}
