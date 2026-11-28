package app

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRuntimeDatabasePreservesSettingsOnReplacementConnections(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "catalog #1? private")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := openRuntimeDatabase(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := migrate(db); err != nil {
		t.Fatal(err)
	}
	// Close every idle connection so each operation must open a replacement.
	db.SetMaxIdleConns(0)
	for _, setting := range []struct {
		query string
		want  int
	}{{"PRAGMA foreign_keys", 1}, {"PRAGMA busy_timeout", 5000}} {
		var value int
		if err := db.QueryRow(setting.query).Scan(&value); err != nil || value != setting.want {
			t.Fatal(setting.query, value, err)
		}
	}
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil || mode != "wal" {
		t.Fatal(mode, err)
	}
	if _, err := db.Exec(`INSERT INTO collections VALUES('c','missing-owner','Cards','','2026-10-29')`); err == nil {
		t.Fatal("replacement connection allowed an orphan collection")
	}
	var matches int
	if err := db.QueryRow(`SELECT count(*) FROM item_search WHERE item_search MATCH 'card'`).Scan(&matches); err != nil {
		t.Fatal("full-text search unavailable on replacement connection", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "cardhoard.sqlite3")); err != nil {
		t.Fatal("database filename was not preserved", err)
	}
}

func TestSaleStorageFailureRollsBackAndRetries(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`CREATE TRIGGER fail_sale_event BEFORE INSERT ON events WHEN NEW.type='sold' BEGIN SELECT RAISE(ABORT,'injected event failure'); END`); err != nil {
		t.Fatal(err)
	}
	payload := `{"id":"11111111-1111-4111-8111-111111111111","quantity":1,"grossMinor":100,"costBasisMinor":200,"currency":"USD"}`
	w := callItem(s, s.sales, "POST", "/", item.ID, payload)
	if w.Code != 500 || itemValue(t, s, item.ID).Remaining != 3 {
		t.Fatal("failed sale changed stock", w.Code, w.Body.String())
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM sales`).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed sale remained", count, err)
	}
	if _, err := s.db.Exec(`DROP TRIGGER fail_sale_event`); err != nil {
		t.Fatal(err)
	}
	w = callItem(s, s.sales, "POST", "/", item.ID, payload)
	if w.Code != 201 || itemValue(t, s, item.ID).Remaining != 2 {
		t.Fatal("retry failed", w.Code, w.Body.String())
	}
	w = callItem(s, s.sales, "POST", "/", item.ID, payload)
	if w.Code != 200 || itemValue(t, s, item.ID).Remaining != 2 {
		t.Fatal("retry consumed stock twice", w.Code, w.Body.String())
	}
}

func TestPurchaseRetryReturnsStoredRecordAndSurvivesStorageFailure(t *testing.T) {
	s, item := historyItem(t)
	input := map[string]any{"id": "11111111-1111-4111-8111-111111111111", "purchasedOn": "2026-10-28", "source": "Shop", "currency": "USD", "itemIds": []string{item.ID}}
	if _, err := s.db.Exec(`CREATE TRIGGER fail_purchase BEFORE INSERT ON acquisitions BEGIN SELECT RAISE(ABORT,'private storage failure'); END`); err != nil {
		t.Fatal(err)
	}
	w := improvementCall(t, s, s.acquisitions, "POST", "/", input, 500)
	if strings.Contains(w.Body.String(), "private storage") {
		t.Fatal("storage details leaked")
	}
	if _, err := s.db.Exec(`DROP TRIGGER fail_purchase`); err != nil {
		t.Fatal(err)
	}
	w = improvementCall(t, s, s.acquisitions, "POST", "/", input, 201)
	var created Acquisition
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil || created.CreatedAt == "" || created.ItemCount != 1 {
		t.Fatal(created, err)
	}
	// A client may echo server-generated fields, without changing the operation.
	input["createdAt"], input["itemCount"] = created.CreatedAt, created.ItemCount
	w = improvementCall(t, s, s.acquisitions, "POST", "/", input, 200)
	var retried Acquisition
	if err := json.Unmarshal(w.Body.Bytes(), &retried); err != nil || retried != created {
		t.Fatal(retried, created, err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM acquisitions`).Scan(&count); err != nil || count != 1 {
		t.Fatal(count, err)
	}
}

