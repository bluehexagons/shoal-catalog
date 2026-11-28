package app

import (
	"encoding/json"
	"fmt"
	"testing"
)

func TestNestedLocationInterchangePreservesDuplicateNames(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`INSERT INTO locations VALUES('root','c','Cabinet'),('page','c','A/B'),('pocket1','c','Pocket'),('pocket2','c','Pocket'),('page2','c','Page 2'),('pocket3','c','Pocket'); INSERT INTO location_parents VALUES('page','root'),('pocket1','page'),('pocket2','page'),('page2','root'),('pocket3','page2')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE items SET location_id='pocket1' WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	for n, lid := range []string{"pocket2", "pocket3"} {
		w := callItem(s, s.items, "POST", "/", "c", fmt.Sprintf(`{"title":"Different card %d","kind":"Other","quantity":1,"locationId":%q}`, n, lid))
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	for n, format := range []string{"csv", "json"} {
		exported := improvementCall(t, s, s.exportItems, "GET", "/?collection=c&format="+format, nil, 200)
		cid := fmt.Sprintf("destination%d", n)
		if _, err := s.db.Exec(`INSERT INTO collections VALUES(?,'u',?,'','2026-01-01')`, cid, cid); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO locations VALUES(?,?,'Cabinet')`, "existing"+cid, cid); err != nil {
			t.Fatal(err)
		}
		input := transferInput{RequestID: fmt.Sprintf("aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaa%d", n), CollectionID: cid, Format: format, Content: exported.Body.String(), Duplicates: "allow"}
		previewResponse := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
		var preview transferPreview
		if err := json.Unmarshal(previewResponse.Body.Bytes(), &preview); err != nil || preview.Invalid != 0 || len(preview.Rows) != 3 {
			t.Fatal(previewResponse.Body.String(), err)
		}
		input.Digest = preview.Digest
		improvementCall(t, s, s.importItems, "POST", "/", input, 200)
		var count, roots, siblings int
		if err := s.db.QueryRow(`SELECT count(*) FROM locations WHERE collection_id=?`, cid).Scan(&count); err != nil || count != 6 {
			t.Fatal("location count", count, err)
		}
		if err := s.db.QueryRow(`SELECT count(*) FROM locations l LEFT JOIN location_parents p ON p.location_id=l.id WHERE l.collection_id=? AND p.parent_id IS NULL`, cid).Scan(&roots); err != nil || roots != 1 {
			t.Fatal("root count", roots, err)
		}
		if err := s.db.QueryRow(`SELECT count(DISTINCT i.location_id) FROM items i JOIN locations l ON l.id=i.location_id JOIN location_parents p ON p.location_id=l.id JOIN locations parent ON parent.id=p.parent_id WHERE i.collection_id=? AND parent.name='A/B' AND l.name='Pocket'`, cid).Scan(&siblings); err != nil || siblings != 2 {
			t.Fatal("sibling identities", siblings, err)
		}
	}
	// Re-import into the original collection reuses its exact location IDs.
	exported := improvementCall(t, s, s.exportItems, "GET", "/?collection=c&format=json", nil, 200)
	input := transferInput{RequestID: "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb", CollectionID: "c", Format: "json", Content: exported.Body.String(), Duplicates: "allow"}
	previewResponse := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	var preview transferPreview
	json.Unmarshal(previewResponse.Body.Bytes(), &preview)
	input.Digest = preview.Digest
	improvementCall(t, s, s.importItems, "POST", "/", input, 200)
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM locations WHERE collection_id='c'`).Scan(&count); err != nil || count != 6 {
		t.Fatal(count, err)
	}
}
func TestInconsistentImportedLocationPathRejected(t *testing.T) {
	s, _ := historyItem(t)
	content := `{"format":"shoal-items-v1","items":[{"title":"First","kind":"Other","quantity":1,"locationPath":[{"id":"same","name":"First"}]},{"title":"Second","kind":"Other","quantity":1,"locationPath":[{"id":"same","name":"Second"}]}]}`
	input := transferInput{RequestID: "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", CollectionID: "c", Format: "json", Content: content}
	w := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	var preview transferPreview
	if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || preview.Invalid != 1 {
		t.Fatal(w.Body.String(), err)
	}
	input.Digest = preview.Digest
	improvementCall(t, s, s.importItems, "POST", "/", input, 400)
}

func TestInterchangeAllocatesRemainingLotCost(t *testing.T) {
	s, item := historyItem(t)
	if w := callItem(s, s.sales, "POST", "/", item.ID, `{"id":"11111111-1111-4111-8111-111111111111","quantity":1,"grossMinor":100,"currency":"USD"}`); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	w := improvementCall(t, s, s.exportItems, "GET", "/?format=json", nil, 200)
	preview, err := parseTransfer(transferInput{Format: "json", Content: w.Body.String()})
	if err != nil || len(preview.Rows) != 1 || preview.Rows[0].Item.Quantity != 2 || preview.Rows[0].Item.Cost == nil || *preview.Rows[0].Item.Cost != 200 {
		t.Fatal(w.Body.String(), err)
	}
}
