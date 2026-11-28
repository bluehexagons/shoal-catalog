package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func callItem(s *Server, handler http.HandlerFunc, method, path, iid, body string) *httptest.ResponseRecorder {
	r := featureRequest(method, path, []byte(body))
	r.SetPathValue("id", iid)
	response := httptest.NewRecorder()
	handler(response, r)
	return response
}

func historyItem(t *testing.T) (*Server, Item) {
	t.Helper()
	s := featureServer(t)
	s.db.SetMaxOpenConns(1)
	if _, err := s.db.Exec(`PRAGMA foreign_keys=ON; INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	response := callItem(s, s.items, "POST", "/api/collections/c/items", "c", `{"title":"Card lot","kind":"Trading card","quantity":3,"sku":"LOT-1","costMinor":300,"notes":"Private provenance"}`)
	var item Item
	if err := json.Unmarshal(response.Body.Bytes(), &item); err != nil || response.Code != 201 {
		t.Fatalf("create item: %d %s %v", response.Code, response.Body.String(), err)
	}
	return s, item
}

func TestArchiveRestorePreservesRecordsAndDoesNotRepost(t *testing.T) {
	s, item := historyItem(t)
	media := []byte("original photo bytes")
	digest := sha256.Sum256(media)
	h := hex.EncodeToString(digest[:])
	dir := filepath.Join(s.dataDir, "objects", h[:2], h[2:4])
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, h), media, 0600); err != nil {
		t.Fatal(err)
	}
	photoID := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if _, err := s.db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES(?,?,?,?,?,?)`, photoID, item.ID, h, "front.png", "image/png", item.CreatedAt); err != nil {
		t.Fatal(err)
	}
	listing := callItem(s, s.listing, "PUT", "/api/items/i/listing", item.ID, `{"title":"Card lot","priceMinor":600,"currency":"USD","channel":"Shop","state":"posted","photoIds":["`+photoID+`"]}`)
	if listing.Code != 200 {
		t.Fatalf("listing: %d %s", listing.Code, listing.Body.String())
	}
	sale := callItem(s, s.sales, "POST", "/api/items/i/sales", item.ID, `{"id":"11111111-1111-4111-8111-111111111111","quantity":1,"grossMinor":600,"currency":"USD"}`)
	if sale.Code != 201 {
		t.Fatalf("sale: %d %s", sale.Code, sale.Body.String())
	}
	archived := callItem(s, s.item, "DELETE", "/api/items/i", item.ID, "")
	if archived.Code != 204 {
		t.Fatalf("archive: %d %s", archived.Code, archived.Body.String())
	}
	get := callItem(s, s.item, "GET", "/api/items/i", item.ID, "")
	var saved Item
	if err := json.Unmarshal(get.Body.Bytes(), &saved); err != nil || get.Code != 200 || saved.ArchivedAt == nil || len(saved.Photos) != 1 || saved.Remaining != 2 || saved.Notes != item.Notes || saved.ListingState != "ended" {
		t.Fatalf("archived detail: %d %+v %v", get.Code, saved, err)
	}
	for _, query := range []struct {
		path string
		want int
	}{{"/api/inventory", 0}, {"/api/inventory?archived=true", 1}} {
		response := httptest.NewRecorder()
		s.inventory(response, featureRequest("GET", query.path, nil))
		var page inventoryPage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || response.Code != 200 || page.Total != query.want {
			t.Fatalf("inventory: %d %s %v", response.Code, response.Body.String(), err)
		}
	}
	for _, request := range []struct {
		handler      http.HandlerFunc
		method, path string
	}{
		{s.item, "PUT", "/api/items/i"}, {s.upload, "POST", "/api/items/i/photos"},
		{s.listing, "PUT", "/api/items/i/listing"}, {s.sales, "POST", "/api/items/i/sales"},
	} {
		if response := callItem(s, request.handler, request.method, request.path, item.ID, `{}`); response.Code != 404 {
			t.Fatalf("archived record writable at %s: %d", request.path, response.Code)
		}
	}
	if response := callItem(s, s.sales, "GET", "/api/items/i/sales", item.ID, ""); response.Code != 200 {
		t.Fatalf("archived sales unavailable: %d", response.Code)
	}
	if response := callItem(s, s.downloadItemPhotos, "GET", "/api/items/i/photos.zip", item.ID, ""); response.Code != 200 {
		t.Fatalf("archived photos unavailable: %d %s", response.Code, response.Body.String())
	}
	history := callItem(s, s.itemHistory, "GET", "/api/items/i/history?limit=2", item.ID, "")
	var page historyPage
	if err := json.Unmarshal(history.Body.Bytes(), &page); err != nil || history.Code != 200 || page.Total != 4 || len(page.Events) != 2 || page.Events[0].Type != "archived" || page.Events[1].Type != "sold" {
		t.Fatalf("history: %d %s %v", history.Code, history.Body.String(), err)
	}
	for attempt := 0; attempt < 2; attempt++ {
		if response := callItem(s, s.restoreItem, "POST", "/api/items/i/restore", item.ID, ""); response.Code != 200 {
			t.Fatalf("restore: %d %s", response.Code, response.Body.String())
		}
	}
	get = callItem(s, s.item, "GET", "/api/items/i", item.ID, "")
	if err := json.Unmarshal(get.Body.Bytes(), &saved); err != nil || saved.ArchivedAt != nil || saved.Remaining != 2 || saved.Quantity != 3 || saved.ListingState != "ended" || len(saved.Photos) != 1 || saved.SKU != item.SKU || saved.FamilyID != item.FamilyID || saved.Cost == nil || *saved.Cost != 300 {
		t.Fatalf("restore changed records: %+v %v", saved, err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM events WHERE item_id=? AND type='restored'`, item.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("restore retry duplicated history: %d %v", count, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM sales WHERE item_id=?`, item.ID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("sale record lost: %d %v", count, err)
	}
}

func TestRestoreItemRollsBackWhenHistoryCannotBeWritten(t *testing.T) {
	s, item := historyItem(t)
	if response := callItem(s, s.item, "DELETE", "/api/items/i", item.ID, ""); response.Code != 204 {
		t.Fatalf("archive: %d", response.Code)
	}
	if _, err := s.db.Exec(`CREATE TRIGGER reject_restore BEFORE INSERT ON events WHEN NEW.type='restored' BEGIN SELECT RAISE(ABORT,'history failure'); END`); err != nil {
		t.Fatal(err)
	}
	response := callItem(s, s.restoreItem, "POST", "/api/items/i/restore", item.ID, "")
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM items WHERE id=? AND archived_at IS NOT NULL`, item.ID).Scan(&count); err != nil || response.Code != 500 || count != 1 {
		t.Fatalf("failed restore changed item: status=%d archived=%d err=%v", response.Code, count, err)
	}
}

func TestArchivedRecordsAndHistoryStayWithinOwner(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('foreign','foreign','hash'); UPDATE collections SET owner_id='foreign' WHERE id='c'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE items SET archived_at='2026-10-13T00:00:00Z' WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	for _, request := range []struct {
		handler      http.HandlerFunc
		method, path string
	}{
		{s.item, "GET", "/api/items/i"}, {s.itemHistory, "GET", "/api/items/i/history"},
		{s.restoreItem, "POST", "/api/items/i/restore"}, {s.sales, "GET", "/api/items/i/sales"},
		{s.downloadItemPhotos, "GET", "/api/items/i/photos.zip"}, {s.relatedItems, "GET", "/api/items/i/related"},
	} {
		if response := callItem(s, request.handler, request.method, request.path, item.ID, ""); response.Code != 404 {
			t.Fatalf("foreign archived record exposed at %s: %d", request.path, response.Code)
		}
	}
	response := httptest.NewRecorder()
	s.inventory(response, featureRequest("GET", "/api/inventory?archived=true", nil))
	var page inventoryPage
	if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || page.Total != 0 {
		t.Fatalf("foreign inventory exposed: %s %v", response.Body.String(), err)
	}
}

func TestHistoryPagingKeepsWriteOrderWithinSameSecond(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`DELETE FROM events`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO events VALUES('z',?,'archived','','2026-10-13T00:00:00Z'),('a',?,'restored','','2026-10-13T00:00:00Z')`, item.ID, item.ID); err != nil {
		t.Fatal(err)
	}
	for _, query := range []struct{ path, want string }{{"/api/items/i/history?limit=1", "a"}, {"/api/items/i/history?limit=1&offset=1", "z"}} {
		response := callItem(s, s.itemHistory, "GET", query.path, item.ID, "")
		var page historyPage
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || response.Code != 200 || page.Total != 2 || len(page.Events) != 1 || page.Events[0].ID != query.want {
			t.Fatalf("history order: %d %s %v", response.Code, response.Body.String(), err)
		}
	}
	for _, query := range []string{"limit=0", "limit=101", "offset=-1", "offset=x"} {
		if response := callItem(s, s.itemHistory, "GET", "/api/items/i/history?"+query, item.ID, ""); response.Code != 400 {
			t.Fatalf("invalid history paging accepted: %s", query)
		}
	}
	response := httptest.NewRecorder()
	s.inventory(response, featureRequest("GET", "/api/inventory?archived=maybe", nil))
	if response.Code != 400 {
		t.Fatalf("invalid archive filter accepted: %d", response.Code)
	}
}
