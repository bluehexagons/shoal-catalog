package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testSession = "test-session-token"

func TestMigrateLegacyRecords(t *testing.T) {
	db, err := openSQLiteFile(filepath.Join(t.TempDir(), "legacy.sqlite3"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE users (id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL);
		CREATE TABLE items (id TEXT PRIMARY KEY, collection_id TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL, condition TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'owned', location_id TEXT, notes TEXT NOT NULL DEFAULT '', quantity INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, archived_at TEXT);
		INSERT INTO users VALUES('u','owner','hash');
		INSERT INTO items(id,collection_id,title,kind,created_at) VALUES('i','c','Legacy card','Trading card','2026-01-01T00:00:00Z');
		PRAGMA user_version=1`)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	var theme, details, currency string
	if err = db.QueryRow(`SELECT theme FROM users WHERE id='u'`).Scan(&theme); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT details_json FROM items WHERE id='i'`).Scan(&details); err != nil {
		t.Fatal(err)
	}
	if err = db.QueryRow(`SELECT currency FROM items WHERE id='i'`).Scan(&currency); err != nil {
		t.Fatal(err)
	}
	var version int
	if err = db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		t.Fatal(err)
	}
	if theme != "auto" || details != "{}" || currency != "USD" || version != schemaVersion {
		t.Fatalf("legacy defaults: theme=%q details=%q currency=%q version=%d", theme, details, currency, version)
	}
}