func TestArchiveViewsPreserveDeletedReferencesAndUnicode(t *testing.T) {
	s, _ := historyItem(t)
	for index, filters := range []map[string]string{
		{"collection": "deleted-collection"},
		{"collection": "c", "location": "deleted-location"},
		{"collection": "c", "location": "none"},
	} {
		// 99 bytes: truncation must preserve whole runes.
		name := strings.Repeat("界", 32) + string(rune('界'+index))
		improvementCall(t, s, s.savedViews, "POST", "/", map[string]any{"name": name, "filters": filters}, 201)
	}
	target := featureServer(t)
	if _, err := target.mergeArchive(context.Background(), s.dataDir, "u"); err != nil {
		t.Fatal(err)
	}
	rows, err := target.db.Query(`SELECT name,filters FROM saved_views`)
	if err != nil {
		t.Fatal(err)
	}
	var views []map[string]string
	for rows.Next() {
		var importedName, body string
		if err := rows.Scan(&importedName, &body); err != nil {
			t.Fatal(err)
		}
		if !utf8.ValidString(importedName) || len(importedName) > 100 {
			t.Fatal("invalid imported name", importedName)
		}
		var filters map[string]string
		if err := json.Unmarshal([]byte(body), &filters); err != nil {
			t.Fatal(err)
		}
		views = append(views, filters)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	rows.Close()
	if len(views) != 3 {
		t.Fatal(views)
	}
	for _, filters := range views {
		if filters["collection"] == "" || filters["collection"] == "c" {
			t.Fatal("collection reference broadened or not remapped", filters)
		}
		if filters["location"] != "none" {
			query := "/?collection=" + filters["collection"] + "&location=" + filters["location"]
			w := improvementCall(t, target, target.inventory, "GET", query, nil, 200)
			var page inventoryPage
			if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 0 {
				t.Fatal("deleted reference broadened results", w.Body.String(), err)
			}
			if !strings.HasPrefix(filters["collection"], "missing-") && !strings.HasPrefix(filters["location"], "missing-") {
				t.Fatal("deleted reference was cleared", filters)
			}
		} else {
			w := improvementCall(t, target, target.inventory, "GET", "/?collection="+filters["collection"]+"&location=none", nil, 200)
			if !strings.Contains(w.Body.String(), `"total":1`) {
				t.Fatal("unassigned-location view changed", w.Body.String())
			}
		}
	}
}

func TestDuplicateIdentityKeysDeduplicateMatchesAndFindCrossTypeSKU(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`UPDATE items SET details_json='{"set":"Base","cardNumber":"A1"}' WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO items(id,collection_id,title,kind,sku,details_json,quantity,remaining_quantity,created_at) VALUES
('same','c','card lot','Trading card','lot-1','{"set":"base","cardNumber":"a1"}',1,1,'2026-01-01'),
('cross-type','c','Different title','Other','LOT-1','{}',1,1,'2026-01-01'),
('card-number','c','Another title','Trading card','','{"set":"BASE","cardNumber":"a1"}',1,1,'2026-01-01'),
('set-only','c','No number','Trading card','','{"set":"Base"}',1,1,'2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	w := improvementCall(t, s, s.duplicates, "GET", "/", nil, 200)
	var page struct {
		Total int
		Pairs []struct {
			First, Second Item
			Reason        string
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != 5 || len(page.Pairs) != 5 {
		t.Fatal(w.Body.String(), err)
	}
	reasons := map[string]int{}
	for _, pair := range page.Pairs {
		if pair.First.ID == "set-only" || pair.Second.ID == "set-only" {
			t.Fatal("set alone matched")
		}
		reasons[pair.Reason]++
	}
	if reasons["Same SKU"] != 3 || reasons["Same set and card number"] != 2 {
		t.Fatal(reasons)
	}
}

func TestDuplicateReviewSkipsLargeIntentionalFamilies(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<2500)
INSERT INTO items(id,collection_id,family_id,title,kind,quantity,remaining_quantity,created_at)
SELECT 'child-'||x,'c',?,'Card lot','Trading card',1,1,'2026-01-01' FROM n`, item.ID); err != nil {
		t.Fatal(err)
	}
	w := improvementCall(t, s, s.duplicates, "GET", "/", nil, 200)
	if !strings.Contains(w.Body.String(), `"total":0`) {
		t.Fatal("intentional family appeared in review", w.Body.String())
	}
}

