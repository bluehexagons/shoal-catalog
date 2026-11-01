package app

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"
)

func TestTagsSearchAndSplit(t *testing.T) {
	s, item := historyItem(t)
	for _, input := range []string{`{"tags":["same"," SAME "]}`, `{"tags":[""]}`, `{"tags":["bad\nname"]}`} {
		if w := callItem(s, s.itemTags, "PUT", "/", item.ID, input); w.Code != 400 {
			t.Fatalf("invalid tags: %d %s", w.Code, w.Body.String())
		}
	}
	if w := callItem(s, s.itemTags, "PUT", "/", item.ID, `{"tags":["  Foil Rare  ","Japanese"]}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	testSearch := func(query string, want int) {
		t.Helper()
		w := improvementCall(t, s, s.inventory, "GET", "/?"+query, nil, 200)
		var page inventoryPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != want {
			t.Fatalf("%s: %s %v", query, w.Body.String(), err)
		}
	}
	testSearch("tag=foil+rare", 1)
	testSearch("q=foil+lot", 1)
	testSearch("search=fulltext&q=foi+car", 1)
	testSearch("search=fulltext&q=nonexistent", 0)
	for _, punctuation := range []string{`"`, `!`, `" OR *`, `%`} {
		testSearch("search=fulltext&q="+url.QueryEscape(punctuation), 0)
	}
	if _, err := s.db.Exec(`UPDATE items SET title='Blue Dragon', notes='Fresh notes' WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	testSearch("search=fulltext&q=dragon", 1)
	testSearch("search=fulltext&q=provenance", 0)
	ids := splitCall(t, s, item, "11111111-1111-4111-8111-111111111111", 1, 201)
	w := callItem(s, s.itemTags, "GET", "/", ids[0], "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Foil Rare") {
		t.Fatal(w.Code, w.Body.String())
	}
	testSearch("tag=Japanese", 2)
	testSearch("search=fulltext&q=japan", 2)
	if w := callItem(s, s.itemTags, "PUT", "/", item.ID, `{"tags":[]}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	testSearch("tag=Japanese", 1)
	testSearch("search=fulltext&q=japan", 1)
}

func TestTagTransferRoundTrip(t *testing.T) {
	s, item := historyItem(t)
	if w := callItem(s, s.itemTags, "PUT", "/", item.ID, `{"tags":["Foil, Rare","Japanese"]}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for _, format := range []string{"json", "csv"} {
		w := improvementCall(t, s, s.exportItems, "GET", "/?format="+format, nil, 200)
		preview, err := parseTransfer(transferInput{Format: format, Content: w.Body.String()})
		if err != nil || len(preview.Rows) != 1 || preview.Rows[0].Error != "" || len(preview.Rows[0].Item.Tags) != 2 || preview.Rows[0].Item.Tags[0] != "Foil, Rare" {
			t.Fatalf("%s: %+v %v", format, preview, err)
		}
	}
}

func TestTagsOwnerAndArchivedScope(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('other','other','hash'); INSERT INTO collections VALUES('foreign','other','Foreign','','2026-01-01'); INSERT INTO items(id,collection_id,title,kind,quantity,remaining_quantity,created_at) VALUES('private-item','foreign','Private','Other',1,1,'2026-01-01'); INSERT INTO item_tags VALUES('private-item','secret')`); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "PUT"} {
		if w := callItem(s, s.itemTags, method, "/", "private-item", `{"tags":["stolen"]}`); w.Code != 404 {
			t.Fatal(w.Code, w.Body.String())
		}
	}
	w := improvementCall(t, s, s.inventory, "GET", "/?search=fulltext&q=secret", nil, 200)
	var page inventoryPage
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 0 {
		t.Fatal(w.Body.String(), err)
	}
	if w := callItem(s, s.item, "DELETE", "/", item.ID, ""); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := callItem(s, s.itemTags, "PUT", "/", item.ID, `{"tags":["no"]}`); w.Code != 404 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := callItem(s, s.itemTags, "GET", "/", item.ID, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestTagsImportCreatesSearchableTags(t *testing.T) {
	s, _ := historyItem(t)
	input := transferInput{RequestID: "11111111-1111-4111-8111-111111111111", CollectionID: "c", Format: "csv", Content: `title,tags
New item,"[""Imported"",""Rare""]"
`}
	response := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	var preview transferPreview
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil || preview.Invalid != 0 {
		t.Fatal(response.Body.String(), err)
	}
	input.Digest = preview.Digest
	improvementCall(t, s, s.importItems, "POST", "/", input, 200)
	response = improvementCall(t, s, s.inventory, "GET", "/?search=fulltext&q=impor", nil, 200)
	var page inventoryPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || page.Total != 1 {
		t.Fatal(response.Body.String(), err)
	}
}

func TestSearchMigrationIndexesExistingItems(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`DROP TRIGGER item_search_insert; DROP TRIGGER item_search_update; DROP TRIGGER item_search_delete; DROP TRIGGER item_tags_insert; DROP TRIGGER item_tags_delete; DROP TABLE item_search; DROP TABLE item_tags; PRAGMA user_version=8`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(s.db); err != nil {
		t.Fatal(err)
	}
	response := improvementCall(t, s, s.inventory, "GET", "/?search=fulltext&q=provenance", nil, 200)
	var page inventoryPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || page.Total != 1 || page.Items[0].ID != item.ID {
		t.Fatal(response.Body.String(), err)
	}
}