func TestMigrateVersionTwoRecords(t *testing.T) {
	db, err := openSQLiteFile(filepath.Join(t.TempDir(), "version-two.sqlite3"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	_, err = db.Exec(`CREATE TABLE users (id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL, theme TEXT NOT NULL DEFAULT 'auto');
		CREATE TABLE items (id TEXT PRIMARY KEY, collection_id TEXT NOT NULL, title TEXT NOT NULL, kind TEXT NOT NULL, condition TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'owned', location_id TEXT, notes TEXT NOT NULL DEFAULT '', quantity INTEGER NOT NULL DEFAULT 1, created_at TEXT NOT NULL, archived_at TEXT, details_json TEXT NOT NULL DEFAULT '{}');
		INSERT INTO items(id,collection_id,title,kind,created_at) VALUES('i','c','Version two card','Trading card','2026-01-01T00:00:00Z');
		PRAGMA user_version=2`)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	var currency string
	if err = db.QueryRow(`SELECT currency FROM items WHERE id='i'`).Scan(&currency); err != nil || currency != "USD" {
		t.Fatalf("migration currency: %s %v", currency, err)
	}
}

func featureServer(t *testing.T) *Server {
	t.Helper()
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "objects"), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := openSQLiteFile(filepath.Join(dir, "cardhoard.sqlite3"), "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('u','owner',?)`, passwordHash("old-password-123")); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO sessions VALUES(?,?,?)`, hash(testSession), "u", "2099-01-01T00:00:00Z"); err != nil {
		t.Fatal(err)
	}
	return &Server{db: db, dataDir: dir}
}

func featureRequest(method, path string, body []byte) *http.Request {
	r := httptest.NewRequest(method, path, bytes.NewReader(body))
	r.AddCookie(&http.Cookie{Name: "shoal_session", Value: testSession})
	if body != nil {
		r.Header.Set("Content-Type", "application/json")
	}
	return r
}

func TestAccountPreferencesAndPasswordChange(t *testing.T) {
	s := featureServer(t)
	get := httptest.NewRecorder()
	s.account(get, featureRequest("GET", "/api/account", nil))
	if get.Code != 200 || !strings.Contains(get.Body.String(), `"theme":"auto"`) {
		t.Fatalf("account: %d %s", get.Code, get.Body.String())
	}
	change := httptest.NewRecorder()
	s.account(change, featureRequest("PATCH", "/api/account", []byte(`{"theme":"dark"}`)))
	if change.Code != 200 || !strings.Contains(change.Body.String(), `"theme":"dark"`) {
		t.Fatalf("theme update: %d %s", change.Code, change.Body.String())
	}
	bad := httptest.NewRecorder()
	s.account(bad, featureRequest("PATCH", "/api/account", []byte(`{"username":"new-owner","currentPassword":"wrong"}`)))
	if bad.Code != 403 {
		t.Fatalf("wrong password status: %d", bad.Code)
	}
	short := httptest.NewRecorder()
	s.account(short, featureRequest("PATCH", "/api/account", []byte(`{"currentPassword":"old-password-123","newPassword":"tidepool"}`)))
	if short.Code != 400 {
		t.Fatalf("short password status: %d", short.Code)
	}
	if _, err := s.db.Exec(`INSERT INTO sessions VALUES('other','u','2099-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	changed := httptest.NewRecorder()
	s.account(changed, featureRequest("PATCH", "/api/account", []byte(`{"username":"new-owner","currentPassword":"old-password-123","newPassword":"new-password-456"}`)))
	if changed.Code != 200 {
		t.Fatalf("account update: %d %s", changed.Code, changed.Body.String())
	}
	var username, stored string
	if err := s.db.QueryRow(`SELECT username,password_hash FROM users WHERE id='u'`).Scan(&username, &stored); err != nil {
		t.Fatal(err)
	}
	if username != "new-owner" || !verifyPassword(stored, "new-password-456") {
		t.Fatal("account update did not persist")
	}
	var sessions int
	if err := s.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&sessions); err != nil || sessions != 1 {
		t.Fatalf("other sessions were not revoked: %d %v", sessions, err)
	}
}

func TestItemDetailsAreSavedAndSearchable(t *testing.T) {
	s := featureServer(t)
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Games','','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"title":"Mario Kart 64","kind":"Video game","status":"owned","quantity":1,"details":{"platform":"Nintendo 64","region":"NTSC-U","completeness":"Complete in box"}}`)
	create := httptest.NewRecorder()
	r := featureRequest("POST", "/api/collections/c/items", body)
	r.Header.Set("Content-Type", "application/json")
	r.SetPathValue("id", "c")
	s.items(create, r)
	if create.Code != 201 {
		t.Fatalf("create item: %d %s", create.Code, create.Body.String())
	}
	var created Item
	if err := json.Unmarshal(create.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.Details["platform"] != "Nintendo 64" {
		t.Fatal("item details missing from response")
	}
	search := httptest.NewRecorder()
	r = featureRequest("GET", "/api/collections/c/items?q=Nintendo", nil)
	r.SetPathValue("id", "c")
	s.items(search, r)
	var found []Item
	if err := json.Unmarshal(search.Body.Bytes(), &found); err != nil || len(found) != 1 {
		t.Fatalf("details search: %d %s %v", search.Code, search.Body.String(), err)
	}
}

func TestPhotoDownloadsUseAttachmentNames(t *testing.T) {
	s := featureServer(t)
	media := []byte("test photo bytes")
	digest := sha256.Sum256(media)
	hashValue := hex.EncodeToString(digest[:])
	dir := filepath.Join(s.dataDir, "objects", hashValue[:2], hashValue[2:4])
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, hashValue), media, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z'); INSERT INTO items(id,collection_id,title,kind,created_at) VALUES('i','c','Blue-Eyes','Trading card','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES('p','i',?,'front.png','image/png','2026-01-01T00:00:00Z')`, hashValue); err != nil {
		t.Fatal(err)
	}
	photo := httptest.NewRecorder()
	r := featureRequest("GET", "/api/photos/p?download=1", nil)
	r.SetPathValue("id", "p")
	s.photo(photo, r)
	if photo.Code != 200 || !strings.Contains(photo.Header().Get("Content-Disposition"), "attachment") || !bytes.Equal(photo.Body.Bytes(), media) {
		t.Fatalf("photo download: %d %s", photo.Code, photo.Header().Get("Content-Disposition"))
	}
	bundle := httptest.NewRecorder()
	r = featureRequest("GET", "/api/items/i/photos.zip", nil)
	r.SetPathValue("id", "i")
	s.downloadItemPhotos(bundle, r)
	if bundle.Code != 200 {
		t.Fatalf("ZIP download: %d %s", bundle.Code, bundle.Body.String())
	}
	archive, err := zip.NewReader(bytes.NewReader(bundle.Body.Bytes()), int64(bundle.Body.Len()))
	if err != nil || len(archive.File) != 1 || archive.File[0].Name != "01-front.png" {
		t.Fatalf("ZIP contents: %v %v", archive, err)
	}
}

func TestArchiveImportAddsRecordsWithoutReplacingAccount(t *testing.T) {
	source := featureServer(t)
	media := []byte("source photo")
	digest := sha256.Sum256(media)
	hashValue := hex.EncodeToString(digest[:])
	dir := filepath.Join(source.dataDir, "objects", hashValue[:2], hashValue[2:4])
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, hashValue), media, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z'); INSERT INTO items(id,collection_id,title,kind,quantity,remaining_quantity,created_at,details_json,sku,asking_price_minor,cost_minor) VALUES('i','c','Dark Magician','Trading card',2,1,'2026-01-01T00:00:00Z','{"game":"Yu-Gi-Oh!"}','YGO-1',1200,500)`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES('p','i',?,'front.png','image/png','2026-01-01T00:00:00Z')`, hashValue); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec(`INSERT INTO listings VALUES('l','i','Dark Magician','Card listing',1200,'USD','shop','ready','["p"]','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec(`INSERT INTO sales(id,item_id,quantity,gross_minor,fees_minor,shipping_minor,cost_basis_minor,currency,channel,sold_at,notes,created_at) VALUES('sale','i',1,1200,100,50,250,'USD','shop','2026-01-02T00:00:00Z','','2026-01-02T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec(`UPDATE items SET family_id='i' WHERE id='i'; INSERT INTO items(id,collection_id,family_id,title,kind,condition,remaining_quantity,created_at,details_json) VALUES('copy','c','i','Dark Magician variant','Trading card','Played',1,'2026-01-03T00:00:00Z','{"edition":"Unlimited"}')`); err != nil {
		t.Fatal(err)
	}
	if _, err := source.db.Exec(`INSERT INTO locations VALUES('from','c','Binder'),('to','c','Box'); UPDATE items SET location_id='to',archived_at='2026-01-04T00:00:00Z' WHERE id='i'; INSERT INTO events VALUES('move','i','moved','from -> to','2026-01-03T00:00:00Z'); INSERT INTO events VALUES('archive','i','archived','','2026-01-04T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	download := httptest.NewRecorder()
	source.archive(download, featureRequest("GET", "/api/archive", nil))
	if download.Code != 200 {
		t.Fatalf("archive download: %d %s", download.Code, download.Body.String())
	}
	target := featureServer(t)
	if _, err := target.db.Exec(`INSERT INTO collections VALUES('existing','u','Existing','','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("archive", "shoal-archive.zip")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(download.Body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	request := featureRequest("POST", "/api/archive/import", body.Bytes())
	request.Header.Set("Content-Type", form.FormDataContentType())
	imported := httptest.NewRecorder()
	target.importArchive(imported, request)
	if imported.Code != 200 || !strings.Contains(imported.Body.String(), `"collections":1`) {
		t.Fatalf("archive import: %d %s", imported.Code, imported.Body.String())
	}
	var count int
	if err = target.db.QueryRow(`SELECT count(*) FROM collections WHERE owner_id='u'`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("collections replaced: %d %v", count, err)
	}
	if err = target.db.QueryRow(`SELECT count(*) FROM items WHERE title='Dark Magician' AND details_json LIKE '%Yu-Gi-Oh%'`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("item details missing: %d %v", count, err)
	}
	var remaining int
	if err = target.db.QueryRow(`SELECT remaining_quantity FROM items WHERE title='Dark Magician'`).Scan(&remaining); err != nil || remaining != 1 {
		t.Fatalf("remaining quantity missing: %d %v", remaining, err)
	}
	if err = target.db.QueryRow(`SELECT count(*) FROM sales WHERE item_id=(SELECT id FROM items WHERE title='Dark Magician') AND gross_minor=1200`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("sale missing: %d %v", count, err)
	}
	if err = target.db.QueryRow(`SELECT count(DISTINCT family_id) FROM items WHERE title IN ('Dark Magician','Dark Magician variant')`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("related copy link missing: %d %v", count, err)
	}
	var sku string
	var asking, cost int64
	if err = target.db.QueryRow(`SELECT sku,asking_price_minor,cost_minor FROM items WHERE title='Dark Magician'`).Scan(&sku, &asking, &cost); err != nil || sku != "YGO-1" || asking != 1200 || cost != 500 {
		t.Fatalf("inventory fields missing after import: %s %d %d %v", sku, asking, cost, err)
	}
	if err = target.db.QueryRow(`SELECT count(*) FROM photos`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("photo missing: %d %v", count, err)
	}
	var selected string
	if err = target.db.QueryRow(`SELECT photo_ids_json FROM listings`).Scan(&selected); err != nil {
		t.Fatal(err)
	}
	var newPhotoID string
	if err = target.db.QueryRow(`SELECT id FROM photos`).Scan(&newPhotoID); err != nil || selected != `["`+newPhotoID+`"]` {
		t.Fatalf("listing photo mapping: selected=%s photo=%s %v", selected, newPhotoID, err)
	}
	var detail, fromID, toID, archivedAt string
	if err = target.db.QueryRow(`SELECT e.detail,a.id,b.id,i.archived_at FROM events e JOIN items i ON i.id=e.item_id JOIN locations a ON a.collection_id=i.collection_id AND a.name='Binder' JOIN locations b ON b.collection_id=i.collection_id AND b.name='Box' WHERE e.type='moved'`).Scan(&detail, &fromID, &toID, &archivedAt); err != nil || detail != fromID+" -> "+toID || archivedAt != "2026-01-04T00:00:00Z" {
		t.Fatalf("import lost archive/history references: %q %q %v", detail, archivedAt, err)
	}
}
