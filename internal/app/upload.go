package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const maxPhotoBatchBytes = 100 << 20
const maxItemPhotos = 1000

func (s *Server) upload(w http.ResponseWriter, r *http.Request) {
	iid := r.PathValue("id")
	_, ok := s.ownedListingItem(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxPhotoBatchBytes+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
		status := 400
		var sizeError *http.MaxBytesError
		if errors.As(err, &sizeError) {
			status = 413
		}
		fail(w, status, "choose up to 20 JPEG/PNG photos (10 MB each, 100 MB total)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	files := r.MultipartForm.File["photos"]
	batch := len(files) > 0
	if !batch {
		files = r.MultipartForm.File["photo"]
	}
	if len(files) < 1 || len(files) > 20 {
		fail(w, 400, "choose between 1 and 20 photos")
		return
	}
	var total int64
	for _, header := range files {
		if header.Size > maxUpload {
			fail(w, 413, "photo is too large (10 MB maximum)")
			return
		}
		if header.Size > maxPhotoBatchBytes-total {
			fail(w, 413, "photo batch is too large (100 MB maximum)")
			return
		}
		total += header.Size
	}
	type attachment struct {
		photo      Photo
		hash, kind string
	}
	attachments := []attachment{}
	for _, header := range files {
		file, e := header.Open()
		if e != nil {
			fail(w, 400, "could not read photo")
			return
		}
		data, e := io.ReadAll(io.LimitReader(file, maxUpload+1))
		file.Close()
		if e != nil || len(data) > maxUpload {
			fail(w, 413, "photo is too large (10 MB maximum)")
			return
		}
		kind := http.DetectContentType(data)
		if kind != "image/jpeg" && kind != "image/png" {
			fail(w, 415, "JPEG or PNG required")
			return
		}
		cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || cfg.Width < 1 || cfg.Height < 1 || int64(cfg.Width)*int64(cfg.Height) > 50000000 {
			fail(w, 400, "invalid image")
			return
		}
		if _, _, e = image.Decode(bytes.NewReader(data)); e != nil {
			fail(w, 400, "invalid image")
			return
		}
		digest := sha256.Sum256(data)
		hexHash := hex.EncodeToString(digest[:])
		dir := filepath.Join(s.dataDir, "objects", hexHash[:2], hexHash[2:4])
		if e = os.MkdirAll(dir, 0700); e != nil {
			fail(w, 500, "storage unavailable")
			return
		}
		target := filepath.Join(dir, hexHash)
		if _, e = os.Stat(target); e != nil && !errors.Is(e, os.ErrNotExist) {
			fail(w, 500, "storage unavailable")
			return
		} else if errors.Is(e, os.ErrNotExist) {
			tmp, e := os.CreateTemp(dir, ".upload-*")
			if e != nil {
				fail(w, 500, "storage unavailable")
				return
			}
			defer os.Remove(tmp.Name())
			if _, e = tmp.Write(data); e == nil {
				e = tmp.Sync()
			}
			if closeErr := tmp.Close(); e == nil {
				e = closeErr
			}
			if e == nil {
				e = os.Rename(tmp.Name(), target)
			}
			if e == nil {
				folder, openErr := os.Open(dir)
				if openErr == nil {
					e = folder.Sync()
					folder.Close()
				} else {
					e = openErr
				}
			}
			if e != nil {
				fail(w, 500, "could not store photo")
				return
			}
		}

		name := filepath.Base(header.Filename)
		if len(name) > 200 {
			name = name[:200]
		}
		p := Photo{ID: id(), Name: name}
		p.URL = photoURL(p.ID, 0)
		p.ThumbnailURL = thumbnailURL(p.ID, 0)
		attachments = append(attachments, attachment{p, hexHash, kind})
	}
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	var available int
	if e = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM items WHERE id=? AND archived_at IS NULL`, iid).Scan(&available); e != nil || available != 1 {
		fail(w, 409, "item is no longer available")
		return
	}
	var count int
	if e = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM photos WHERE item_id=?`, iid).Scan(&count); e != nil {
		fail(w, 500, "database error")
		return
	}
	if count+len(attachments) > maxItemPhotos {
		fail(w, 409, "an item can have at most 1000 photos")
		return
	}
	photos := []Photo{}
	for _, a := range attachments {
		_, e = tx.ExecContext(r.Context(), `INSERT INTO photos(id,item_id,object_hash,name,mime,created_at,sort_order) SELECT ?,?,?,?,?,?,COALESCE(MAX(sort_order),-1)+1 FROM photos WHERE item_id=?`, a.photo.ID, iid, a.hash, a.photo.Name, a.kind, time.Now().UTC().Format(time.RFC3339), iid)
		if e == nil {
			e = insertEvent(r.Context(), tx, iid, "photo added", a.photo.Name)
		}
		if e != nil {
			fail(w, 500, "could not attach photos")
			return
		}
		photos = append(photos, a.photo)
	}
	if e = tx.Commit(); e != nil {
		fail(w, 500, "could not attach photos")
		return
	}
	if batch {
		jsonOut(w, 201, map[string]any{"photos": photos})
	} else {
		jsonOut(w, 201, photos[0])
	}
}
