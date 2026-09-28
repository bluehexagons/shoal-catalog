package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite"
)

const maxImportUpload = 1 << 30
const maxImportExpanded = 4 << 30

type ImportResult struct {
	Collections int `json:"collections"`
	Items       int `json:"items"`
	Photos      int `json:"photos"`
}

func (s *Server) importArchive(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxImportUpload+(1<<20))
	reader, err := r.MultipartReader()
	if err != nil {
		fail(w, 400, "choose a Shoal Catalog archive")
		return
	}
	part, err := reader.NextPart()
	if err != nil || part.FormName() != "archive" || part.FileName() == "" {
		fail(w, 400, "choose a Shoal Catalog archive")
		return
	}
	defer part.Close()
	upload, err := os.CreateTemp(s.dataDir, ".archive-import-*.zip")
	if err != nil {
		fail(w, 500, "archive upload unavailable")
		return
	}
	defer os.Remove(upload.Name())
	size, err := io.Copy(upload, io.LimitReader(part, maxImportUpload+1))
	if closeErr := upload.Close(); err == nil {
		err = closeErr
	}
	if err != nil || size > maxImportUpload {
		fail(w, 413, "archive exceeds the 1 GB upload limit")
		return
	}
	archive, err := zip.OpenReader(upload.Name())
	if err != nil {
		fail(w, 400, "archive is invalid or incompatible")
		return
	}
	var expanded uint64
	for _, entry := range archive.File {
		if entry.UncompressedSize64 > maxImportExpanded-expanded {
			err = errors.New("archive expands beyond the import limit")
			break
		}
		expanded += entry.UncompressedSize64
	}
	archive.Close()
	if err != nil {
		fail(w, 413, "archive exceeds the 4 GB expanded size limit")
		return
	}
	work, err := os.MkdirTemp(s.dataDir, ".archive-import-work-*")
	if err != nil {
		fail(w, 500, "archive import unavailable")
		return
	}
	defer os.RemoveAll(work)
	loaded := filepath.Join(work, "loaded")
	if err = os.Mkdir(loaded, 0700); err != nil {
		fail(w, 500, "archive import unavailable")
		return
	}
	if err = Restore(loaded, upload.Name()); err != nil {
		fail(w, 400, "archive is invalid or incompatible")
		return
	}
	result, err := s.mergeArchive(r.Context(), loaded, s.userID(r))
	if err != nil {
		log.Printf("archive import: %v", err)
		fail(w, 500, "archive import failed")
		return
	}
	jsonOut(w, 200, result)
}

