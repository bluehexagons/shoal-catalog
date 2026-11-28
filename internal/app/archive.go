package app

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type archiveEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
}
type archiveManifest struct {
	Format    string         `json:"format"`
	CreatedAt string         `json:"createdAt"`
	Entries   []archiveEntry `json:"entries"`
}

func (s *Server) archive(w http.ResponseWriter, r *http.Request) {
	dir, err := os.MkdirTemp(s.dataDir, ".archive-*")
	if err != nil {
		fail(w, 500, "archive unavailable")
		return
	}
	defer os.RemoveAll(dir)
	dbPath := filepath.Join(dir, "database.sqlite")
	snapshotURI, err := sqliteFileURI(dbPath)
	if err != nil {
		fail(w, 500, "archive unavailable")
		return
	}
	if _, err = s.db.ExecContext(r.Context(), "VACUUM INTO ?", snapshotURI.String()); err != nil {
		log.Printf("archive snapshot: %v", err)
		fail(w, 500, "archive unavailable")
		return
	}
	snapshot, err := openSQLiteFile(dbPath, "mode=rw")
	if err != nil {
		fail(w, 500, "archive unavailable")
		return
	}
	if _, err = snapshot.ExecContext(r.Context(), `DELETE FROM sessions; PRAGMA journal_mode=DELETE; VACUUM;`); err != nil {
		snapshot.Close()
		log.Printf("archive scrub: %v", err)
		fail(w, 500, "archive unavailable")
		return
	}
	rows, err := snapshot.QueryContext(r.Context(), `SELECT object_hash FROM photos UNION SELECT object_hash FROM receipts`)
	if err != nil {
		snapshot.Close()
		fail(w, 500, "archive unavailable")
		return
	}
	hashes := []string{}
	for rows.Next() {
		var h string
		if err = rows.Scan(&h); err != nil {
			break
		}
		if len(h) != 64 {
			err = fmt.Errorf("invalid object hash")
			break
		}
		hashes = append(hashes, h)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	snapshot.Close()
	if err != nil {
		log.Printf("archive inventory: %v", err)
		fail(w, 500, "archive unavailable")
		return
	}
	zipPath := filepath.Join(dir, "download.zip")
	output, err := os.Create(zipPath)
	if err != nil {
		fail(w, 500, "archive unavailable")
		return
	}
	writer := zip.NewWriter(output)
	manifest := archiveManifest{Format: "cardhoard-archive-v1", CreatedAt: time.Now().UTC().Format(time.RFC3339), Entries: []archiveEntry{}}
	var total uint64
	add := func(name, path string, expectedHash string) error {
		// Reserve entries for README.txt and manifest.json so successful downloads restore.
		if len(manifest.Entries) >= maxArchiveEntries-2 {
			return fmt.Errorf("too many archive entries")
		}
		source, e := os.Open(path)
		if e != nil {
			return e
		}
		defer source.Close()
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		entry, e := writer.CreateHeader(header)
		if e != nil {
			return e
		}
		digest := sha256.New()
		size, e := io.Copy(io.MultiWriter(entry, digest), source)
		if e != nil {
			return e
		}
		if uint64(size) > maxArchiveBytes-total {
			return fmt.Errorf("archive exceeds size limit")
		}
		total += uint64(size)
		actual := hex.EncodeToString(digest.Sum(nil))
		if expectedHash != "" && actual != expectedHash {
			return fmt.Errorf("object checksum mismatch: %s", name)
		}
		manifest.Entries = append(manifest.Entries, archiveEntry{Path: name, SHA256: actual, Size: size})
		return nil
	}
	err = add("database.sqlite", dbPath, "")
	for _, h := range hashes {
		if err != nil {
			break
		}
		name := "objects/" + h[:2] + "/" + h[2:4] + "/" + h
		err = add(name, filepath.Join(s.dataDir, filepath.FromSlash(name)), h)
	}
	if err == nil {
		entry, e := writer.Create("README.txt")
		if e != nil {
			err = e
		} else {
			body := []byte(fmt.Sprintf("Shoal Catalog archive v1\nCreated: %s\n\nKeep this archive private: it contains account password hashes.\nTo restore, stop Shoal Catalog and run:\n  DATA_DIR=/absolute/path/to/data shoal-catalog restore /path/to/archive.zip\nThe previous data directory is retained beside the restored directory.\n", manifest.CreatedAt))
			_, err = entry.Write(body)
			if err == nil {
				total += uint64(len(body))
				digest := sha256.Sum256(body)
				manifest.Entries = append(manifest.Entries, archiveEntry{Path: "README.txt", SHA256: hex.EncodeToString(digest[:]), Size: int64(len(body))})
			}
		}
	}
	if err == nil {
		body, e := json.MarshalIndent(manifest, "", "  ")
		if e != nil {
			err = e
		} else if len(body) > maxManifestBytes || total > maxArchiveBytes || uint64(len(body)) > maxArchiveBytes-total {
			err = fmt.Errorf("archive exceeds size limit")
		} else {
			entry, e := writer.Create("manifest.json")
			if e != nil {
				err = e
			} else {
				_, err = entry.Write(body)
			}
		}
	}
	if closeErr := writer.Close(); err == nil {
		err = closeErr
	}
	if closeErr := output.Sync(); err == nil {
		err = closeErr
	}
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		log.Printf("archive creation: %v", err)
		fail(w, 500, "archive unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="shoal-archive.zip"`)
	http.ServeFile(w, r, zipPath)
}
