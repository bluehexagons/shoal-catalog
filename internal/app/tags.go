package app

import (
	"net/http"
	"strings"
	"unicode"
)

func normalizeTags(tags []string) string {
	if len(tags) > 30 {
		return "at most 30 tags per item"
	}
	for i, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || len(tag) > 80 || strings.ContainsFunc(tag, unicode.IsControl) {
			return "invalid tag"
		}
		for _, prior := range tags[:i] {
			if strings.EqualFold(prior, tag) {
				return "duplicate tag"
			}
		}
		tags[i] = tag
	}
	return ""
}

func (s *Server) itemTags(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedItemRecord(r)
	if !ok || (r.Method != "GET" && item.ArchivedAt != nil) {
		fail(w, 404, "item not found")
		return
	}
	if r.Method == "PUT" {
		var input struct {
			Tags []string `json:"tags"`
		}
		if !decode(w, r, &input) {
			return
		}
		if input.Tags == nil {
			input.Tags = []string{}
		}
		if message := normalizeTags(input.Tags); message != "" {
			fail(w, 400, message)
			return
		}
		tx, err := s.db.BeginTx(r.Context(), nil)
		if err != nil {
			fail(w, 500, "tags unavailable")
			return
		}
		defer tx.Rollback()
		var active int
		if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM items WHERE id=? AND archived_at IS NULL`, item.ID).Scan(&active); err != nil {
			fail(w, 500, "tags unavailable")
			return
		}
		if active != 1 {
			fail(w, 409, "item is no longer available")
			return
		}
		if _, err = tx.ExecContext(r.Context(), `DELETE FROM item_tags WHERE item_id=?`, item.ID); err == nil {
			for _, tag := range input.Tags {
				if _, err = tx.ExecContext(r.Context(), `INSERT INTO item_tags VALUES(?,?)`, item.ID, tag); err != nil {
					break
				}
			}
		}
		if err == nil {
			err = insertEvent(r.Context(), tx, item.ID, "tags updated", strings.Join(input.Tags, ", "))
		}
		if err == nil {
			err = tx.Commit()
		}
		if err != nil {
			fail(w, 500, "could not save tags")
			return
		}
		jsonOut(w, 200, input.Tags)
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `SELECT tag FROM item_tags WHERE item_id=? ORDER BY tag COLLATE NOCASE,tag`, item.ID)
	if err != nil {
		fail(w, 500, "tags unavailable")
		return
	}
	defer rows.Close()
	tags := []string{}
	for rows.Next() {
		var tag string
		if err = rows.Scan(&tag); err != nil {
			break
		}
		tags = append(tags, tag)
	}
	if err == nil {
		err = rows.Err()
	}
	if err != nil {
		fail(w, 500, "tags unavailable")
		return
	}
	jsonOut(w, 200, tags)
}
