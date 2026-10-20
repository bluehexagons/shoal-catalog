package app

import (
	"context"
	"database/sql"
	"encoding/json"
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
		// Freeze readable movement history before deleting the name it resolves to.
		err = preserveLocationHistory(r.Context(), tx, lid)
		if err == nil {
			_, err = tx.ExecContext(r.Context(), `UPDATE templates SET draft_json=json_set(draft_json,'$.locationId','') WHERE owner_id=? AND json_extract(draft_json,'$.locationId')=?`, uid, lid)
		}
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

// Legacy movement events store location IDs. Preserve their labels as a snapshot
// when a referenced location is removed; snapshots survive archive imports unchanged.
func preserveLocationHistory(ctx context.Context, tx *sql.Tx, lid string) error {
	rows, err := tx.QueryContext(ctx, `SELECT e.id,e.detail FROM events e JOIN items i ON i.id=e.item_id WHERE e.type='moved' AND i.collection_id=(SELECT collection_id FROM locations WHERE id=?)`, lid)
	if err != nil {
		return err
	}
	type movement struct{ id, from, to string }
	movements := []movement{}
	for rows.Next() {
		var eid, detail string
		if err = rows.Scan(&eid, &detail); err != nil {
			break
		}
		from, to, ok := strings.Cut(detail, " -> ")
		if ok && (from == lid || to == lid) {
			movements = append(movements, movement{eid, from, to})
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	name := func(id string) (string, error) {
		if id == "" {
			return "No location", nil
		}
		var value string
		err := tx.QueryRowContext(ctx, `SELECT name FROM locations WHERE id=?`, id).Scan(&value)
		if err == sql.ErrNoRows {
			return "Unknown location", nil
		}
		return value, err
	}
	for _, move := range movements {
		from, err := name(move.from)
		if err != nil {
			return err
		}
		to, err := name(move.to)
		if err != nil {
			return err
		}
		// A distinct type keeps literal names unambiguous, even when names contain arrows.
		detail, _ := json.Marshal(map[string]string{"from": from, "to": to})
		if _, err = tx.ExecContext(ctx, `UPDATE events SET type='location changed',detail=? WHERE id=?`, string(detail), move.id); err != nil {
			return err
		}
	}
	return nil
}
