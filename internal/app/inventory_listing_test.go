package app

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestImageOrientationVariants(t *testing.T) {
	source := image.NewRGBA(image.Rect(0, 0, 2, 3))
	value := uint8(1)
	for y := 0; y < 3; y++ {
		for x := 0; x < 2; x++ {
			source.Set(x, y, color.RGBA{R: value, A: 255})
			value++
		}
	}
	for _, example := range []struct {
		orientation, width, height int
		first                      uint8
	}{
		{1, 2, 3, 1}, {2, 2, 3, 2}, {3, 2, 3, 6}, {4, 2, 3, 5},
		{5, 3, 2, 1}, {6, 3, 2, 5}, {7, 3, 2, 6}, {8, 3, 2, 2},
	} {
		result := orientImage(source, example.orientation)
		red, _, _, _ := result.At(0, 0).RGBA()
		if result.Bounds().Dx() != example.width || result.Bounds().Dy() != example.height || uint8(red>>8) != example.first {
			t.Fatalf("orientation %d: bounds=%v first=%d", example.orientation, result.Bounds(), red>>8)
		}
	}
}

func TestInventoryFiltersAndPagination(t *testing.T) {
	s := featureServer(t)
	_, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
		INSERT INTO users(id,username,password_hash) VALUES('other','other','hash');
		INSERT INTO collections VALUES('foreign','other','Private','','2026-01-01T00:00:00Z');
		INSERT INTO items(id,collection_id,title,kind,status,created_at,sku,asking_price_minor) VALUES
		('a','c','Charizard','Trading card','available','2026-01-03T00:00:00Z','CARD-1',2500),
		('b','c','Blastoise','Trading card','available','2026-01-02T00:00:00Z','CARD-2',1900),
		('c','c','N64 game','Video game','sold','2026-01-01T00:00:00Z','GAME-1',1500),
		('d','foreign','Private card','Trading card','available','2026-01-04T00:00:00Z','SECRET',1000)`)
	if err != nil {
		t.Fatal(err)
	}
	page := httptest.NewRecorder()
	s.inventory(page, featureRequest("GET", "/api/inventory?status=available&limit=1&offset=1", nil))
	var result inventoryPage
	if err = json.Unmarshal(page.Body.Bytes(), &result); err != nil || page.Code != 200 || result.Total != 2 || len(result.Items) != 1 || result.Items[0].SKU != "CARD-2" || *result.Items[0].AskingPrice != 1900 {
		t.Fatalf("inventory pagination: %d %s %v", page.Code, page.Body.String(), err)
	}
	search := httptest.NewRecorder()
	s.inventory(search, featureRequest("GET", "/api/inventory?q=GAME-1", nil))
	if err = json.Unmarshal(search.Body.Bytes(), &result); err != nil || result.Total != 1 || result.Items[0].Title != "N64 game" {
		t.Fatalf("SKU search: %d %s %v", search.Code, search.Body.String(), err)
	}
	invalid := httptest.NewRecorder()
	s.inventory(invalid, featureRequest("GET", "/api/inventory?limit=200", nil))
	if invalid.Code != 400 {
		t.Fatalf("invalid limit: %d", invalid.Code)
	}
	foreign := httptest.NewRecorder()
	r := featureRequest("GET", "/api/items/d/listing", nil)
	r.SetPathValue("id", "d")
	s.listing(foreign, r)
	if foreign.Code != 404 {
		t.Fatalf("foreign listing visible: %d", foreign.Code)
	}
}

func TestInventoryPageRemainsConsistentDuringUpdates(t *testing.T) {
	s := featureServer(t)
	s.db.SetMaxOpenConns(1)
	_, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
		INSERT INTO items(id,collection_id,title,kind,created_at) VALUES
		('a','c','Card A','Trading card','2026-01-01T00:00:00Z'),
		('b','c','Card B','Trading card','2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	writer := make(chan error, 1)
	go func() {
		for ctx.Err() == nil {
			_, err := s.db.ExecContext(ctx, `UPDATE items SET archived_at=
				CASE WHEN archived_at IS NULL THEN '2026-01-02T00:00:00Z' ELSE NULL END WHERE id='b'`)
			if err != nil && ctx.Err() == nil {
				writer <- err
				return
			}
		}
		writer <- nil
	}()
	defer func() {
		cancel()
		if err := <-writer; err != nil {
			t.Error(err)
		}
	}()
	for range 100 {
		w := httptest.NewRecorder()
		s.inventory(w, featureRequest("GET", "/api/inventory?limit=1&offset=1", nil))
		var page inventoryPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || w.Code != 200 {
			t.Fatalf("inventory page: %d %s %v", w.Code, w.Body.String(), err)
		}
		if (page.Total != 1 && page.Total != 2) || len(page.Items) != page.Total-1 {
			t.Fatalf("page disagrees with its count: total %d, items %d", page.Total, len(page.Items))
		}
	}
}

func TestOlderItemUpdatePreservesInventoryFields(t *testing.T) {
	s := featureServer(t)
	_, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
		INSERT INTO items(id,collection_id,title,kind,created_at,sku,asking_price_minor,cost_minor,currency) VALUES('i','c','Card','Trading card','2026-01-01T00:00:00Z','SKU-1',2500,1200,'CAD')`)
	if err != nil {
		t.Fatal(err)
	}
	update := httptest.NewRecorder()
	r := featureRequest("PUT", "/api/items/i", []byte(`{"title":"Updated card","kind":"Trading card","status":"available","quantity":1}`))
	r.SetPathValue("id", "i")
	s.item(update, r)
	if update.Code != 200 {
		t.Fatalf("update: %d %s", update.Code, update.Body.String())
	}
	var sku, currency string
	var asking, cost int64
	if err = s.db.QueryRow(`SELECT sku,asking_price_minor,cost_minor,currency FROM items WHERE id='i'`).Scan(&sku, &asking, &cost, &currency); err != nil || sku != "SKU-1" || asking != 2500 || cost != 1200 || currency != "CAD" {
		t.Fatalf("inventory fields changed: %s %d %d %s %v", sku, asking, cost, currency, err)
	}
}

