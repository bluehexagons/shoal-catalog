package app

import (
	"encoding/json"
	"net/http"
	"strings"
)

type Template struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CollectionID string `json:"collectionId"`
	Draft        Item   `json:"draft"`
}

func (s *Server) templates(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	if r.Method == "POST" {
		var input Template
		if !decode(w, r, &input) {
			return
		}
		input.Name = strings.TrimSpace(input.Name)
		if input.Name == "" || len(input.Name) > 100 || !s.owns(r, input.CollectionID) {
			fail(w, 400, "invalid template name or collection")
			return
		}
		title := input.Draft.Title
		if strings.TrimSpace(title) == "" {
			input.Draft.Title = "Template"
		}
		if message := s.validateItem(r, input.CollectionID, &input.Draft); message != "" {
			fail(w, 400, message)
			return
		}
		input.Draft.Title = title
		input.Draft.ID = ""
		input.Draft.FamilyID = ""
		input.Draft.CollectionID = ""
		input.Draft.SKU = ""
		input.Draft.Photos = []Photo{}
		input.Draft.ArchivedAt = nil
		body, _ := json.Marshal(input.Draft)
		input.ID = id()
		_, err := s.db.ExecContext(r.Context(), `INSERT INTO templates(id,owner_id,collection_id,name,draft_json) VALUES(?,?,?,?,?) ON CONFLICT(owner_id,collection_id,name) DO UPDATE SET draft_json=excluded.draft_json`, input.ID, uid, input.CollectionID, input.Name, string(body))
		if err != nil {
			fail(w, 500, "could not save template")
			return
		}
		jsonOut(w, 200, map[string]string{"name": input.Name})
		return
	}
	rows, err := s.db.QueryContext(r.Context(), `SELECT id,name,collection_id,draft_json FROM templates WHERE owner_id=? AND collection_id=? ORDER BY name,id`, uid, r.URL.Query().Get("collection"))
	if err != nil {
		fail(w, 500, "templates unavailable")
		return
	}
	defer rows.Close()
	out := []Template{}
	for rows.Next() {
		var t Template
		var body string
		if err = rows.Scan(&t.ID, &t.Name, &t.CollectionID, &body); err != nil {
			break
		}
		if err = json.Unmarshal([]byte(body), &t.Draft); err != nil {
			break
		}
		out = append(out, t)
	}
	if err != nil || rows.Err() != nil {
		fail(w, 500, "templates unavailable")
		return
	}
	jsonOut(w, 200, out)
}
func (s *Server) deleteTemplate(w http.ResponseWriter, r *http.Request) {
	result, err := s.db.ExecContext(r.Context(), `DELETE FROM templates WHERE id=? AND owner_id=?`, r.PathValue("id"), s.userID(r))
	if err != nil {
		fail(w, 500, "could not remove template")
		return
	}
	n, err := result.RowsAffected()
	if err != nil {
		fail(w, 500, "could not remove template")
		return
	}
	if n == 0 {
		fail(w, 404, "template not found")
		return
	}
	w.WriteHeader(204)
}
