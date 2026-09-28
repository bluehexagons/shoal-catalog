package app

import (
	"archive/zip"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func safeDownloadName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
	name = strings.Map(func(char rune) rune {
		if char < 32 || char == 127 || char == '/' || char == '\\' {
			return '_'
		}
		return char
	}, name)
	name = strings.Trim(name, ". ")
	if name == "" {
		return "photo"
	}
	return name
}

func (s *Server) downloadItemPhotos(w http.ResponseWriter, r *http.Request) {
	iid := r.PathValue("id")
	var collectionID, title string
	if err := s.db.QueryRowContext(r.Context(), `SELECT collection_id,title FROM items WHERE id=? AND archived_at IS NULL`, iid).Scan(&collectionID, &title); err != nil || !s.owns(r, collectionID) {
		fail(w, 404, "item not found")
		return
	}
	type photoFile struct{ name, path string }
	photos := []photoFile{}
	rows, err := s.db.QueryContext(r.Context(), `SELECT name,object_hash FROM photos WHERE item_id=? ORDER BY created_at,id`, iid)
	if err != nil {
		fail(w, 500, "photos unavailable")
		return
	}
	for rows.Next() {
		var name, hashValue string
		if err = rows.Scan(&name, &hashValue); err != nil || len(hashValue) != 64 {
			break
		}
		photos = append(photos, photoFile{safeDownloadName(name), filepath.Join(s.dataDir, "objects", hashValue[:2], hashValue[2:4], hashValue)})
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "photos unavailable")
		return
	}
	if len(photos) == 0 {
		fail(w, 404, "item has no photos")
		return
	}
	output, err := os.CreateTemp(s.dataDir, ".photo-download-*.zip")
	if err != nil {
		fail(w, 500, "photo download unavailable")
		return
	}
	defer os.Remove(output.Name())
	writer := zip.NewWriter(output)
	for index, photo := range photos {
		var source *os.File
		source, err = os.Open(photo.path)
		if err != nil {
			break
		}
		var entry io.Writer
		entry, err = writer.Create(fmt.Sprintf("%02d-%s", index+1, photo.name))
		if err == nil {
			_, err = io.Copy(entry, source)
		}
		source.Close()
		if err != nil {
			break
		}
	}
	if closeErr := writer.Close(); err == nil {
		err = closeErr
	}
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		fail(w, 500, "photo download unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeDownloadName(title) + "-photos.zip"}))
	http.ServeFile(w, r, output.Name())
}
