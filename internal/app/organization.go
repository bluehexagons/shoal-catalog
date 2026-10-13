package app

import (
	"database/sql"
	"net/http"
	"strings"
)

func (s *Server) editCollection(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	if !s.owns(r, cid) {
		fail(w, 404, "collection not found")
		return
	}
	var input struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || len(input.Name) > 100 || len(input.Description) > 1000 {
		fail(w, 400, "invalid collection")
		return
	}
	if _, err := s.db.ExecContext(r.Context(), `UPDATE collections SET name=?,description=? WHERE id=?`, input.Name, input.Description, cid); err != nil {
		fail(w, 500, "could not update collection")
		return
	}
	jsonOut(w, 200, map[string]string{"id": cid})
}

func (s *Server) allLocations(w http.ResponseWriter, r *http.Request) {
	rows, err := s.db.QueryContext(r.Context(), `SELECT l.id,l.name,l.collection_id FROM locations l JOIN collections c ON c.id=l.collection_id WHERE c.owner_id=? ORDER BY l.name,l.id`, s.userID(r))
	if err != nil {
		fail(w, 500, "locations unavailable")
		return
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		var location Location
		if err = rows.Scan(&location.ID, &location.Name, &location.CollectionID); err != nil {
			fail(w, 500, "locations unavailable")
			return
		}
		out = append(out, location)
	}
	if rows.Err() != nil {
		fail(w, 500, "locations unavailable")
		return
	}
	jsonOut(w, 200, out)
}

func (s *Server) editLocation(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	lid := r.PathValue("id")
	var name string
	if r.Method == "PATCH" {
		var input struct {
			Name string `json:"name"`
		}
		if !decode(w, r, &input) {
			return
		}
		name = strings.TrimSpace(input.Name)
		if name == "" || len(name) > 100 {
			fail(w, 400, "invalid location name")
			return
		}
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	var old string
	if err = tx.QueryRowContext(r.Context(), `SELECT l.name FROM locations l JOIN collections c ON c.id=l.collection_id WHERE l.id=? AND c.owner_id=?`, lid, uid).Scan(&old); err != nil {
		if err == sql.ErrNoRows {
			fail(w, 404, "location not found")
		} else {
			fail(w, 500, "database error")
		}
		return
	}
	if r.Method == "DELETE" {
		var n int
		if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM items WHERE location_id=?`, lid).Scan(&n); err != nil {
			fail(w, 500, "database error")
			return
		}
		if n > 0 {
			fail(w, 409, "move current and archived items before removing this location")
			return
		}
		_, err = tx.ExecContext(r.Context(), `UPDATE templates SET draft_json=json_set(draft_json,'$.locationId','') WHERE owner_id=? AND json_extract(draft_json,'$.locationId')=?`, uid, lid)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `DELETE FROM locations WHERE id=?`, lid)
		}
	} else {
		_, err = tx.ExecContext(r.Context(), `UPDATE locations SET name=? WHERE id=?`, name, lid)
		if err == nil && old != name {
			_, err = tx.ExecContext(r.Context(), `INSERT INTO events(id,item_id,type,detail,created_at) SELECT lower(hex(randomblob(16))),id,'location renamed',?,strftime('%Y-%m-%dT%H:%M:%SZ','now') FROM items WHERE location_id=?`, old+" → "+name, lid)
		}
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not change location")
		return
	}
	w.WriteHeader(204)
}