func TestListingPacketOmitsPrivateFieldsAndOriginalMetadata(t *testing.T) {
	s := featureServer(t)
	_, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
		INSERT INTO items(id,collection_id,title,kind,notes,created_at,sku,cost_minor,asking_price_minor) VALUES('i','c','Charizard','Trading card','private provenance','2026-01-01T00:00:00Z','PRIVATE-SKU',500,1500)`)
	if err != nil {
		t.Fatal(err)
	}
	photoID := "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	pixels := image.NewRGBA(image.Rect(0, 0, 2, 3))
	pixels.Set(0, 0, color.RGBA{R: 255, A: 255})
	var original bytes.Buffer
	if err = jpeg.Encode(&original, pixels, nil); err != nil {
		t.Fatal(err)
	}
	encoded := append([]byte(nil), original.Bytes()...)
	exif := []byte("Exif\x00\x00II\x2a\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x06\x00\x00\x00\x00\x00\x00\x00")
	segment := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(segment[2:], uint16(len(exif)+2))
	original.Reset()
	original.Write(encoded[:2])
	original.Write(segment)
	original.Write(exif)
	original.Write(encoded[2:])
	original.WriteString("GPS-PRIVATE-METADATA")
	digest := sha256.Sum256(original.Bytes())
	hashValue := hex.EncodeToString(digest[:])
	dir := filepath.Join(s.dataDir, "objects", hashValue[:2], hashValue[2:4])
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, hashValue), original.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES(?,?,?,?,?,?)`, photoID, "i", hashValue, "camera.jpg", "image/jpeg", "2026-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	invalid := httptest.NewRecorder()
	r := featureRequest("PUT", "/api/items/i/listing", []byte(`{"title":"Charizard","state":"ready","currency":"USD","priceMinor":1500,"photoIds":[]}`))
	r.SetPathValue("id", "i")
	s.listing(invalid, r)
	if invalid.Code != 400 {
		t.Fatalf("ready without photo: %d %s", invalid.Code, invalid.Body.String())
	}
	saved := httptest.NewRecorder()
	body := []byte(`{"title":"Charizard Base Set","description":"Near Mint card","priceMinor":1500,"currency":"USD","channel":"Local shop","state":"posted","photoIds":["` + photoID + `"]}`)
	r = featureRequest("PUT", "/api/items/i/listing", body)
	r.SetPathValue("id", "i")
	s.listing(saved, r)
	if saved.Code != 200 {
		t.Fatalf("save listing: %d %s", saved.Code, saved.Body.String())
	}
	var status string
	if err = s.db.QueryRow(`SELECT status FROM items WHERE id='i'`).Scan(&status); err != nil || status != "available" {
		t.Fatalf("posted item status: %s %v", status, err)
	}
	packet := httptest.NewRecorder()
	r = featureRequest("GET", "/api/items/i/listing.zip", nil)
	r.SetPathValue("id", "i")
	s.listingPacket(packet, r)
	if packet.Code != 200 {
		t.Fatalf("packet: %d %s", packet.Code, packet.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(packet.Body.Bytes()), int64(packet.Body.Len()))
	if err != nil || len(archive.File) != 2 {
		t.Fatalf("packet entries: %v %v", archive, err)
	}
	listingText, err := archive.File[0].Open()
	if err != nil {
		t.Fatal(err)
	}
	text, err := io.ReadAll(listingText)
	listingText.Close()
	if err != nil || !bytes.Contains(text, []byte("USD 15.00")) || bytes.Contains(text, []byte("PRIVATE")) || bytes.Contains(text, []byte("private provenance")) {
		t.Fatalf("packet text contains private data or lacks price: %s %v", text, err)
	}
	photo, err := archive.File[1].Open()
	if err != nil {
		t.Fatal(err)
	}
	exported, err := io.ReadAll(photo)
	photo.Close()
	if err != nil || bytes.Contains(exported, []byte("GPS-PRIVATE-METADATA")) || archive.File[1].Name != "photos/01.jpg" {
		t.Fatalf("packet image retains metadata: %s %v", archive.File[1].Name, err)
	}
	transformed, err := jpeg.Decode(bytes.NewReader(exported))
	if err != nil {
		t.Fatalf("packet image is invalid: %v", err)
	}
	if transformed.Bounds().Dx() != 3 || transformed.Bounds().Dy() != 2 {
		t.Fatalf("EXIF orientation was not applied: %v", transformed.Bounds())
	}
	update := httptest.NewRecorder()
	r = featureRequest("PUT", "/api/items/i", []byte(`{"title":"Charizard","kind":"Trading card","status":"sold","quantity":1,"sku":"PRIVATE-SKU","currency":"USD"}`))
	r.SetPathValue("id", "i")
	s.item(update, r)
	if update.Code != 200 {
		t.Fatalf("sell item: %d %s", update.Code, update.Body.String())
	}
	if err = s.db.QueryRow(`SELECT state FROM listings WHERE item_id='i'`).Scan(&status); err != nil || status != "ended" {
		t.Fatalf("listing not ended after sale: %s %v", status, err)
	}
	reopen := httptest.NewRecorder()
	r = featureRequest("PUT", "/api/items/i/listing", []byte(`{"title":"Charizard","priceMinor":1500,"currency":"USD","state":"ready","photoIds":["`+photoID+`"]}`))
	r.SetPathValue("id", "i")
	s.listing(reopen, r)
	if reopen.Code != 400 {
		t.Fatalf("sold item was made ready for listing: %d %s", reopen.Code, reopen.Body.String())
	}
}
