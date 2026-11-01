package app

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func createTestField(t *testing.T, s *Server, kind, name string, options []string) CustomField {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"name": name, "kind": kind, "options": options})
	w := callItem(s, s.collectionFields, "POST", "/", "c", string(body))
	var field CustomField
	if err := json.Unmarshal(w.Body.Bytes(), &field); err != nil || w.Code != 201 {
		t.Fatal(w.Code, w.Body.String(), err)
	}
	return field
}
func TestCustomFieldsTypedValidationSearchAndSplits(t *testing.T) {
	s, item := historyItem(t)
	fields := []CustomField{createTestField(t, s, "text", "Signature", nil), createTestField(t, s, "number", "Weight", nil), createTestField(t, s, "date", "Release", nil), createTestField(t, s, "boolean", "Graded", nil), createTestField(t, s, "url", "Reference", nil), createTestField(t, s, "select", "Finish", []string{"Matte", "Foil"})}
	values := map[string]any{fields[0].ID: "Hand signed", fields[1].ID: 1.25, fields[2].ID: "2026-10-31", fields[3].ID: false, fields[4].ID: "https://example.test/card", fields[5].ID: "Foil"}
	body, _ := json.Marshal(map[string]any{"values": values})
	if w := callItem(s, s.itemCustomFields, "PUT", "/", item.ID, string(body)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	w := callItem(s, s.itemCustomFields, "GET", "/", item.ID, "")
	var saved map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &saved); err != nil || len(saved) != 6 || saved[fields[3].ID] != false {
		t.Fatal(w.Body.String(), err)
	}
	for _, q := range []string{"?q=signed", "?search=fulltext&q=sign"} {
		response := improvementCall(t, s, s.inventory, "GET", "/"+q, nil, 200)
		var page inventoryPage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || page.Total != 1 {
			t.Fatal(q, response.Body.String(), err)
		}
	}
	// A bad value rejects the whole request, regardless of map iteration order.
	bad := map[string]any{fields[0].ID: "Should not save", fields[1].ID: "one"}
	b, _ := json.Marshal(map[string]any{"values": bad})
	if w = callItem(s, s.itemCustomFields, "PUT", "/", item.ID, string(b)); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = callItem(s, s.itemCustomFields, "GET", "/", item.ID, "")
	if !strings.Contains(w.Body.String(), "Hand signed") {
		t.Fatal(w.Body.String())
	}
	for _, pair := range []struct {
		f     CustomField
		value any
	}{{fields[2], "2026-02-30"}, {fields[3], "true"}, {fields[4], "javascript:alert(1)"}, {fields[5], "Unknown"}} {
		b, _ = json.Marshal(map[string]any{"values": map[string]any{pair.f.ID: pair.value}})
		if w = callItem(s, s.itemCustomFields, "PUT", "/", item.ID, string(b)); w.Code != 400 {
			t.Fatal(pair.f.Kind, w.Code, w.Body.String())
		}
	}
	ids := splitCall(t, s, item, "11111111-1111-4111-8111-111111111111", 1, 201)
	w = callItem(s, s.itemCustomFields, "GET", "/", ids[0], "")
	if !strings.Contains(w.Body.String(), "Hand signed") {
		t.Fatal(w.Body.String())
	}
	// Rename and retire keep existing values, and a retired field is read-only.
	w = callItem(s, s.editCustomField, "PATCH", "/", fields[0].ID, `{"name":"Autograph","retired":true}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	b, _ = json.Marshal(map[string]any{"values": map[string]any{fields[0].ID: nil}})
	if w = callItem(s, s.itemCustomFields, "PUT", "/", item.ID, string(b)); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	w = callItem(s, s.itemCustomFields, "GET", "/", item.ID, "")
	if !strings.Contains(w.Body.String(), "Hand signed") {
		t.Fatal(w.Body.String())
	}
}
func TestCustomFieldsOwnerAndCollectionScope(t *testing.T) {
	s, item := historyItem(t)
	field := createTestField(t, s, "text", "Origin", nil)
	if _, err := s.db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('other','other','hash'); INSERT INTO collections VALUES('foreign','other','Foreign','','2026-01-01'); INSERT INTO items(id,collection_id,title,kind,quantity,remaining_quantity,created_at) VALUES('private-item','foreign','Private','Other',1,1,'2026-01-01'); INSERT INTO custom_fields VALUES('private-field','foreign','Secret','text','[]',0)`); err != nil {
		t.Fatal(err)
	}
	if w := callItem(s, s.collectionFields, "GET", "/", "foreign", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := callItem(s, s.editCustomField, "PATCH", "/", "private-field", `{"name":"stolen","retired":false}`); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := callItem(s, s.itemCustomFields, "PUT", "/", item.ID, `{"values":{"private-field":"stolen"}}`); w.Code != 400 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := callItem(s, s.itemCustomFields, "GET", "/", "private-item", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := callItem(s, s.collectionFields, "POST", "/", "c", fmt.Sprintf(`{"name":%q,"kind":"text"}`, strings.ToUpper(field.Name))); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestCustomFieldsTransferRoundTripAndConflicts(t *testing.T) {
	s, item := historyItem(t)
	field := createTestField(t, s, "select", "Finish", []string{"Matte", "Foil"})
	body, _ := json.Marshal(map[string]any{"values": map[string]any{field.ID: "Foil"}})
	if w := callItem(s, s.itemCustomFields, "PUT", "/", item.ID, string(body)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for i, format := range []string{"json", "csv"} {
		exported := improvementCall(t, s, s.exportItems, "GET", "/?collection=c&format="+format, nil, 200)
		parsed, err := parseTransfer(transferInput{Format: format, Content: exported.Body.String()})
		if err != nil || len(parsed.Rows) != 1 || len(parsed.Rows[0].Item.CustomFields) != 1 || string(parsed.Rows[0].Item.CustomFields[0].Value) != `"Foil"` {
			t.Fatal(exported.Body.String(), err)
		}
		cid := fmt.Sprintf("c%d", i)
		if _, err = s.db.Exec(`INSERT INTO collections VALUES(?, 'u', ?, '', '2026-01-01')`, cid, cid); err != nil {
			t.Fatal(err)
		}
		input := transferInput{RequestID: fmt.Sprintf("11111111-1111-4111-8111-11111111111%d", i), CollectionID: cid, Format: format, Content: exported.Body.String()}
		w := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
		var preview transferPreview
		if err = json.Unmarshal(w.Body.Bytes(), &preview); err != nil || preview.Invalid != 0 {
			t.Fatal(w.Body.String(), err)
		}
		input.Digest = preview.Digest
		w = improvementCall(t, s, s.importItems, "POST", "/", input, 200)
		var result struct {
			IDs []string `json:"ids"`
		}
		if err = json.Unmarshal(w.Body.Bytes(), &result); err != nil || len(result.IDs) != 1 {
			t.Fatal(w.Body.String(), err)
		}
		w = callItem(s, s.itemCustomFields, "GET", "/", result.IDs[0], "")
		if !strings.Contains(w.Body.String(), `"Foil"`) {
			t.Fatal(w.Body.String())
		}
		w = improvementCall(t, s, s.inventory, "GET", "/?collection="+cid+"&search=fulltext&q=foi", nil, 200)
		var page inventoryPage
		if err = json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 1 {
			t.Fatal(w.Body.String(), err)
		}
	}
	// Conflicting field definitions are rejected at preview and leave the catalog unchanged.
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('bad','u','Bad','','2026-01-01'); INSERT INTO custom_fields VALUES('badfield','bad','Finish','number','[]',0)`); err != nil {
		t.Fatal(err)
	}
	exported := improvementCall(t, s, s.exportItems, "GET", "/?format=json&collection=c", nil, 200)
	input := transferInput{RequestID: "22222222-2222-4222-8222-222222222222", CollectionID: "bad", Format: "json", Content: exported.Body.String()}
	w := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	var preview transferPreview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || preview.Invalid != 1 {
		t.Fatal(w.Body.String(), err)
	}
	input.Digest = preview.Digest
	improvementCall(t, s, s.importItems, "POST", "/", input, 400)
}
