package app

import "net/http"

func (s *Server) relatedItems(w http.ResponseWriter, r *http.Request) {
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
	where := ` WHERE collection_id=? AND archived_at IS NULL AND id<>? AND (family_id=? OR (family_id='' AND id=?))`
	args := []any{item.CollectionID, item.ID, item.FamilyID, item.FamilyID}
	page := inventoryPage{Items: []Item{}, Limit: limit, Offset: offset}
	if err = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM items`+where, args...).Scan(&page.Total); err != nil {
		fail(w, 500, "related items unavailable")
		return
	}
	rows, err := s.db.QueryContext(r.Context(), itemSelect+where+` ORDER BY created_at,id LIMIT ? OFFSET ?`, append(args, limit, offset)...)
	if err != nil {
		fail(w, 500, "related items unavailable")
		return
	}
	defer rows.Close()
	for rows.Next() {
		related, scanErr := scanItem(rows)
		if scanErr != nil {
			fail(w, 500, "related items unavailable")
			return
		}
		page.Items = append(page.Items, related)
	}
	if rows.Err() != nil {
		fail(w, 500, "related items unavailable")
		return
	}
	jsonOut(w, 200, page)
}
