package app

import (
	"net/http"
	"strconv"
	"strings"
)

type inventoryPage struct {
	Items  []Item `json:"items"`
	Total  int    `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

func (s *Server) inventory(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	query := strings.TrimSpace(params.Get("q"))
	status := params.Get("status")
	kind := params.Get("kind")
	collection := params.Get("collection")
	listingState := params.Get("listing")
	if len(query) > 100 || len(kind) > 80 || len(collection) > 64 || len(listingState) > 20 {
		fail(w, 400, "invalid inventory filter")
		return
	}
	if status != "" && status != "owned" && status != "available" && status != "reserved" && status != "sold" && status != "traded" {
		fail(w, 400, "invalid status filter")
		return
	}
	if listingState != "" && listingState != "none" && listingState != "draft" && listingState != "ready" && listingState != "posted" && listingState != "ended" {
		fail(w, 400, "invalid listing filter")
		return
	}
	limit := 50
	if params.Has("limit") {
		parsed, err := strconv.Atoi(params.Get("limit"))
		if err != nil || parsed < 1 || parsed > 100 {
			fail(w, 400, "limit must be 1–100")
			return
		}
		limit = parsed
	}
	offset := 0
	if params.Has("offset") {
		parsed, err := strconv.Atoi(params.Get("offset"))
		if err != nil || parsed < 0 || parsed > 1000000 {
			fail(w, 400, "invalid offset")
			return
		}
		offset = parsed
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(query) + "%"
	where := ` WHERE archived_at IS NULL AND collection_id IN (SELECT id FROM collections WHERE owner_id=?)
		AND (?='' OR collection_id=?) AND (?='' OR status=?) AND (?='' OR kind=?)
		AND (?='' OR title LIKE ? ESCAPE '\' OR sku LIKE ? ESCAPE '\' OR details_json LIKE ? ESCAPE '\' OR notes LIKE ? ESCAPE '\' OR kind LIKE ? ESCAPE '\')
		AND (?='' OR COALESCE((SELECT state FROM listings WHERE item_id=items.id),'none')=?)`
	args := []any{s.userID(r), collection, collection, status, status, kind, kind, query, pattern, pattern, pattern, pattern, pattern, listingState, listingState}
	page := inventoryPage{Items: []Item{}, Limit: limit, Offset: offset}
	if err := s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM items`+where, args...).Scan(&page.Total); err != nil {
		fail(w, 500, "inventory unavailable")
		return
	}
	rows, err := s.db.QueryContext(r.Context(), itemSelect+where+` ORDER BY created_at DESC,id DESC LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		fail(w, 500, "inventory unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		item, scanErr := scanItem(rows)
		if scanErr != nil {
			fail(w, 500, "inventory unavailable")
			return
		}
		page.Items = append(page.Items, item)
	}
	if err = rows.Err(); err != nil {
		fail(w, 500, "inventory unavailable")
		return
	}
	jsonOut(w, 200, page)
}
