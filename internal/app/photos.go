package app

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

func photoURL(pid string, rotation int) string {
	return fmt.Sprintf("/api/photos/%s?view=1&r=%d", pid, rotation)
}
func thumbnailURL(pid string, rotation int) string {
	return fmt.Sprintf("/api/photos/%s?thumb=1&r=%d", pid, rotation)
}

func rotatePhoto(pixels image.Image, rotation int) image.Image {
	switch rotation {
	case 90:
		return orientImage(pixels, 6)
	case 180:
		return orientImage(pixels, 3)
	case 270:
		return orientImage(pixels, 8)
	}
	return pixels
}
func (s *Server) photoView(sourcePath, h, kind string, rotation int) (string, error) {
	return s.photoViewSize(sourcePath, h, kind, rotation, false)
}

func (s *Server) photoViewSize(sourcePath, h, kind string, rotation int, thumbnail bool) (string, error) {
	s.photoMu.Lock()
	defer s.photoMu.Unlock()
	ext := ".jpg"
	if kind == "image/png" {
		ext = ".png"
	}
	dir := filepath.Join(s.dataDir, "cache", "photos")
	size := "full"
	if thumbnail {
		size = "320"
	}
	dst := filepath.Join(dir, fmt.Sprintf("%s-%d-%s-v2%s", h, rotation, size, ext))
	if _, err := os.Stat(dst); err == nil {
		return dst, nil
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	source, err := os.Open(sourcePath)
	if err != nil {
		return "", err
	}
	defer source.Close()
	orientation := 1
	if kind == "image/jpeg" {
		orientation, err = jpegOrientation(source)
		if err != nil {
			return "", err
		}
	}
	pixels, _, err := image.Decode(source)
	if err != nil {
		return "", err
	}
	pixels = rotatePhoto(orientImage(pixels, orientation), rotation)
	if thumbnail {
		pixels = smallPhoto(pixels)
	}
	output, err := os.CreateTemp(dir, ".view-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(output.Name())
	if kind == "image/png" {
		err = png.Encode(output, pixels)
	} else {
		err = jpeg.Encode(output, pixels, &jpeg.Options{Quality: 90})
	}
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(output.Name(), dst)
	}
	return dst, err
}

func (s *Server) arrangePhotos(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedListingItem(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
	var input struct {
		Order     []string       `json:"order"`
		Rotations map[string]int `json:"rotations"`
	}
	if !decode(w, r, &input) {
		return
	}
	if len(input.Order) > maxItemPhotos {
		fail(w, 400, "too many photos")
		return
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	var archived sql.NullString
	if err = tx.QueryRowContext(r.Context(), `SELECT archived_at FROM items WHERE id=?`, item.ID).Scan(&archived); err != nil || archived.Valid {
		fail(w, 409, "item is archived")
		return
	}
	rows, err := tx.QueryContext(r.Context(), `SELECT id FROM photos WHERE item_id=?`, item.ID)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	attached := map[string]bool{}
	for rows.Next() {
		var pid string
		if err = rows.Scan(&pid); err != nil {
			break
		}
		attached[pid] = true
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	if len(attached) != len(input.Order) {
		fail(w, 409, "photos changed; reload the item")
		return
	}
	for _, pid := range input.Order {
		if !attached[pid] {
			fail(w, 400, "invalid photo order")
			return
		}
		delete(attached, pid)
	}
	for pid, rotation := range input.Rotations {
		found := false
		for _, x := range input.Order {
			if x == pid {
				found = true
			}
		}
		if !found || (rotation != 0 && rotation != 90 && rotation != 180 && rotation != 270) {
			fail(w, 400, "invalid photo rotation")
			return
		}
	}
	for index, pid := range input.Order {
		if _, err = tx.ExecContext(r.Context(), `UPDATE photos SET sort_order=? WHERE id=? AND item_id=?`, index, pid, item.ID); err != nil {
			break
		}
		if rotation, found := input.Rotations[pid]; found {
			_, err = tx.ExecContext(r.Context(), `UPDATE photos SET rotation=? WHERE id=?`, rotation, pid)
			if err != nil {
				break
			}
		}
	}
	if err == nil {
		var selectedJSON string
		listingErr := tx.QueryRowContext(r.Context(), `SELECT photo_ids_json FROM listings WHERE item_id=?`, item.ID).Scan(&selectedJSON)
		if listingErr == nil {
			var selected []string
			if err = json.Unmarshal([]byte(selectedJSON), &selected); err == nil {
				keep := map[string]bool{}
				for _, pid := range selected {
					keep[pid] = true
				}
				ordered := []string{}
				for _, pid := range input.Order {
					if keep[pid] {
						ordered = append(ordered, pid)
					}
				}
				body, _ := json.Marshal(ordered)
				_, err = tx.ExecContext(r.Context(), `UPDATE listings SET photo_ids_json=?,updated_at=? WHERE item_id=?`, string(body), time.Now().UTC().Format(time.RFC3339), item.ID)
			}
		} else if listingErr != sql.ErrNoRows {
			err = listingErr
		}
	}
	if err == nil {
		err = insertEvent(r.Context(), tx, item.ID, "photos arranged", "")
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not arrange photos")
		return
	}
	w.WriteHeader(204)
}

func (s *Server) removePhoto(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	pid := r.PathValue("id")
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	var iid, name string
	if err = tx.QueryRowContext(r.Context(), `SELECT p.item_id,p.name FROM photos p JOIN items i ON i.id=p.item_id JOIN collections c ON c.id=i.collection_id WHERE p.id=? AND c.owner_id=? AND i.archived_at IS NULL`, pid, uid).Scan(&iid, &name); err != nil {
		fail(w, 404, "photo not found")
		return
	}
	var selectedJSON, state string
	err = tx.QueryRowContext(r.Context(), `SELECT photo_ids_json,state FROM listings WHERE item_id=?`, iid).Scan(&selectedJSON, &state)
	if err == nil {
		var ids []string
		if json.Unmarshal([]byte(selectedJSON), &ids) != nil {
			fail(w, 500, "listing unavailable")
			return
		}
		selected := []string{}
		for _, x := range ids {
			if x != pid {
				selected = append(selected, x)
			}
		}
		if len(selected) == 0 {
			if state == "ready" {
				state = "draft"
			}
			if state == "posted" {
				state = "ended"
			}
		}
		encoded, _ := json.Marshal(selected)
		_, err = tx.ExecContext(r.Context(), `UPDATE listings SET photo_ids_json=?,state=?,updated_at=? WHERE item_id=?`, string(encoded), state, time.Now().UTC().Format(time.RFC3339), iid)
	} else if err == sql.ErrNoRows {
		err = nil
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `DELETE FROM photos WHERE id=?`, pid)
	}
	if err == nil {
		err = insertEvent(r.Context(), tx, iid, "photo removed", name)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not remove photo")
		return
	}
	w.WriteHeader(204)
}

// Box averaging keeps previews bounded without changing the immutable original.
func smallPhoto(src image.Image) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 320 && h <= 320 {
		return src
	}
	nw, nh := 320, h*320/w
	if h > w {
		nh, nw = 320, w*320/h
	}
	if nw < 1 {
		nw = 1
	}
	if nh < 1 {
		nh = 1
	}
	dst := image.NewNRGBA(image.Rect(0, 0, nw, nh))
	for y := 0; y < nh; y++ {
		for x := 0; x < nw; x++ {
			var r, g, bl, a, n uint64
			for sy := y * h / nh; sy < (y+1)*h/nh; sy++ {
				for sx := x * w / nw; sx < (x+1)*w/nw; sx++ {
					c := color.NRGBAModel.Convert(src.At(b.Min.X+sx, b.Min.Y+sy)).(color.NRGBA)
					r += uint64(c.R)
					g += uint64(c.G)
					bl += uint64(c.B)
					a += uint64(c.A)
					n++
				}
			}
			dst.SetNRGBA(x, y, color.NRGBA{uint8(r / n), uint8(g / n), uint8(bl / n), uint8(a / n)})
		}
	}
	return dst
}
