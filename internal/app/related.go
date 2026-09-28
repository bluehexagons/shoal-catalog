package app

import "net/http"

func (s *Server) relatedItems(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedListingItem(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
	rows, err := s.db.QueryContext(r.Context(), itemSelect+` WHERE collection_id=? AND archived_at IS NULL AND (family_id=? OR (family_id='' AND id=?)) ORDER BY created_at,id LIMIT 200`, item.CollectionID, item.FamilyID, item.FamilyID)
	if err != nil {
		fail(w, 500, "related items unavailable")
		return
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		related, scanErr := scanItem(rows)
		if scanErr != nil {
			fail(w, 500, "related items unavailable")
			return
		}
		out = append(out, related)
	}
	if rows.Err() != nil {
		fail(w, 500, "related items unavailable")
		return
	}
	jsonOut(w, 200, out)
}
