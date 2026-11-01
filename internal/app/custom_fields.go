package app

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

func migrateCustomFields(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS custom_fields(id TEXT PRIMARY KEY,collection_id TEXT NOT NULL REFERENCES collections(id),name TEXT NOT NULL COLLATE NOCASE,kind TEXT NOT NULL,options_json TEXT NOT NULL DEFAULT '[]',retired INTEGER NOT NULL DEFAULT 0,UNIQUE(collection_id,name))`,
		`CREATE TABLE IF NOT EXISTS item_field_values(item_id TEXT NOT NULL REFERENCES items(id),field_id TEXT NOT NULL REFERENCES custom_fields(id),value_json TEXT NOT NULL,PRIMARY KEY(item_id,field_id))`,
		`CREATE INDEX IF NOT EXISTS item_field_values_field ON item_field_values(field_id,item_id)`,
		`DROP TRIGGER IF EXISTS item_search_update`,
		`CREATE TRIGGER item_search_update AFTER UPDATE OF title,sku,notes,kind,details_json ON items BEGIN UPDATE item_search SET title=new.title,sku=new.sku,notes=new.notes,kind=new.kind,details=new.details_json || ' ' || COALESCE((SELECT group_concat(value_json,' ') FROM item_field_values WHERE item_id=new.id),'') WHERE rowid=new.rowid; END`,
		`CREATE TRIGGER IF NOT EXISTS item_field_values_insert AFTER INSERT ON item_field_values BEGIN UPDATE item_search SET details=(SELECT details_json FROM items WHERE id=new.item_id) || ' ' || COALESCE((SELECT group_concat(value_json,' ') FROM item_field_values WHERE item_id=new.item_id),'') WHERE rowid=(SELECT rowid FROM items WHERE id=new.item_id); END`,
		`CREATE TRIGGER IF NOT EXISTS item_field_values_update AFTER UPDATE OF value_json ON item_field_values BEGIN UPDATE item_search SET details=(SELECT details_json FROM items WHERE id=new.item_id) || ' ' || COALESCE((SELECT group_concat(value_json,' ') FROM item_field_values WHERE item_id=new.item_id),'') WHERE rowid=(SELECT rowid FROM items WHERE id=new.item_id); END`,
		`CREATE TRIGGER IF NOT EXISTS item_field_values_delete AFTER DELETE ON item_field_values BEGIN UPDATE item_search SET details=(SELECT details_json FROM items WHERE id=old.item_id) || ' ' || COALESCE((SELECT group_concat(value_json,' ') FROM item_field_values WHERE item_id=old.item_id),'') WHERE rowid=(SELECT rowid FROM items WHERE id=old.item_id); END`,
		`UPDATE item_search SET details=(SELECT details_json || ' ' || COALESCE((SELECT group_concat(value_json,' ') FROM item_field_values WHERE item_id=items.id),'') FROM items WHERE items.rowid=item_search.rowid)`,
		`PRAGMA user_version=10`,
	} {
		if _, err = tx.Exec(statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}

type CustomField struct {
	ID           string   `json:"id"`
	CollectionID string   `json:"collectionId"`
	Name         string   `json:"name"`
	Kind         string   `json:"kind"`
	Options      []string `json:"options"`
	Retired      bool     `json:"retired"`
}

func scanCustomField(row interface{ Scan(...any) error }) (CustomField, error) {
	var field CustomField
	var options string
	err := row.Scan(&field.ID, &field.CollectionID, &field.Name, &field.Kind, &options, &field.Retired)
	if err == nil {
		err = json.Unmarshal([]byte(options), &field.Options)
	}
	if field.Options == nil {
		field.Options = []string{}
	}
	return field, err
}

const customFieldSelect = `SELECT id,collection_id,name,kind,options_json,retired FROM custom_fields`

func validFieldName(name string) bool {
	return name != "" && len(name) <= 80 && !strings.ContainsFunc(name, unicode.IsControl)
}
func validateDefinition(field *CustomField) string {
	field.Name = strings.TrimSpace(field.Name)
	if !validFieldName(field.Name) {
		return "field name must be 1–80 characters"
	}
	switch field.Kind {
	case "text", "number", "date", "boolean", "url", "select":
	default:
		return "invalid field type"
	}
	if field.Kind != "select" && len(field.Options) > 0 {
		return "only select fields have choices"
	}
	if field.Kind == "select" && (len(field.Options) == 0 || len(field.Options) > 30) {
		return "select fields need 1–30 choices"
	}
	for i, option := range field.Options {
		option = strings.TrimSpace(option)
		if !validFieldName(option) {
			return "invalid choice"
		}
		for _, prior := range field.Options[:i] {
			if strings.EqualFold(option, prior) {
				return "duplicate choice"
			}
		}
		field.Options[i] = option
	}
	if field.Options == nil {
		field.Options = []string{}
	}
	return ""
}
func validateCustomValue(field CustomField, value json.RawMessage) (string, error) {
	if len(value) > 4096 {
		return "", errors.New("value is too long")
	}
	decoder := json.NewDecoder(bytes.NewReader(value))
	decoder.UseNumber()
	var decoded any
	if err := decoder.Decode(&decoded); err != nil {
		return "", errors.New("invalid value")
	}
	switch field.Kind {
	case "boolean":
		if _, ok := decoded.(bool); !ok {
			return "", errors.New("expected true or false")
		}
	case "number":
		n, ok := decoded.(json.Number)
		if !ok || len(n.String()) > 64 {
			return "", errors.New("expected a number")
		}
		f, err := strconv.ParseFloat(n.String(), 64)
		if err != nil || math.IsInf(f, 0) || math.IsNaN(f) {
			return "", errors.New("invalid number")
		}
	case "text", "date", "url", "select":
		text, ok := decoded.(string)
		if !ok || len(text) > 2000 || strings.IndexByte(text, 0) >= 0 {
			return "", errors.New("expected text of at most 2000 bytes")
		}
		switch field.Kind {
		case "date":
			d, err := time.Parse("2006-01-02", text)
			if err != nil || d.Format("2006-01-02") != text {
				return "", errors.New("expected a date in YYYY-MM-DD format")
			}
		case "url":
			u, err := url.Parse(text)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
				return "", errors.New("expected an http or https URL")
			}
		case "select":
			found := false
			for _, option := range field.Options {
				if text == option {
					found = true
				}
			}
			if !found {
				return "", errors.New("choose a listed option")
			}
		}
	default:
		return "", errors.New("invalid field type")
	}
	canonical, err := json.Marshal(decoded)
	return string(canonical), err
}

func (s *Server) collectionFields(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	if !s.owns(r, cid) {
		fail(w, 404, "collection not found")
		return
	}
	if r.Method == "GET" {
		rows, err := s.db.QueryContext(r.Context(), customFieldSelect+` WHERE collection_id=? ORDER BY retired,name COLLATE NOCASE,id`, cid)
		if err != nil {
			fail(w, 500, "fields unavailable")
			return
		}
		defer rows.Close()
		fields := []CustomField{}
		for rows.Next() {
			field, e := scanCustomField(rows)
			if e != nil {
				fail(w, 500, "fields unavailable")
				return
			}
			fields = append(fields, field)
		}
		if rows.Err() != nil {
			fail(w, 500, "fields unavailable")
			return
		}
		jsonOut(w, 200, fields)
		return
	}
	var input struct {
		Name    string   `json:"name"`
		Kind    string   `json:"kind"`
		Options []string `json:"options"`
	}
	if !decode(w, r, &input) {
		return
	}
	field := CustomField{ID: id(), CollectionID: cid, Name: input.Name, Kind: input.Kind, Options: input.Options}
	if msg := validateDefinition(&field); msg != "" {
		fail(w, 400, msg)
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "fields unavailable")
		return
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM custom_fields WHERE collection_id=?`, cid).Scan(&count); err != nil {
		fail(w, 500, "fields unavailable")
		return
	}
	if count >= 50 {
		fail(w, 400, "at most 50 fields per collection")
		return
	}
	if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM custom_fields WHERE collection_id=? AND name=? COLLATE NOCASE`, cid, field.Name).Scan(&count); err != nil {
		fail(w, 500, "fields unavailable")
		return
	}
	if count > 0 {
		fail(w, 409, "field name already exists")
		return
	}
	options, _ := json.Marshal(field.Options)
	_, err = tx.ExecContext(r.Context(), `INSERT INTO custom_fields VALUES(?,?,?,?,?,0)`, field.ID, cid, field.Name, field.Kind, string(options))
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not create field")
		return
	}
	jsonOut(w, 201, field)
}
func (s *Server) editCustomField(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	var input struct {
		Name    string `json:"name"`
		Retired bool   `json:"retired"`
	}
	if !decode(w, r, &input) {
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if !validFieldName(input.Name) {
		fail(w, 400, "invalid field name")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "fields unavailable")
		return
	}
	defer tx.Rollback()
	field, err := scanCustomField(tx.QueryRowContext(r.Context(), customFieldSelect+` WHERE id=? AND collection_id IN (SELECT id FROM collections WHERE owner_id=?)`, r.PathValue("id"), uid))
	if err == sql.ErrNoRows {
		fail(w, 404, "field not found")
		return
	}
	if err != nil {
		fail(w, 500, "fields unavailable")
		return
	}
	var n int
	err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM custom_fields WHERE collection_id=? AND name=? COLLATE NOCASE AND id<>?`, field.CollectionID, input.Name, field.ID).Scan(&n)
	if err != nil {
		fail(w, 500, "fields unavailable")
		return
	}
	if n > 0 {
		fail(w, 409, "field name already exists")
		return
	}
	_, err = tx.ExecContext(r.Context(), `UPDATE custom_fields SET name=?,retired=? WHERE id=?`, input.Name, input.Retired, field.ID)
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not update field")
		return
	}
	field.Name = input.Name
	field.Retired = input.Retired
	jsonOut(w, 200, field)
}
func (s *Server) itemCustomFields(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedItemRecord(r)
	if !ok || (r.Method != "GET" && item.ArchivedAt != nil) {
		fail(w, 404, "item not found")
		return
	}
	if r.Method == "GET" {
		rows, err := s.db.QueryContext(r.Context(), `SELECT field_id,value_json FROM item_field_values WHERE item_id=?`, item.ID)
		if err != nil {
			fail(w, 500, "values unavailable")
			return
		}
		defer rows.Close()
		values := map[string]json.RawMessage{}
		for rows.Next() {
			var field, raw string
			if err = rows.Scan(&field, &raw); err != nil || !json.Valid([]byte(raw)) {
				fail(w, 500, "values unavailable")
				return
			}
			values[field] = json.RawMessage(raw)
		}
		if rows.Err() != nil {
			fail(w, 500, "values unavailable")
			return
		}
		jsonOut(w, 200, values)
		return
	}
	var input struct {
		Values map[string]json.RawMessage `json:"values"`
	}
	if !decode(w, r, &input) {
		return
	}
	if len(input.Values) > 50 {
		fail(w, 400, "too many values")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "values unavailable")
		return
	}
	defer tx.Rollback()
	var active int
	if err = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM items WHERE id=? AND archived_at IS NULL`, item.ID).Scan(&active); err != nil {
		fail(w, 500, "values unavailable")
		return
	}
	if active != 1 {
		fail(w, 409, "item is no longer available")
		return
	}
	for fid, value := range input.Values {
		field, e := scanCustomField(tx.QueryRowContext(r.Context(), customFieldSelect+` WHERE id=? AND collection_id=?`, fid, item.CollectionID))
		if e == sql.ErrNoRows {
			fail(w, 400, "field does not belong to this collection")
			return
		}
		if e != nil {
			fail(w, 500, "values unavailable")
			return
		}
		if field.Retired {
			fail(w, 409, "retired fields cannot be edited")
			return
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			_, err = tx.ExecContext(r.Context(), `DELETE FROM item_field_values WHERE item_id=? AND field_id=?`, item.ID, fid)
		} else {
			var canonical string
			canonical, e = validateCustomValue(field, value)
			if e != nil {
				fail(w, 400, fmt.Sprintf("%s: %s", field.Name, e))
				return
			}
			_, err = tx.ExecContext(r.Context(), `INSERT INTO item_field_values VALUES(?,?,?) ON CONFLICT(item_id,field_id) DO UPDATE SET value_json=excluded.value_json`, item.ID, fid, canonical)
		}
		if err != nil {
			fail(w, 500, "could not save values")
			return
		}
	}
	if err = insertEvent(r.Context(), tx, item.ID, "custom fields updated", ""); err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not save values")
		return
	}
	jsonOut(w, 200, map[string]bool{"saved": true})
}
