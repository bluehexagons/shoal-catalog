package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite"
)

func TestArchiveRestoreRoundTrip(t *testing.T) {
	source := t.TempDir()
	if err := os.MkdirAll(filepath.Join(source, "objects"), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(source, "cardhoard.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	_, err = db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('u','owner','hash'); INSERT INTO sessions VALUES('token','u','2099-01-01T00:00:00Z'); INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z'); INSERT INTO items(id,collection_id,title,kind,created_at) VALUES('i','c','First card','Trading card','2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	media := []byte("original photo bytes")
	digest := sha256.Sum256(media)
	hashValue := hex.EncodeToString(digest[:])
	objectDir := filepath.Join(source, "objects", hashValue[:2], hashValue[2:4])
	if err = os.MkdirAll(objectDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(objectDir, hashValue), media, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO photos VALUES('p','i',?,'front.jpg','image/jpeg','2026-01-01T00:00:00Z')`, hashValue); err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	(&Server{db: db, dataDir: source}).archive(recorder, httptest.NewRequest("GET", "/api/archive", nil))
	if recorder.Code != 200 {
		t.Fatalf("archive status %d: %s", recorder.Code, recorder.Body.String())
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	reader, err := zip.NewReader(bytes.NewReader(recorder.Body.Bytes()), int64(recorder.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var manifest archiveManifest
	files := map[string]*zip.File{}
	for _, f := range reader.File {
		files[f.Name] = f
	}
	f := files["manifest.json"]
	if f == nil {
		t.Fatal("missing manifest")
	}
	rc, err := f.Open()
	if err != nil {
		t.Fatal(err)
	}
	if err = json.NewDecoder(rc).Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	rc.Close()
	if len(manifest.Entries) != 3 {
		t.Fatalf("expected database, media, and README; got %d", len(manifest.Entries))
	}
	target := filepath.Join(t.TempDir(), "data")
	if err = os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(target, "prior"), []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	archivePath := filepath.Join(t.TempDir(), "archive.zip")
	if err = os.WriteFile(archivePath, recorder.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err = Restore(target, archivePath); err != nil {
		t.Fatal(err)
	}
	restored, err := sql.Open("sqlite", filepath.Join(target, "cardhoard.sqlite3"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var count int
	if err = restored.QueryRow(`SELECT count(*) FROM sessions`).Scan(&count); err != nil || count != 0 {
		t.Fatalf("sessions: %d, %v", count, err)
	}
	if err = restored.QueryRow(`SELECT count(*) FROM items`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("items: %d, %v", count, err)
	}
	content, err := os.ReadFile(filepath.Join(target, "objects", hashValue[:2], hashValue[2:4], hashValue))
	if err != nil || !bytes.Equal(content, media) {
		t.Fatalf("media: %v", err)
	}
	backups, err := filepath.Glob(target + ".before-restore-*")
	if err != nil || len(backups) != 1 {
		t.Fatalf("backup: %v %v", backups, err)
	}
	if _, err = os.Stat(filepath.Join(backups[0], "prior")); err != nil {
		t.Fatal("prior state missing from rollback directory")
	}
	damaged := filepath.Join(t.TempDir(), "damaged.zip")
	raw := recorder.Body.Bytes()
	if err = os.WriteFile(damaged, raw[:len(raw)-20], 0600); err != nil {
		t.Fatal(err)
	}
	if err = Restore(target, damaged); err == nil {
		t.Fatal("damaged archive accepted")
	}
	if _, err = os.Stat(filepath.Join(target, "cardhoard.sqlite3")); err != nil {
		t.Fatal("active data changed after invalid restore")
	}
}
