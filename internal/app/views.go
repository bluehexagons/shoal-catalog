package app

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
)

type savedView struct {
	ID      string            `json:"id"`
	Name    string            `json:"name"`
	Filters map[string]string `json:"filters"`
}

func validView(v *savedView, uid string) bool {
	v.Name = strings.TrimSpace(v.Name)
	if v.Name == "" || len(v.Name) > 100 || len(v.Filters) > 11 {
		return false
	}
	p := url.Values{}
	for k, value := range v.Filters {
		switch k {
		case "q", "status", "kind", "collection", "listing", "archived", "location", "sort", "missing", "tag", "search":
		default:
			return false
		}
		p.Set(k, value)
	}
	_, _, _, err := inventoryQuery(p, uid)
	return err == nil
}
func (s *Server) savedViews(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	if r.Method == "POST" {
		var v savedView
		if !decode(w, r, &v) {
			return
		}
		if !validView(&v, uid) {
			fail(w, 400, "invalid view")
			return
		}
		v.ID = id()
		body, _ := json.Marshal(v.Filters)
		if _, err := s.db.ExecContext(r.Context(), `INSERT INTO saved_views VALUES(?,?,?,?)`, v.ID, uid, v.Name, string(body)); err != nil {
			fail(w, 409, "a view with that name already exists")
			return
		}
		jsonOut(w, 201, v)
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `SELECT id,name,filters FROM saved_views WHERE owner_id=? ORDER BY name,id`, uid)
	if err != nil {
		fail(w, 500, "views unavailable")
		return
	}
	defer rows.Close()
	out := []savedView{}
	for rows.Next() {
		var v savedView
		var body string
		if rows.Scan(&v.ID, &v.Name, &body) != nil || json.Unmarshal([]byte(body), &v.Filters) != nil {
			fail(w, 500, "views unavailable")
			return
		}
		out = append(out, v)
	}
	if rows.Err() != nil {
		fail(w, 500, "views unavailable")
		return
	}
	jsonOut(w, 200, out)
}
func (s *Server) deleteView(w http.ResponseWriter, r *http.Request) {
	if _, err := s.db.ExecContext(r.Context(), `DELETE FROM saved_views WHERE id=? AND owner_id=?`, r.PathValue("id"), s.userID(r)); err != nil {
		fail(w, 500, "could not remove view")
		return
	}
	w.WriteHeader(204)
}
