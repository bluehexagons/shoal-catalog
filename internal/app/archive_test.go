package app

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func auditArchive(t *testing.T, withPhoto bool) []byte {
	t.Helper()
	s := featureServer(t)
	if withPhoto {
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
		if _, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
			INSERT INTO items(id,collection_id,title,kind,created_at) VALUES('i','c','Card','Trading card','2026-01-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		if _, err := s.db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES('p','i',?,'front.jpg','image/jpeg','2026-01-01T00:00:00Z')`, h); err != nil {
			t.Fatal(err)
		}
	}
	response := httptest.NewRecorder()
	s.archive(response, httptest.NewRequest("GET", "/api/archive", nil))
	if response.Code != 200 {
		t.Fatalf("archive: %d %s", response.Code, response.Body.String())
	}
	return response.Body.Bytes()
}

func TestRestoreRetainsPriorDataWhenRollbackRenameFails(t *testing.T) {
	target := filepath.Join(t.TempDir(), "data")
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "prior"), []byte("original data"), 0600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "archive.zip")
	if err := os.WriteFile(archive, auditArchive(t, false), 0600); err != nil {
		t.Fatal(err)
	}
	var retained string
	sentinel := errors.New("rollback rename failed")
	err := restore(target, archive, func(stage, backup string) error {
		retained = stage
		// The new directory must remain locked until the handoff finishes.
		if lock, lockErr := acquireDataLock(target); lockErr == nil {
			releaseDataLock(lock)
			t.Fatal("restored directory was unlocked during handoff")
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) || !strings.Contains(err.Error(), retained) || retained == "" {
		t.Fatalf("rollback error lacks recovery path: %v", err)
	}
	if content, err := os.ReadFile(filepath.Join(retained, "prior")); err != nil || string(content) != "original data" {
		t.Fatalf("prior data was deleted after failed rename: %q %v", content, err)
	}
	if _, err := os.Stat(filepath.Join(target, "cardhoard.sqlite3")); err != nil {
		t.Fatalf("restored database missing: %v", err)
	}
	lock, err := acquireDataLock(target)
	if err != nil {
		t.Fatalf("restored directory remains locked after handoff: %v", err)
	}
	releaseDataLock(lock)
}

func TestRestoreRejectsObjectContentThatDoesNotMatchItsAddress(t *testing.T) {
	raw := auditArchive(t, true)
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	replacement := []byte("different photo bytes")
	digest := sha256.Sum256(replacement)
	var modified bytes.Buffer
	writer := zip.NewWriter(&modified)
	for _, file := range reader.File {
		source, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(source)
		source.Close()
		if err != nil {
			t.Fatal(err)
		}
		if validObjectName(file.Name) {
			data = replacement
		} else if file.Name == "manifest.json" {
			var manifest archiveManifest
			if err := json.Unmarshal(data, &manifest); err != nil {
				t.Fatal(err)
			}
			for i := range manifest.Entries {
				if validObjectName(manifest.Entries[i].Path) {
					manifest.Entries[i].SHA256 = hex.EncodeToString(digest[:])
					manifest.Entries[i].Size = int64(len(replacement))
				}
			}
			data, err = json.Marshal(manifest)
			if err != nil {
				t.Fatal(err)
			}
		}
		entry, err := writer.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "prior"), []byte("original data"), 0600); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "modified.zip")
	if err := os.WriteFile(archive, modified.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Restore(target, archive); err == nil {
		t.Fatal("accepted a photo whose content differs from its object hash")
	}
	if _, err := os.Stat(filepath.Join(target, "prior")); err != nil {
		t.Fatalf("active data changed after rejected restore: %v", err)
	}
}

func TestArchiveRestoreRoundTrip(t *testing.T) {
	source := filepath.Join(t.TempDir(), "data ?#%'")
	if err := os.MkdirAll(filepath.Join(source, "objects"), 0700); err != nil {
		t.Fatal(err)
	}
	db, err := openRuntimeDatabase(source)
	if err != nil {
		t.Fatal(err)
	}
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
	if _, err = db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES('p','i',?,'front.jpg','image/jpeg','2026-01-01T00:00:00Z')`, hashValue); err != nil {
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
	target := filepath.Join(t.TempDir(), "restored ?#%'")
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
	restored, err := openSQLiteFile(filepath.Join(target, "cardhoard.sqlite3"), "mode=ro")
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

func TestRestoreRejectsTrailingManifestData(t *testing.T) {
	raw := auditArchive(t, false)
	reader, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(t.TempDir(), "archive.zip")
	output, err := os.Create(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer output.Close()
	writer := zip.NewWriter(output)
	for _, file := range reader.File {
		if file.Name != "manifest.json" {
			if err := writer.Copy(file); err != nil {
				t.Fatal(err)
			}
			continue
		}
		body, err := fs.ReadFile(reader, file.Name)
		if err != nil {
			t.Fatal(err)
		}
		entry, err := writer.Create(file.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write(append(body, []byte("\n{}")...)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := output.Close(); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "data")
	err = Restore(target, archive)
	if err == nil || !strings.Contains(err.Error(), "invalid archive manifest") {
		t.Fatalf("restore should reject extra manifest data: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "cardhoard.sqlite3")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("restore replaced the active database: %v", err)
	}
}

func TestArchiveWithFiveThousandObjectsRestores(t *testing.T) {
	s, item := historyItem(t)
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for index := 0; index < 5000; index++ {
		media := []byte(fmt.Sprintf("original-photo-%d", index))
		h := hash(string(media))
		dir := filepath.Join(s.dataDir, "objects", h[:2], h[2:4])
		if err = os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(filepath.Join(dir, h), media, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES(?,?,?,?,?,?)`, fmt.Sprintf("photo-%d", index), item.ID, h, "front.jpg", "image/jpeg", item.CreatedAt); err != nil {
			t.Fatal(err)
		}
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	s.archive(response, featureRequest("GET", "/api/archive", nil))
	if response.Code != 200 {
		t.Fatal(response.Body.String())
	}
	reader, err := zip.NewReader(bytes.NewReader(response.Body.Bytes()), int64(response.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range reader.File {
		if file.Name == "manifest.json" && file.UncompressedSize64 <= 1<<20 {
			t.Fatal("fixture did not exceed old manifest limit")
		}
	}
	archive := filepath.Join(t.TempDir(), "many-photos.zip")
	if err = os.WriteFile(archive, response.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "restored")
	if err = Restore(target, archive); err != nil {
		t.Fatal(err)
	}
	db, err := openSQLiteFile(filepath.Join(target, "cardhoard.sqlite3"), "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var count int
	if err = db.QueryRow(`SELECT count(*) FROM photos`).Scan(&count); err != nil || count != 5000 {
		t.Fatalf("restored photos: %d %v", count, err)
	}
}
