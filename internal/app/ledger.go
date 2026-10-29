package app

import (
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

type ledgerTotal struct {
	Currency     string `json:"currency"`
	Sales        int    `json:"sales"`
	Reversed     int    `json:"reversed"`
	UnknownCosts int    `json:"unknownCosts"`
	Gross        int64  `json:"grossMinor"`
	Fees         int64  `json:"feesMinor"`
	Shipping     int64  `json:"shippingMinor"`
	Net          int64  `json:"netMinor"`
	KnownCost    int64  `json:"knownCostMinor"`
	KnownResult  int64  `json:"knownResultMinor"`
}

func ledgerQuery(p url.Values, uid string) (string, []any, error) {
	from, to, channel, state := p.Get("from"), p.Get("to"), strings.TrimSpace(p.Get("channel")), p.Get("state")
	for _, date := range []string{from, to} {
		if date != "" {
			if _, err := time.Parse("2006-01-02", date); err != nil {
				return "", nil, fmt.Errorf("invalid date")
			}
		}
	}
	if (from != "" && to != "" && from > to) || len(channel) > 100 {
		return "", nil, fmt.Errorf("invalid ledger filters")
	}
	where := ` WHERE item_id IN (SELECT i.id FROM items i JOIN collections c ON c.id=i.collection_id WHERE c.owner_id=?)`
	args := []any{uid}
	if from != "" {
		where += ` AND sold_at>=?`
		args = append(args, from)
	}
	if to != "" {
		where += ` AND substr(sold_at,1,10)<=?`
		args = append(args, to)
	}
	if channel != "" {
		where += ` AND channel=? COLLATE NOCASE`
		args = append(args, channel)
	}
	switch state {
	case "", "all":
	case "active":
		where += ` AND NOT EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`
	case "reversed":
		where += ` AND EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`
	default:
		return "", nil, fmt.Errorf("invalid sale state")
	}
	return where, args, nil
}
func (s *Server) ledger(w http.ResponseWriter, r *http.Request) {
	where, args, err := ledgerQuery(r.URL.Query(), s.userID(r))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	limit, offset, err := pageParams(r.URL.Query())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "ledger unavailable")
		return
	}
	defer tx.Rollback()
	if r.URL.Query().Get("format") == "csv" {
		rows, err := tx.QueryContext(r.Context(), saleSelect+where+` ORDER BY sold_at DESC,id DESC`, args...)
		if err != nil {
			fail(w, 500, "ledger unavailable")
			return
		}
		defer rows.Close()
		file, err := os.CreateTemp(s.dataDir, ".sales-export-*.csv")
		if err != nil {
			fail(w, 500, "ledger export unavailable")
			return
		}
		defer os.Remove(file.Name())
		defer file.Close()
		if err = writeLedgerCSV(rows, file); err != nil {
			fail(w, 500, "ledger export unavailable")
			return
		}
		if err = file.Close(); err != nil {
			fail(w, 500, "ledger export unavailable")
			return
		}
		rows.Close()
		tx.Rollback()
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="shoal-sales.csv"`)
		http.ServeFile(w, r, file.Name())
		return
	}
	page := struct {
		salesPage
		Totals []ledgerTotal `json:"totals"`
	}{salesPage: salesPage{Sales: []Sale{}, Limit: limit, Offset: offset}, Totals: []ledgerTotal{}}
	if tx.QueryRowContext(r.Context(), `SELECT count(*) FROM sales`+where, args...).Scan(&page.Total) != nil {
		fail(w, 500, "ledger unavailable")
		return
	}
	// Every amount remains in its original currency. Reversed rows are counted only.
	active := `NOT EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`
	sums := []string{`SUM(CASE WHEN ` + active + ` THEN 1 ELSE 0 END)`, `SUM(CASE WHEN NOT (` + active + `) THEN 1 ELSE 0 END)`, `SUM(CASE WHEN ` + active + ` AND cost_basis_minor IS NULL THEN 1 ELSE 0 END)`}
	for _, expr := range []string{"gross_minor", "fees_minor", "shipping_minor", "gross_minor-fees_minor-shipping_minor", "COALESCE(cost_basis_minor,0)", "CASE WHEN cost_basis_minor IS NOT NULL THEN gross_minor-fees_minor-shipping_minor-cost_basis_minor ELSE 0 END"} {
		sums = append(sums, `SUM(CASE WHEN `+active+` THEN `+expr+` ELSE 0 END)`)
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT currency,`+strings.Join(sums, ",")+` FROM sales`+where+` GROUP BY currency ORDER BY currency`, args...)
	if err != nil {
		fail(w, 500, "ledger unavailable")
		return
	}
	for rows.Next() {
		var total ledgerTotal
		if err = rows.Scan(&total.Currency, &total.Sales, &total.Reversed, &total.UnknownCosts, &total.Gross, &total.Fees, &total.Shipping, &total.Net, &total.KnownCost, &total.KnownResult); err != nil {
			break
		}
		page.Totals = append(page.Totals, total)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "ledger unavailable")
		return
	}
	rows, err = tx.QueryContext(r.Context(), saleSelect+where+` ORDER BY sold_at DESC,id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		fail(w, 500, "ledger unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		sale, e := scanSale(rows)
		if e != nil {
			fail(w, 500, "ledger unavailable")
			return
		}
		page.Sales = append(page.Sales, sale)
	}
	if rows.Err() != nil {
		fail(w, 500, "ledger unavailable")
		return
	}
	jsonOut(w, 200, page)
}
func minorCSV(v *int64) string {
	if v == nil {
		return ""
	}
	return strconv.FormatInt(*v, 10)
}
func spreadsheetSafe(v string) string {
	if strings.HasPrefix(strings.TrimLeft(v, " \t\r\n"), "=") || strings.ContainsAny(firstChar(strings.TrimLeft(v, " \t\r\n")), "+-@") || strings.HasPrefix(v, "\t") || strings.HasPrefix(v, "\r") {
		return "'" + v
	}
	return v
}
func firstChar(v string) string {
	if v == "" {
		return ""
	}
	return v[:1]
}

func writeLedgerCSV(rows *sql.Rows, output io.Writer) error {
	out := csv.NewWriter(output)
	if err := out.Write([]string{"sale_id", "item_id", "title", "sku", "sold_at", "channel", "currency", "quantity", "gross_minor", "fees_minor", "shipping_minor", "net_minor", "cost_basis_minor", "result_minor", "state", "reversed_at", "reversal_reason", "notes"}); err != nil {
		return err
	}

	for rows.Next() {
		sale, err := scanSale(rows)
		if err != nil {
			return err
		}
		state := "active"
		if sale.ReversedAt != "" {
			state = "reversed"
		}
		values := []string{sale.ID, sale.ItemID, sale.ItemTitle, sale.SKU, sale.SoldAt, sale.Channel, sale.Currency, strconv.Itoa(sale.Quantity), strconv.FormatInt(sale.GrossMinor, 10), strconv.FormatInt(sale.FeesMinor, 10), strconv.FormatInt(sale.ShippingMinor, 10), strconv.FormatInt(sale.NetMinor, 10), minorCSV(sale.CostBasis), minorCSV(sale.ResultMinor), state, sale.ReversedAt, sale.ReversalReason, sale.Notes}
		for _, i := range []int{2, 3, 5, 16, 17} {
			values[i] = spreadsheetSafe(values[i])
		}
		if err := out.Write(values); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}