func TestPhotoLimitKeepsExistingPhotosManageable(t *testing.T) {
	s, item := historyItem(t)
	original := seedPhoto(t, s, item.ID, "first")
	if _, err := s.db.Exec(`WITH RECURSIVE n(x) AS (SELECT 1 UNION ALL SELECT x+1 FROM n WHERE x<999)
INSERT INTO photos(id,item_id,object_hash,name,mime,created_at,sort_order)
SELECT 'photo-'||x,?,?,'copy.png','image/png','2026-01-01',x FROM n`, item.ID, hash(string(original))); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("photos", "extra.png")
	if err != nil {
		t.Fatal(err)
	}
	part.Write(original)
	writer.Close()
	r := featureRequest("POST", "/", body.Bytes())
	r.SetPathValue("id", item.ID)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	w := httptest.NewRecorder()
	s.upload(w, r)
	if w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	photos := itemValue(t, s, item.ID).Photos
	if len(photos) != 1000 {
		t.Fatal("attachment partially committed", len(photos))
	}
	order := []string{}
	for _, p := range photos {
		order = append(order, p.ID)
	}
	payload, _ := json.Marshal(map[string]any{"order": order})
	w = callItem(s, s.arrangePhotos, "PUT", "/", item.ID, string(payload))
	if w.Code != 204 {
		t.Fatal("existing photos no longer manageable", w.Code, w.Body.String())
	}
}

func TestPhotoBatchByteLimitAllowsMultipartOverhead(t *testing.T) {
	for _, overLimit := range []bool{false, true} {
		name := "exactly 100 MiB"
		if overLimit {
			name = "100 MiB plus one byte"
		}
		t.Run(name, func(t *testing.T) {
			s, item := historyItem(t)
			original := seedPhoto(t, s, item.ID, "existing")
			// PNG decoding permits trailing bytes. Reuse a small valid image padded
			// to the file limit, with the multipart request stored on disk.
			photo := make([]byte, maxUpload)
			copy(photo, original)
			body, err := os.CreateTemp(t.TempDir(), "batch-*")
			if err != nil {
				t.Fatal(err)
			}
			defer body.Close()
			writer := multipart.NewWriter(body)
			for n := 0; n < 10; n++ {
				part, err := writer.CreateFormFile("photos", "padded.png")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write(photo); err != nil {
					t.Fatal(err)
				}
			}
			if overLimit {
				part, err := writer.CreateFormFile("photos", "extra.png")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := part.Write([]byte{0}); err != nil {
					t.Fatal(err)
				}
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			size, err := body.Seek(0, 2)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := body.Seek(0, 0); err != nil {
				t.Fatal(err)
			}
			r := featureRequest("POST", "/", nil)
			r.Body, r.ContentLength = body, size
			r.SetPathValue("id", item.ID)
			r.Header.Set("Content-Type", writer.FormDataContentType())
			w := httptest.NewRecorder()
			s.upload(w, r)
			wantCode, wantPhotos := 201, 11
			if overLimit {
				wantCode, wantPhotos = 413, 1
			}
			if w.Code != wantCode || len(itemValue(t, s, item.ID).Photos) != wantPhotos {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}

func TestLedgerExportFailsBeforeSendingPartialCSV(t *testing.T) {
	s, item := historyItem(t)
	w := callItem(s, s.sales, "POST", "/", item.ID, `{"id":"11111111-1111-4111-8111-111111111111","quantity":1,"grossMinor":100,"currency":"USD"}`)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, err := s.db.Exec(`UPDATE sales SET gross_minor='unreadable'`); err != nil {
		t.Fatal(err)
	}
	w = improvementCall(t, s, s.ledger, "GET", "/?format=csv", nil, 500)
	if w.Header().Get("Content-Disposition") != "" || strings.Contains(w.Body.String(), "sale_id,") {
		t.Fatal("partial CSV sent as success", w.Header(), w.Body.String())
	}
	files, err := filepath.Glob(filepath.Join(s.dataDir, ".sales-export-*"))
	if err != nil || len(files) != 0 {
		t.Fatal("temporary export retained", files, err)
	}
}
