package app

import (
	qrcode "github.com/skip2/go-qrcode"
	"net/http"
	"strings"
)

func (s *Server) printItems(w http.ResponseWriter, r *http.Request) {
	var input struct {
		IDs []string `json:"ids"`
	}
	if !decode(w, r, &input) {
		return
	}
	if len(input.IDs) < 1 || len(input.IDs) > 200 {
		fail(w, 400, "select between 1 and 200 items")
		return
	}
	args := []any{s.userID(r)}
	marks := []string{}
	seen := map[string]bool{}
	for _, iid := range input.IDs {
		if seen[iid] {
			fail(w, 400, "duplicate selection")
			return
		}
		seen[iid] = true
		marks = append(marks, "?")
		args = append(args, iid)
	}
	rows, err := s.db.QueryContext(r.Context(), itemSelect+` WHERE collection_id IN (SELECT id FROM collections WHERE owner_id=?) AND id IN (`+strings.Join(marks, ",")+`) ORDER BY COALESCE((SELECT name FROM locations WHERE id=items.location_id),''),title,id`, args...)
	if err != nil {
		fail(w, 500, "print selection unavailable")
		return
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		item, err := scanItem(rows)
		if err != nil {
			fail(w, 500, "print selection unavailable")
			return
		}
		out = append(out, item)
	}
	if rows.Err() != nil {
		fail(w, 500, "print selection unavailable")
		return
	}
	if len(out) != len(input.IDs) {
		fail(w, 404, "one or more selected items no longer exist")
		return
	}
	jsonOut(w, 200, out)
}
func (s *Server) qrCode(w http.ResponseWriter, r *http.Request) {
	target := "/?item=" + r.PathValue("id")
	if strings.Contains(r.URL.Path, "/locations/") {
		var cid string
		if s.db.QueryRowContext(r.Context(), `SELECT collection_id FROM locations WHERE id=?`, r.PathValue("id")).Scan(&cid) != nil || !s.owns(r, cid) {
			fail(w, 404, "location not found")
			return
		}
		target = "/?location=" + r.PathValue("id")
	} else if _, ok := s.ownedItemRecord(r); !ok {
		fail(w, 404, "item not found")
		return
	}
	origin := strings.TrimRight(s.publicURL, "/")
	if origin == "" {
		scheme := "http"
		if s.requestSecure(r) {
			scheme = "https"
		}
		origin = scheme + "://" + r.Host
	}
	png, err := qrcode.Encode(origin+target, qrcode.Medium, 256)
	if err != nil {
		fail(w, 500, "QR code unavailable")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Write(png)
}
