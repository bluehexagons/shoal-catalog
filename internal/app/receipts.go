package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

type Receipt struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	MIME string `json:"mime"`
}

func (s *Server) uploadReceipt(w http.ResponseWriter, r *http.Request) {
	aid := r.PathValue("id")
	var n int
	if s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM acquisitions WHERE id=? AND owner_id=?`, aid, s.userID(r)).Scan(&n) != nil || n != 1 {
		fail(w, 404, "purchase not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		if r.MultipartForm != nil {
			r.MultipartForm.RemoveAll()
		}
		fail(w, 400, "receipt required (10 MB maximum)")
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, header, err := r.FormFile("receipt")
	if err != nil {
		fail(w, 400, "receipt required")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxUpload+1))
	if err != nil || len(data) > maxUpload {
		fail(w, 413, "receipt too large")
		return
	}
	kind := http.DetectContentType(data)
	if kind != "application/pdf" && kind != "image/jpeg" && kind != "image/png" {
		fail(w, 415, "choose a PDF, JPEG or PNG receipt")
		return
	}
	if kind != "application/pdf" {
		cfg, _, e := image.DecodeConfig(bytes.NewReader(data))
		if e != nil || int64(cfg.Width)*int64(cfg.Height) > 50000000 {
			fail(w, 400, "invalid receipt image")
			return
		}
		if _, _, e = image.Decode(bytes.NewReader(data)); e != nil {
			fail(w, 400, "invalid receipt image")
			return
		}
	}
	h, err := s.storeObject(data)
	if err != nil {
		fail(w, 500, "receipt storage unavailable")
		return
	}
	name := safeDownloadName(filepath.Base(header.Filename))
	if len(name) > 200 {
		name = name[:200]
	}
	receipt := Receipt{ID: id(), Name: name, MIME: kind}
	if _, err = s.db.ExecContext(r.Context(), `INSERT INTO receipts VALUES(?,?,?,?,?,?)`, receipt.ID, aid, h, name, kind, time.Now().UTC().Format(time.RFC3339)); err != nil {
		fail(w, 500, "could not attach receipt")
		return
	}
	jsonOut(w, 201, receipt)
}
func (s *Server) storeObject(data []byte) (string, error) {
	digest := sha256.Sum256(data)
	h := hex.EncodeToString(digest[:])
	dir := filepath.Join(s.dataDir, "objects", h[:2], h[2:4])
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(dir, ".object-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp.Name())
	if _, err = tmp.Write(data); err == nil {
		err = tmp.Sync()
	}
	if e := tmp.Close(); err == nil {
		err = e
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(dir, h))
	}
	if err == nil {
		var d *os.File
		d, err = os.Open(dir)
		if err == nil {
			err = d.Sync()
			d.Close()
		}
	}
	return h, err
}
func (s *Server) receipt(w http.ResponseWriter, r *http.Request) {
	var h, name, kind string
	if s.db.QueryRowContext(r.Context(), `SELECT object_hash,name,mime FROM receipts WHERE id=? AND acquisition_id IN (SELECT id FROM acquisitions WHERE owner_id=?)`, r.PathValue("id"), s.userID(r)).Scan(&h, &name, &kind) != nil || len(h) != 64 {
		fail(w, 404, "receipt not found")
		return
	}
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeDownloadName(name)}))
	http.ServeFile(w, r, filepath.Join(s.dataDir, "objects", h[:2], h[2:4], h))
}
