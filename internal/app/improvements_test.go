package app

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func improvementCall(t *testing.T, s *Server, h http.HandlerFunc, method, path string, input any, want int) *httptest.ResponseRecorder {
	t.Helper()
	body, _ := json.Marshal(input)
	response := httptest.NewRecorder()
	h(response, featureRequest(method, path, body))
	if response.Code != want {
		t.Fatalf("%s %s: %d %s; want %d", method, path, response.Code, response.Body.String(), want)
	}
	return response
}
func itemValue(t *testing.T, s *Server, iid string) Item {
	t.Helper()
	var item Item
	response := callItem(s, s.item, "GET", "/api/items/"+iid, iid, "")
	if err := json.Unmarshal(response.Body.Bytes(), &item); err != nil || response.Code != 200 {
		t.Fatalf("item: %d %s %v", response.Code, response.Body.String(), err)
	}
	return item
}
func seedPhoto(t *testing.T, s *Server, iid, pid string) []byte {
	t.Helper()
	pixels := image.NewNRGBA(image.Rect(0, 0, 3, 2))
	pixels.Set(0, 0, color.NRGBA{R: 255, A: 255})
	pixels.Set(2, 1, color.NRGBA{B: 255, A: 255})
	var output bytes.Buffer
	if err := png.Encode(&output, pixels); err != nil {
		t.Fatal(err)
	}
	media := output.Bytes()
	h := hash(string(media))
	dir := filepath.Join(s.dataDir, "objects", h[:2], h[2:4])
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, h), media, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES(?,?,?,?,?,?)`, pid, iid, h, pid+".png", "image/png", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	return media
}
func TestPhotoManagementPreservesOriginalAndListingIntegrity(t *testing.T) {
	s, item := historyItem(t)
	original := seedPhoto(t, s, item.ID, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	seedPhoto(t, s, item.ID, "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")
	for _, input := range []string{`{"order":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}`, `{"order":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","foreign"]}`, `{"order":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"],"rotations":{"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa":45}}`} {
		r := callItem(s, s.arrangePhotos, "PUT", "/", item.ID, input)
		if r.Code != 400 {
			t.Fatalf("bad arrange: %d %s", r.Code, r.Body.String())
		}
	}
	r := callItem(s, s.arrangePhotos, "PUT", "/", item.ID, `{"order":["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"],"rotations":{"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb":90}}`)
	if r.Code != 204 {
		t.Fatal(r.Body.String())
	}
	saved := itemValue(t, s, item.ID)
	if len(saved.Photos) != 2 || saved.Photos[0].ID != "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" || saved.Photos[0].Rotation != 90 {
		t.Fatalf("ordered photos: %+v", saved.Photos)
	}
	view := callItem(s, s.photo, "GET", "/api/photos/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb?view=1", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "")
	rotated, err := png.Decode(bytes.NewReader(view.Body.Bytes()))
	if err != nil || rotated.Bounds().Dx() != 2 || rotated.Bounds().Dy() != 3 {
		t.Fatalf("rotated dimensions: %v", err)
	}
	pixel := color.NRGBAModel.Convert(rotated.At(1, 0)).(color.NRGBA)
	if pixel.R != 255 {
		t.Fatalf("rotation pixel: %+v", pixel)
	}
	raw := callItem(s, s.photo, "GET", "/api/photos/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb?download=1", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "")
	if !bytes.Equal(raw.Body.Bytes(), original) {
		t.Fatal("original changed")
	}
	draftListing := callItem(s, s.listing, "PUT", "/", item.ID, `{"title":"Lot","currency":"USD","state":"draft","photoIds":["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}`)
	if draftListing.Code != 200 {
		t.Fatal(draftListing.Body.String())
	}
	changed := callItem(s, s.arrangePhotos, "PUT", "/", item.ID, `{"order":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]}`)
	if changed.Code != 204 {
		t.Fatal(changed.Body.String())
	}
	var listingOrder string
	if err = s.db.QueryRow(`SELECT photo_ids_json FROM listings WHERE item_id=?`, item.ID).Scan(&listingOrder); err != nil || listingOrder != `["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]` {
		t.Fatalf("listing order: %s %v", listingOrder, err)
	}
	listing := callItem(s, s.listing, "PUT", "/", item.ID, `{"title":"Lot","currency":"USD","priceMinor":100,"state":"posted","channel":"shop","photoIds":["bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"]}`)
	if listing.Code != 200 {
		t.Fatal(listing.Body.String())
	}
	packet := callItem(s, s.listingPacket, "GET", "/", item.ID, "")
	reader, err := zip.NewReader(bytes.NewReader(packet.Body.Bytes()), int64(packet.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, file := range reader.File {
		if strings.HasSuffix(file.Name, ".png") {
			source, _ := file.Open()
			pixels, err := png.Decode(source)
			source.Close()
			if err != nil || pixels.Bounds().Dx() != 2 {
				t.Fatalf("packet rotation: %v", err)
			}
			found = true
		}
	}
	if !found {
		t.Fatal("packet photo absent")
	}
	remove := callItem(s, s.removePhoto, "DELETE", "/", "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "")
	if remove.Code != 204 {
		t.Fatal(remove.Body.String())
	}
	if itemValue(t, s, item.ID).ListingState != "ended" {
		t.Fatal("empty posted listing remained posted")
	}
	var ids string
	if err = s.db.QueryRow(`SELECT photo_ids_json FROM listings WHERE item_id=?`, item.ID).Scan(&ids); err != nil || ids != "[]" {
		t.Fatalf("listing dangling photo: %q %v", ids, err)
	}
	if _, err = s.db.Exec(`UPDATE collections SET owner_id='other' WHERE id='c'`); err == nil {
		t.Fatal("expected FK protection")
	}
	r = callItem(s, s.arrangePhotos, "PUT", "/", "missing", `{"order":[]}`)
	if r.Code != 404 {
		t.Fatal("missing item accessible")
	}
	callItem(s, s.item, "DELETE", "/", item.ID, "")
	remove = callItem(s, s.removePhoto, "DELETE", "/", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "")
	if remove.Code != 404 {
		t.Fatal("archived photo removable")
	}
}
func TestSaleReversalRestoresStockOnceAndSurvivesEdits(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`UPDATE items SET status='available' WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	body := `{"id":"11111111-1111-4111-8111-111111111111","quantity":3,"grossMinor":900,"currency":"USD"}`
	recorded := callItem(s, s.sales, "POST", "/", item.ID, body)
	if recorded.Code != 201 {
		t.Fatal(recorded.Body.String())
	}
	var sale Sale
	json.Unmarshal(recorded.Body.Bytes(), &sale)
	reverse := func(reason string) *httptest.ResponseRecorder {
		r := featureRequest("POST", "/", []byte(`{"reason":"`+reason+`"}`))
		r.SetPathValue("id", item.ID)
		r.SetPathValue("saleId", sale.ID)
		w := httptest.NewRecorder()
		s.reverseSale(w, r)
		return w
	}
	for i := 0; i < 2; i++ {
		response := reverse("Buyer canceled")
		if response.Code != 200 {
			t.Fatal(response.Body.String())
		}
	}
	restored := itemValue(t, s, item.ID)
	if restored.Remaining != 3 || restored.Status != "available" {
		t.Fatalf("reversal stock: %+v", restored)
	}
	if reverse("Different reason").Code != 409 {
		t.Fatal("reversal reason replaced")
	}
	retry := callItem(s, s.sales, "POST", "/", item.ID, body)
	if retry.Code != 200 || !strings.Contains(retry.Body.String(), "Buyer canceled") {
		t.Fatalf("retry: %d %s", retry.Code, retry.Body.String())
	}
	if itemValue(t, s, item.ID).Remaining != 3 {
		t.Fatal("sale retry consumed stock")
	}
	edit := callItem(s, s.item, "PUT", "/", item.ID, `{"title":"Corrected lot","kind":"Trading card","status":"available","quantity":2,"currency":"USD"}`)
	if edit.Code != 200 || itemValue(t, s, item.ID).Remaining != 2 {
		t.Fatalf("reversed units counted during edit: %d %s", edit.Code, edit.Body.String())
	}
}
func TestBulkUpdatesAreAtomicAndLocationsStayScoped(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('c2','u','Other','','2026-01-01');INSERT INTO locations VALUES('loc','c','Binder');INSERT INTO items(id,collection_id,title,kind,quantity,remaining_quantity,created_at) VALUES('i2','c2','Other card','Other',1,1,'2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID, "i2"}, "status": "reserved", "locationId": "loc"}, 400)
	if itemValue(t, s, item.ID).Status != "owned" {
		t.Fatal("failed batch partially changed stock")
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID, "missing"}, "status": "available"}, 404)
	if itemValue(t, s, item.ID).Status != "owned" {
		t.Fatal("missing row caused partial batch")
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID}, "status": "reserved", "locationId": "loc"}, 200)
	rename := callItem(s, s.editLocation, "PATCH", "/", "loc", `{"name":"Binder A / Page 3"}`)
	if rename.Code != 204 {
		t.Fatal(rename.Body.String())
	}
	if itemValue(t, s, item.ID).LocationID != "loc" {
		t.Fatal("rename severed assignment")
	}
	if callItem(s, s.editLocation, "DELETE", "/", "loc", "").Code != 409 {
		t.Fatal("used location deleted")
	}
	callItem(s, s.item, "DELETE", "/", item.ID, "")
	if callItem(s, s.editLocation, "DELETE", "/", "loc", "").Code != 409 {
		t.Fatal("archived assignment discarded")
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{"i2"}, "status": "reserved", "locationId": ""}, 200)
	response := improvementCall(t, s, s.inventory, "GET", "/api/inventory?location=none&sort=title", nil, 200)
	var page inventoryPage
	json.Unmarshal(response.Body.Bytes(), &page)
	if page.Total != 1 || page.Items[0].ID != "i2" {
		t.Fatal(response.Body.String())
	}
	improvementCall(t, s, s.inventory, "GET", "/api/inventory?sort=bad", nil, 400)
}
func TestTransferPreviewMappingDuplicatesRetryAndRoundTrip(t *testing.T) {
	s, item := historyItem(t)
	input := transferInput{RequestID: "transfer-test-request-id", CollectionID: "c", Format: "csv", Content: "Name,Count,Price,Box,Game,SKU\nNew card,2,1.25,Drawer,Yu-Gi-Oh!,\nCard lot,3,3.00,,,LOT-1\nNew card,2,1.25,Drawer,Yu-Gi-Oh!,\n", Mapping: map[string]string{"sku": "SKU", "title": "Name", "quantity": "Count", "askingPrice": "Price", "location": "Box", "detail:franchise": "Game"}, Duplicates: "skip"}
	var preview transferPreview
	response := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	json.Unmarshal(response.Body.Bytes(), &preview)
	if preview.Valid != 3 || preview.Duplicates != 2 {
		t.Fatalf("preview: %s", response.Body.String())
	}
	input.Digest = preview.Digest
	result := improvementCall(t, s, s.importItems, "POST", "/", input, 200)
	if !strings.Contains(result.Body.String(), `"imported":1`) {
		t.Fatal(result.Body.String())
	}
	retry := improvementCall(t, s, s.importItems, "POST", "/", input, 200)
	if retry.Body.String() != result.Body.String() {
		t.Fatal("import retry did not return receipt")
	}
	input.Duplicates = "allow"
	improvementCall(t, s, s.importItems, "POST", "/", input, 409)
	input.RequestID = "another-transfer-request"
	improvementCall(t, s, s.importItems, "POST", "/", input, 409)
	input.Digest = ""
	response = improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	json.Unmarshal(response.Body.Bytes(), &preview)
	input.Digest = preview.Digest
	result = improvementCall(t, s, s.importItems, "POST", "/", input, 200)
	retry = improvementCall(t, s, s.importItems, "POST", "/", input, 200)
	if result.Body.String() != retry.Body.String() {
		t.Fatal("allow copies retry changed receipt")
	}
	var count int
	s.db.QueryRow(`SELECT count(*) FROM items WHERE title='New card'`).Scan(&count)
	if count != 3 {
		t.Fatalf("retry created copies: %d", count)
	}
	if _, err := s.db.Exec(`UPDATE items SET title='=SUM(1,2)',sku='-PRIVATE',notes=? WHERE id=?`, "'literal", item.ID); err != nil {
		t.Fatal(err)
	}
	exported := improvementCall(t, s, s.exportItems, "GET", "/api/inventory/export?format=csv", nil, 200)
	parsed, err := parseTransfer(transferInput{Format: "csv", Content: exported.Body.String()})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, row := range parsed.Rows {
		if row.Item.SKU == "-PRIVATE" {
			found = true
			if row.Item.Title != "=SUM(1,2)" || row.Item.Notes != "'literal" || row.Error != "" {
				t.Fatalf("CSV text changed: %+v", row)
			}
		}
	}
	if !found {
		t.Fatal("CSV escaping altered SKU")
	}
	if !strings.Contains(exported.Body.String(), "'=SUM") {
		t.Fatal("formula not escaped")
	}
	exported = improvementCall(t, s, s.exportItems, "GET", "/api/inventory/export?format=json", nil, 200)
	parsed, err = parseTransfer(transferInput{Format: "json", Content: exported.Body.String()})
	if err != nil || len(parsed.Rows) != 5 {
		t.Fatalf("JSON roundtrip: %v %d", err, len(parsed.Rows))
	}
	invalid := transferInput{CollectionID: "c", Format: "csv", Content: "title,quantity,price\nBroken,-1,1.234\n"}
	response = improvementCall(t, s, s.previewItems, "POST", "/", invalid, 200)
	json.Unmarshal(response.Body.Bytes(), &preview)
	if preview.Invalid != 1 {
		t.Fatal(response.Body.String())
	}
	invalid.RequestID = "invalid-transfer-request"
	invalid.Digest = preview.Digest
	improvementCall(t, s, s.importItems, "POST", "/", invalid, 400)
	external, err := parseTransfer(transferInput{Format: "csv", Content: "title,sku\n'Literal,-External\n"})
	if err != nil || external.Rows[0].Item.Title != "'Literal" || external.Rows[0].Item.SKU != "-External" {
		t.Fatalf("external apostrophe altered: %+v %v", external, err)
	}
}
func TestArchiveCopiesPhotoEditsReversalsAndTemplates(t *testing.T) {
	source, item := historyItem(t)
	seedPhoto(t, source, item.ID, "photo")
	callItem(source, source.arrangePhotos, "PUT", "/", item.ID, `{"order":["photo"],"rotations":{"photo":270}}`)
	if _, err := source.db.Exec(`INSERT INTO locations VALUES('location','c','Binder')`); err != nil {
		t.Fatal(err)
	}
	improvementCall(t, source, source.templates, "POST", "/", map[string]any{"name": "Cards", "collectionId": "c", "draft": map[string]any{"title": "", "kind": "Trading card", "quantity": 1, "locationId": "location", "sku": "CLEAR-ME", "familyId": "CLEAR-ME"}}, 200)
	saleID := "22222222-2222-4222-8222-222222222222"
	sale := callItem(source, source.sales, "POST", "/", item.ID, `{"id":"`+saleID+`","quantity":1,"grossMinor":100,"currency":"USD"}`)
	if sale.Code != 201 {
		t.Fatal(sale.Body.String())
	}
	r := featureRequest("POST", "/", []byte(`{"reason":"Canceled"}`))
	r.SetPathValue("id", item.ID)
	r.SetPathValue("saleId", saleID)
	w := httptest.NewRecorder()
	source.reverseSale(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	archive := httptest.NewRecorder()
	source.archive(archive, featureRequest("GET", "/", nil))
	if archive.Code != 200 {
		t.Fatal(archive.Body.String())
	}
	target := featureServer(t)
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, _ := form.CreateFormFile("archive", "archive.zip")
	_, _ = io.Copy(part, bytes.NewReader(archive.Body.Bytes()))
	form.Close()
	r = featureRequest("POST", "/", body.Bytes())
	r.Header.Set("Content-Type", form.FormDataContentType())
	w = httptest.NewRecorder()
	target.importArchive(w, r)
	if w.Code != 200 {
		t.Fatal(w.Body.String())
	}
	var cid, iid string
	var remaining, rotation int
	if err := target.db.QueryRow(`SELECT id,collection_id,remaining_quantity FROM items`).Scan(&iid, &cid, &remaining); err != nil || remaining != 3 {
		t.Fatalf("copied stock %d %v", remaining, err)
	}
	if err := target.db.QueryRow(`SELECT rotation FROM photos`).Scan(&rotation); err != nil || rotation != 270 {
		t.Fatalf("copied rotation %d %v", rotation, err)
	}
	response := improvementCall(t, target, target.templates, "GET", "/api/templates?collection="+cid, nil, 200)
	var templates []Template
	json.Unmarshal(response.Body.Bytes(), &templates)
	if len(templates) != 1 || templates[0].Draft.SKU != "" || templates[0].Draft.FamilyID != "" || templates[0].Draft.LocationID == "location" || templates[0].Draft.LocationID == "" {
		t.Fatal(response.Body.String())
	}
	response = callItem(target, target.sales, "GET", "/", iid, "")
	var copied salesPage
	if err := json.Unmarshal(response.Body.Bytes(), &copied); err != nil {
		t.Fatal(err)
	}
	if copied.Total != 1 || len(copied.Sales) != 1 || copied.Sales[0].ReversalReason != "Canceled" || copied.Sales[0].ReversedAt == "" {
		t.Fatal(response.Body.String())
	}
}
func TestMigrationFivePreservesLegacyPhotoOrder(t *testing.T) {
	s, item := historyItem(t)
	seedPhoto(t, s, item.ID, "a")
	seedPhoto(t, s, item.ID, "b")
	if _, err := s.db.Exec(`DROP INDEX photos_order;ALTER TABLE photos DROP COLUMN rotation;ALTER TABLE photos DROP COLUMN sort_order;DROP TABLE sale_reversals;ALTER TABLE sales DROP COLUMN prior_status;DROP TABLE templates;DROP TABLE item_imports;DROP INDEX events_item_time;PRAGMA user_version=4`); err != nil {
		t.Fatal(err)
	}
	if err := migrate(s.db); err != nil {
		t.Fatal(err)
	}
	if err := migrate(s.db); err != nil {
		t.Fatal(err)
	}
	saved := itemValue(t, s, item.ID)
	if len(saved.Photos) != 2 || saved.Photos[0].ID != "b" || saved.Photos[0].Rotation != 0 {
		t.Fatalf("migration photo order: %+v", saved.Photos)
	}
}

func TestNewToolsEnforceOwnerScopeAndStableSorting(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('other','other','hash');INSERT INTO collections VALUES('foreign','other','Foreign','','2026-01-01');INSERT INTO locations VALUES('foreign-loc','foreign','Private');INSERT INTO items(id,collection_id,title,kind,quantity,remaining_quantity,created_at) VALUES('foreign-item','foreign','Private card','Other',1,1,'2026-01-01');INSERT INTO sales(id,item_id,quantity,gross_minor,currency,sold_at,created_at) VALUES('foreign-sale','foreign-item',1,100,'USD','2026-01-01','2026-01-01');INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES('foreign-photo','foreign-item','hash','Private.png','image/png','2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		handler          http.HandlerFunc
		method, id, body string
	}{{s.editCollection, "PATCH", "foreign", `{"name":"Change"}`}, {s.editLocation, "PATCH", "foreign-loc", `{"name":"Change"}`}, {s.arrangePhotos, "PUT", "foreign-item", `{"order":["foreign-photo"]}`}, {s.removePhoto, "DELETE", "foreign-photo", ""}, {s.reverseSale, "POST", "foreign-item", `{"reason":"Change"}`}} {
		response := callItem(s, test.handler, test.method, "/", test.id, test.body)
		if response.Code != 404 {
			t.Fatalf("foreign %s: %d %s", test.id, response.Code, response.Body.String())
		}
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID, "foreign-item"}, "status": "available"}, 404)
	if itemValue(t, s, item.ID).Status != "owned" {
		t.Fatal("foreign batch partially committed")
	}
	input := transferInput{CollectionID: "foreign", Format: "csv", Content: "title\nNew\n"}
	improvementCall(t, s, s.previewItems, "POST", "/", input, 400)
	improvementCall(t, s, s.templates, "POST", "/", map[string]any{"collectionId": "foreign", "name": "Private", "draft": map[string]any{"title": "Name", "kind": "Other", "quantity": 1}}, 400)
	locations := improvementCall(t, s, s.allLocations, "GET", "/", nil, 200)
	if strings.Contains(locations.Body.String(), "Private") {
		t.Fatal("foreign locations leaked")
	}
	export := improvementCall(t, s, s.exportItems, "GET", "/api/inventory/export?format=json", nil, 200)
	if strings.Contains(export.Body.String(), "Private card") {
		t.Fatal("foreign export leaked")
	}
	if _, err := s.db.Exec(`UPDATE items SET title='Zulu',details_json='{"set":"Base","cardNumber":"10"}',asking_price_minor=200 WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO items(id,collection_id,title,kind,quantity,remaining_quantity,created_at,details_json,asking_price_minor) VALUES('alpha','c','Alpha','Other',1,1,'2026-01-01','{"set":"Base","cardNumber":"2"}',100),('beta','c','Beta','Other',1,1,'2026-01-01','{"set":"Base","cardNumber":"20"}',NULL)`); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		sort string
		want []string
	}{{"title", []string{"alpha", "beta", item.ID}}, {"set", []string{"alpha", item.ID, "beta"}}, {"price_asc", []string{"alpha", item.ID, "beta"}}, {"price_desc", []string{item.ID, "alpha", "beta"}}} {
		response := improvementCall(t, s, s.inventory, "GET", "/api/inventory?sort="+test.sort, nil, 200)
		var page inventoryPage
		json.Unmarshal(response.Body.Bytes(), &page)
		if len(page.Items) != len(test.want) {
			t.Fatal(response.Body.String())
		}
		for index, id := range test.want {
			if page.Items[index].ID != id {
				t.Fatalf("%s order: %+v", test.sort, page.Items)
			}
		}
	}
	// A preview becomes stale if stock identity changes before the commit.
	if _, err := s.db.Exec(`UPDATE items SET sku='ALPHA' WHERE id='alpha'`); err != nil {
		t.Fatal(err)
	}
	input = transferInput{RequestID: "stale-preview-request", CollectionID: "c", Format: "csv", Content: "title,kind,sku\nAlpha,Other,ALPHA\n", Duplicates: "skip"}
	response := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	var preview transferPreview
	json.Unmarshal(response.Body.Bytes(), &preview)
	input.Digest = preview.Digest
	if _, err := s.db.Exec(`UPDATE items SET sku='CHANGED' WHERE id='alpha'`); err != nil {
		t.Fatal(err)
	}
	improvementCall(t, s, s.importItems, "POST", "/", input, 409)
}

func TestRemovingEmptyLocationClearsTemplateDefault(t *testing.T) {
	s, _ := historyItem(t)
	if _, err := s.db.Exec(`INSERT INTO locations VALUES('empty','c','Empty')`); err != nil {
		t.Fatal(err)
	}
	improvementCall(t, s, s.templates, "POST", "/", map[string]any{"collectionId": "c", "name": "Default", "draft": map[string]any{"title": "", "kind": "Other", "quantity": 1, "locationId": "empty"}}, 200)
	response := callItem(s, s.editLocation, "DELETE", "/", "empty", "")
	if response.Code != 204 {
		t.Fatal(response.Body.String())
	}
	response = improvementCall(t, s, s.templates, "GET", "/api/templates?collection=c", nil, 200)
	var templates []Template
	json.Unmarshal(response.Body.Bytes(), &templates)
	if len(templates) != 1 || templates[0].Draft.LocationID != "" {
		t.Fatal(response.Body.String())
	}
}