func (s *Server) mergeArchive(ctx context.Context, loaded, ownerID string) (ImportResult, error) {
	source, err := sql.Open("sqlite", filepath.Join(loaded, "cardhoard.sqlite3"))
	if err != nil {
		return ImportResult{}, err
	}
	defer source.Close()
	if err = migrate(source); err != nil {
		return ImportResult{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ImportResult{}, err
	}
	defer tx.Rollback()
	result := ImportResult{}
	collections := map[string]string{}
	rows, err := source.QueryContext(ctx, `SELECT id,name,description,created_at FROM collections ORDER BY created_at,id`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var oldID, name, description, created string
		if err = rows.Scan(&oldID, &name, &description, &created); err != nil {
			break
		}
		newID := id()
		_, err = tx.ExecContext(ctx, `INSERT INTO collections(id,owner_id,name,description,created_at) VALUES(?,?,?,?,?)`, newID, ownerID, name, description, created)
		if err != nil {
			break
		}
		collections[oldID] = newID
		result.Collections++
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	locations := map[string]string{}
	rows, err = source.QueryContext(ctx, `SELECT id,collection_id,name FROM locations`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var oldID, collectionID, name string
		if err = rows.Scan(&oldID, &collectionID, &name); err != nil {
			break
		}
		newCollection, ok := collections[collectionID]
		if !ok {
			err = errors.New("archive location has no collection")
			break
		}
		newID := id()
		_, err = tx.ExecContext(ctx, `INSERT INTO locations(id,collection_id,name) VALUES(?,?,?)`, newID, newCollection, name)
		if err != nil {
			break
		}
		locations[oldID] = newID
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	items := map[string]string{}
	rows, err = source.QueryContext(ctx, `SELECT id,collection_id,title,kind,condition,status,location_id,notes,quantity,created_at,archived_at,details_json FROM items`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var oldID, collectionID, title, kind, condition, status, notes, created, details string
		var location, archived sql.NullString
		var quantity int
		if err = rows.Scan(&oldID, &collectionID, &title, &kind, &condition, &status, &location, &notes, &quantity, &created, &archived, &details); err != nil {
			break
		}
		newCollection, ok := collections[collectionID]
		if !ok {
			err = errors.New("archive item has no collection")
			break
		}
		var newLocation any
		if location.Valid {
			mapped, exists := locations[location.String]
			if !exists {
				err = errors.New("archive item has no location")
				break
			}
			newLocation = mapped
		}
		newID := id()
		_, err = tx.ExecContext(ctx, `INSERT INTO items(id,collection_id,title,kind,condition,status,location_id,notes,quantity,created_at,archived_at,details_json) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`, newID, newCollection, title, kind, condition, status, newLocation, notes, quantity, created, archived, details)
		if err != nil {
			break
		}
		items[oldID] = newID
		result.Items++
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	copied := map[string]bool{}
	rows, err = source.QueryContext(ctx, `SELECT item_id,object_hash,name,mime,created_at FROM photos`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var itemID, hashValue, name, kind, created string
		if err = rows.Scan(&itemID, &hashValue, &name, &kind, &created); err != nil {
			break
		}
		newItem, ok := items[itemID]
		if !ok || len(hashValue) != 64 {
			err = errors.New("archive photo has no item or invalid media")
			break
		}
		if !copied[hashValue] {
			if err = copyArchiveObject(loaded, s.dataDir, hashValue); err != nil {
				break
			}
			copied[hashValue] = true
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES(?,?,?,?,?,?)`, id(), newItem, hashValue, name, kind, created)
		if err != nil {
			break
		}
		result.Photos++
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	rows, err = source.QueryContext(ctx, `SELECT item_id,type,detail,created_at FROM events`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var itemID, eventType, detail, created string
		if err = rows.Scan(&itemID, &eventType, &detail, &created); err != nil {
			break
		}
		newItem, ok := items[itemID]
		if !ok {
			err = errors.New("archive event has no item")
			break
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO events(id,item_id,type,detail,created_at) VALUES(?,?,?,?,?)`, id(), newItem, eventType, detail, created)
		if err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func copyArchiveObject(sourceRoot, targetRoot, hashValue string) error {
	path := filepath.Join("objects", hashValue[:2], hashValue[2:4], hashValue)
	from := filepath.Join(sourceRoot, path)
	to := filepath.Join(targetRoot, path)
	if info, err := os.Lstat(to); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("unsafe existing photo object: %s", hashValue)
		}
		file, err := os.Open(to)
		if err != nil {
			return err
		}
		digest := sha256.New()
		_, err = io.Copy(digest, file)
		file.Close()
		if err != nil || hex.EncodeToString(digest.Sum(nil)) != hashValue {
			return fmt.Errorf("existing photo object has a checksum mismatch: %s", hashValue)
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(to), 0700); err != nil {
		return err
	}
	input, err := os.Open(from)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.CreateTemp(filepath.Dir(to), ".archive-object-*")
	if err != nil {
		return err
	}
	defer os.Remove(output.Name())
	if _, err = io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	if err = output.Sync(); err != nil {
		output.Close()
		return err
	}
	if err = output.Close(); err != nil {
		return err
	}
	return os.Rename(output.Name(), to)
}
