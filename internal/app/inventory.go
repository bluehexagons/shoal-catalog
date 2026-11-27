package app

import (
	"database/sql"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

type inventoryPage struct {
	Items  []Item `json:"items"`
	Total  int    `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}

func inventoryQuery(params url.Values, uid string) (string, []any, string, error) {
	query := strings.TrimSpace(params.Get("q"))
	status := params.Get("status")
	kind := params.Get("kind")
	collection := params.Get("collection")
	listing := params.Get("listing")
	location := params.Get("location")
	tag, search := strings.TrimSpace(params.Get("tag")), params.Get("search")
	if len(query) > 100 || len(kind) > 80 || len(collection) > 64 || len(listing) > 20 || len(location) > 64 || len(tag) > 80 || (search != "" && search != "fulltext") {
		return "", nil, "", fmt.Errorf("invalid inventory filter")
	}
	if status != "" && status != "owned" && status != "available" && status != "reserved" && status != "sold" && status != "traded" {
		return "", nil, "", fmt.Errorf("invalid status filter")
	}
	if listing != "" && listing != "none" && listing != "draft" && listing != "ready" && listing != "posted" && listing != "ended" {
		return "", nil, "", fmt.Errorf("invalid listing filter")
	}
	archiveClause := "archived_at IS NULL"
	if params.Has("archived") {
		switch params.Get("archived") {
		case "true":
			archiveClause = "archived_at IS NOT NULL"
		case "false":
		default:
			return "", nil, "", fmt.Errorf("archived must be true or false")
		}
	}
	where := ` WHERE ` + archiveClause + ` AND collection_id IN (SELECT id FROM collections WHERE owner_id=?)
 AND (?='' OR collection_id=?) AND (?='' OR status=?) AND (?='' OR kind=?)
 AND (?='' OR COALESCE((SELECT state FROM listings WHERE item_id=items.id),'none')=?)
 AND (?='' OR (?='none' AND location_id IS NULL) OR location_id IN (WITH RECURSIVE descendants(id) AS (SELECT ? UNION SELECT p.location_id FROM location_parents p JOIN descendants d ON p.parent_id=d.id) SELECT id FROM descendants))`
	args := []any{uid, collection, collection, status, status, kind, kind, listing, listing, location, location, location}
	// Each word may match a different field, so a collector can search for a
	// card's name, edition, or notes together without knowing their field order.
	if tag != "" {
		where += ` AND EXISTS(SELECT 1 FROM item_tags t WHERE t.item_id=items.id AND t.tag=? COLLATE NOCASE)`
		args = append(args, tag)
	}
	words := strings.Fields(query)
	if search == "fulltext" && len(words) > 0 {
		// Quote user text as FTS phrases; operators and punctuation remain data.
		phrases := make([]string, 0, len(words))
		for _, word := range words {
			phrases = append(phrases, `"`+strings.ReplaceAll(word, `"`, `""`)+`"*`)
		}
		where += ` AND rowid IN (SELECT rowid FROM item_search WHERE item_search MATCH ?)`
		args = append(args, strings.Join(phrases, " AND "))
	} else {
		for _, word := range words {
			pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(word) + "%"
			where += ` AND (title LIKE ? ESCAPE '\' OR sku LIKE ? ESCAPE '\' OR details_json LIKE ? ESCAPE '\' OR notes LIKE ? ESCAPE '\' OR kind LIKE ? ESCAPE '\' OR EXISTS(SELECT 1 FROM item_tags t WHERE t.item_id=items.id AND t.tag LIKE ? ESCAPE '\') OR EXISTS(SELECT 1 FROM item_field_values v WHERE v.item_id=items.id AND v.value_json LIKE ? ESCAPE '\'))`
			args = append(args, pattern, pattern, pattern, pattern, pattern, pattern, pattern)
		}
	}
	switch params.Get("missing") {
	case "":
	case "photos":
		where += ` AND NOT EXISTS(SELECT 1 FROM photos WHERE item_id=items.id)`
	case "price":
		where += ` AND asking_price_minor IS NULL`
	case "location":
		where += ` AND location_id IS NULL`
	default:
		return "", nil, "", fmt.Errorf("invalid work queue")
	}
	sorts := map[string]string{
		"": "created_at DESC,id DESC", "newest": "created_at DESC,id DESC", "oldest": "created_at,id",
		"title":      "title COLLATE NOCASE,id",
		"set":        "COALESCE(json_extract(details_json,'$.set'),'') COLLATE NOCASE,CAST(COALESCE(json_extract(details_json,'$.cardNumber'),'0') AS INTEGER),COALESCE(json_extract(details_json,'$.cardNumber'),'') COLLATE NOCASE,title COLLATE NOCASE,id",
		"price_asc":  "currency,asking_price_minor IS NULL,asking_price_minor,id",
		"price_desc": "currency,asking_price_minor IS NULL,asking_price_minor DESC,id",
		"location":   "COALESCE((SELECT name FROM locations WHERE id=items.location_id),'') COLLATE NOCASE,title COLLATE NOCASE,id",
	}
	order, ok := sorts[params.Get("sort")]
	if !ok {
		return "", nil, "", fmt.Errorf("invalid sort order")
	}
	return where, args, order, nil
}

func (s *Server) inventory(w http.ResponseWriter, r *http.Request) {
	limit, offset, err := pageParams(r.URL.Query())
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	where, args, order, err := inventoryQuery(r.URL.Query(), s.userID(r))
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	ctx := r.Context()
	// A concurrent write must not change the matching set between the count
	// and the page query.
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		fail(w, 500, "inventory unavailable")
		return
	}
	defer tx.Rollback()
	page := inventoryPage{Items: []Item{}, Limit: limit, Offset: offset}
	if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM items`+where, args...).Scan(&page.Total); err != nil {
		fail(w, 500, "inventory unavailable")
		return
	}
	rows, err := tx.QueryContext(ctx, itemSelect+where+` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, limit, offset)...)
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
	if rows.Err() != nil || tx.Commit() != nil {
		fail(w, 500, "inventory unavailable")
		return
	}
	jsonOut(w, 200, page)
}
