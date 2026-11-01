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
)

func splitCall(t *testing.T, s *Server, item Item, request string, count int, want int) []string {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"id": request, "count": count, "expectedRemaining": item.Remaining, "expectedCostMinor": item.Cost})
	w := callItem(s, s.splitLot, "POST", "/", item.ID, string(body))
	if w.Code != want {
		t.Fatalf("split: %d %s", w.Code, w.Body.String())
	}
	var result struct{ ItemIDs []string }
	json.Unmarshal(w.Body.Bytes(), &result)
	return result.ItemIDs
}
func TestLotSplitPreservesCostsStockHistoryAndRetries(t *testing.T) {
	s, item := historyItem(t)
	s.db.Exec(`UPDATE items SET cost_minor=301 WHERE id=?`, item.ID)
	item = itemValue(t, s, item.ID)
	ids := splitCall(t, s, item, "11111111-1111-4111-8111-111111111111", 2, 201)
	retry := splitCall(t, s, item, "11111111-1111-4111-8111-111111111111", 2, 200)
	if strings.Join(ids, ",") != strings.Join(retry, ",") {
		t.Fatal("retry changed children")
	}
	source := itemValue(t, s, item.ID)
	if source.Quantity != 3 || source.Remaining != 1 || source.Transferred != 2 || *source.Cost != 101 {
		t.Fatalf("source: %+v", source)
	}
	for _, iid := range ids {
		child := itemValue(t, s, iid)
		if child.Quantity != 1 || child.Remaining != 1 || *child.Cost != 100 || child.SourceItemID != item.ID || child.SKU != "" || child.AskingPrice != nil {
			t.Fatalf("child: %+v", child)
		}
	}
	// Ordinary edits and bulk state changes cannot recreate transferred units.
	body, _ := json.Marshal(source)
	w := callItem(s, s.item, "PUT", "/", item.ID, string(body))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if itemValue(t, s, item.ID).Remaining != 1 {
		t.Fatal("edit duplicated stock")
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID}, "status": "available"}, 200)
	if itemValue(t, s, item.ID).Remaining != 1 {
		t.Fatal("bulk duplicated stock")
	}
	source = itemValue(t, s, item.ID)
	last := splitCall(t, s, source, "22222222-2222-4222-8222-222222222222", 1, 201)
	if *itemValue(t, s, last[0]).Cost != 101 {
		t.Fatal("lost remainder")
	}
	source = itemValue(t, s, item.ID)
	if source.Remaining != 0 || source.ArchivedAt == nil || *source.Cost != 0 {
		t.Fatal(source)
	}
	splitCall(t, s, item, "33333333-3333-4333-8333-333333333333", 1, 409)
}
func TestSplitAfterSaleCanReverseWithoutCreatingStock(t *testing.T) {
	s, item := historyItem(t)
	saleID := "11111111-1111-4111-8111-111111111111"
	if w := callItem(s, s.sales, "POST", "/", item.ID, `{"id":"`+saleID+`","quantity":1,"grossMinor":100,"currency":"USD"}`); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	item = itemValue(t, s, item.ID)
	splitCall(t, s, item, "22222222-2222-4222-8222-222222222222", 1, 201)
	r := featureRequest("POST", "/", []byte(`{"reason":"Returned"}`))
	r.SetPathValue("id", item.ID)
	r.SetPathValue("saleId", saleID)
	w := httptest.NewRecorder()
	s.reverseSale(w, r)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if itemValue(t, s, item.ID).Remaining != 2 {
		t.Fatal("reversal duplicated transferred stock")
	}
	s.db.Exec(`UPDATE items SET cost_minor=NULL WHERE id=?`, item.ID)
	item = itemValue(t, s, item.ID)
	ids := splitCall(t, s, item, "33333333-3333-4333-8333-333333333333", 1, 201)
	if itemValue(t, s, ids[0]).Cost != nil {
		t.Fatal("unknown cost became zero")
	}
}
func TestPurchaseReceiptsAndExtendedArchiveRoundTrip(t *testing.T) {
	s, item := historyItem(t)
	s.db.Exec(`UPDATE items SET cost_minor=NULL WHERE id=?`, item.ID)
	payload := map[string]any{"id": "11111111-1111-4111-8111-111111111111", "purchasedOn": "2026-10-27", "source": "Local shop", "notes": "Receipt retained", "currency": "USD", "totalMinor": 301, "itemIds": []string{item.ID}, "allocate": true}
	improvementCall(t, s, s.acquisitions, "POST", "/", payload, 201)
	improvementCall(t, s, s.acquisitions, "POST", "/", payload, 200)
	item = itemValue(t, s, item.ID)
	if *item.Cost != 301 {
		t.Fatal(item.Cost)
	}
	if w := callItem(s, s.itemTags, "PUT", "/", item.ID, `{"tags":["Imported foil"]}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	field := createTestField(t, s, "text", "Signature", nil)
	body, _ := json.Marshal(map[string]any{"values": map[string]any{field.ID: "Archive autograph"}})
	if w := callItem(s, s.itemCustomFields, "PUT", "/", item.ID, string(body)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	ids := splitCall(t, s, item, "22222222-2222-4222-8222-222222222222", 2, 201)
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	part, _ := writer.CreateFormFile("receipt", "receipt.pdf")
	original := []byte("%PDF-1.4\nprivate receipt\n%%EOF")
	part.Write(original)
	writer.Close()
	r := featureRequest("POST", "/", form.Bytes())
	r.Header.Set("Content-Type", writer.FormDataContentType())
	r.SetPathValue("id", payload["id"].(string))
	w := httptest.NewRecorder()
	s.uploadReceipt(w, r)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var receipt Receipt
	json.Unmarshal(w.Body.Bytes(), &receipt)
	w = callItem(s, s.receipt, "GET", "/", receipt.ID, "")
	if !bytes.Equal(original, w.Body.Bytes()) {
		t.Fatal("receipt bytes changed")
	}
	improvementCall(t, s, s.savedViews, "POST", "/", map[string]any{"name": "Cards", "filters": map[string]string{"collection": item.CollectionID, "missing": "photos"}}, 201)
	// A manual copy is reviewable, but split children in the same family are not.
	copyResponse := callItem(s, s.items, "POST", "/", "c", `{"title":"Card lot","kind":"Trading card","quantity":1}`)
	var copy Item
	json.Unmarshal(copyResponse.Body.Bytes(), &copy)
	improvementCall(t, s, s.intentionalCopies, "POST", "/", map[string]string{"firstId": ids[0], "secondId": copy.ID}, 204)
	archive := httptest.NewRecorder()
	s.archive(archive, featureRequest("GET", "/", nil))
	if archive.Code != 200 {
		t.Fatal(archive.Code, archive.Body.String())
	}
	archivePath := filepath.Join(t.TempDir(), "archive.zip")
	os.WriteFile(archivePath, archive.Body.Bytes(), 0600)
	restored := filepath.Join(t.TempDir(), "restored")
	if err := Restore(restored, archivePath); err != nil {
		t.Fatal(err)
	}
	target := featureServer(t)
	result, err := target.mergeArchive(context.Background(), restored, "u")
	if err != nil || result.Items != 4 {
		t.Fatal(result, err)
	}
	for table, want := range map[string]int{"acquisitions": 1, "acquisition_items": 3, "receipts": 1, "item_splits": 2, "duplicate_decisions": 1, "saved_views": 1, "item_tags": 3, "custom_fields": 1, "item_field_values": 3} {
		var count int
		if err := target.db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&count); err != nil || count != want {
			t.Fatal(table, count, err)
		}
	}
	w = improvementCall(t, target, target.inventory, "GET", "/?search=fulltext&q=imported+foil", nil, 200)
	var importedPage inventoryPage
	if err := json.Unmarshal(w.Body.Bytes(), &importedPage); err != nil || importedPage.Total != 3 {
		t.Fatal(w.Body.String(), err)
	}
	w = improvementCall(t, target, target.inventory, "GET", "/?search=fulltext&q=autograph", nil, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &importedPage); err != nil || importedPage.Total != 3 {
		t.Fatal(w.Body.String(), err)
	}
	var importedReceipt, importedChild, importedSource, viewFilters string
	target.db.QueryRow(`SELECT id FROM receipts`).Scan(&importedReceipt)
	w = callItem(target, target.receipt, "GET", "/", importedReceipt, "")
	if !bytes.Equal(w.Body.Bytes(), original) {
		t.Fatal("imported receipt changed")
	}
	target.db.QueryRow(`SELECT child_id,source_id FROM item_splits LIMIT 1`).Scan(&importedChild, &importedSource)
	if importedSource == item.ID || itemValue(t, target, importedChild).SourceItemID != importedSource {
		t.Fatal("split IDs not remapped")
	}
	target.db.QueryRow(`SELECT filters FROM saved_views`).Scan(&viewFilters)
	if strings.Contains(viewFilters, `"collection":"c"`) {
		t.Fatal("view collection not remapped")
	}
	var fk string
	rows, _ := target.db.Query(`PRAGMA foreign_key_check`)
	defer rows.Close()
	if rows.Next() {
		rows.Scan(&fk)
		t.Fatal("foreign key failure", fk)
	}
}
func TestDuplicateReviewOwnerScopeIntentionalAndUndo(t *testing.T) {
	s, item := historyItem(t)
	copy := callItem(s, s.items, "POST", "/", "c", `{"title":"card lot","kind":"Trading card","quantity":1}`)
	var other Item
	json.Unmarshal(copy.Body.Bytes(), &other)
	improvementCall(t, s, s.inventory, "GET", "/", nil, 200)
	w := improvementCall(t, s, s.duplicates, "GET", "/", nil, 200)
	if !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatal(w.Body.String())
	}
	decision := map[string]string{"firstId": item.ID, "secondId": other.ID}
	improvementCall(t, s, s.intentionalCopies, "POST", "/", decision, 204)
	w = improvementCall(t, s, s.duplicates, "GET", "/", nil, 200)
	if !strings.Contains(w.Body.String(), `"total":0`) {
		t.Fatal(w.Body.String())
	}
	w = improvementCall(t, s, s.duplicates, "GET", "/?reviewed=true", nil, 200)
	if !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatal(w.Body.String())
	}
	improvementCall(t, s, s.intentionalCopies, "DELETE", "/", decision, 204)
	improvementCall(t, s, s.intentionalCopies, "POST", "/", map[string]string{"firstId": item.ID, "secondId": "foreign"}, 404)
}

func TestPurchaseAllocationIsAtomicAndPrivate(t *testing.T) {
	s, item := historyItem(t)
	s.db.Exec(`UPDATE items SET cost_minor=NULL WHERE id=?`, item.ID)
	if _, err := s.db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('other','other','hash');INSERT INTO collections VALUES('foreign','other','Foreign','','2026-01-01');INSERT INTO items(id,collection_id,title,kind,quantity,remaining_quantity,created_at) VALUES('private-item','foreign','Private','Other',1,1,'2026-01-01');INSERT INTO acquisitions VALUES('private-purchase','other','2026-10-28','Private seller','','USD',0,'2026-10-28','');INSERT INTO receipts VALUES('private-receipt','private-purchase','aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa','private.pdf','application/pdf','2026-10-28')`); err != nil {
		t.Fatal(err)
	}
	input := map[string]any{"id": "11111111-1111-4111-8111-111111111111", "purchasedOn": "2026-10-28", "source": "Shop", "currency": "USD", "totalMinor": 100, "allocate": true, "itemIds": []string{item.ID, "private-item"}}
	improvementCall(t, s, s.acquisitions, "POST", "/", input, 409)
	if itemValue(t, s, item.ID).Cost != nil {
		t.Fatal("partial allocation committed")
	}
	var count int
	s.db.QueryRow(`SELECT count(*) FROM acquisitions WHERE owner_id='u'`).Scan(&count)
	if count != 0 {
		t.Fatal("failed purchase remained")
	}
	for _, record := range []struct {
		handler string
		id      string
	}{{"purchase", "private-purchase"}, {"receipt", "private-receipt"}, {"split", "private-item"}} {
		var w *httptest.ResponseRecorder
		switch record.handler {
		case "purchase":
			w = callItem(s, s.acquisition, "GET", "/", record.id, "")
		case "receipt":
			w = callItem(s, s.receipt, "GET", "/", record.id, "")
		case "split":
			w = callItem(s, s.splitLot, "POST", "/", record.id, `{}`)
		}
		if w.Code != 404 {
			t.Fatal(record, w.Code, w.Body.String())
		}
	}
	input["itemIds"] = []string{item.ID}
	input["currency"] = "CAD"
	improvementCall(t, s, s.acquisitions, "POST", "/", input, 409)
	input["currency"] = "USD"
	input["id"] = "////////////////////////////////////"
	improvementCall(t, s, s.acquisitions, "POST", "/", input, 400)
}
