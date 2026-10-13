package app

import (
	"archive/zip"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Listing struct {
	ID          string   `json:"id"`
	ItemID      string   `json:"itemId"`
	Title       string   `json:"title"`
	Description string   `json:"description"`
	PriceMinor  *int64   `json:"priceMinor"`
	Currency    string   `json:"currency"`
	Channel     string   `json:"channel"`
	State       string   `json:"state"`
	PhotoIDs    []string `json:"photoIds"`
}

func validCurrency(value string) bool {
	switch value {
	case "USD", "CAD", "EUR", "GBP", "AUD", "NZD":
		return true
	}
	return false
}

func (s *Server) ownedListingItem(r *http.Request) (Item, bool) {
	item, ok := s.ownedItemRecord(r)
	return item, ok && item.ArchivedAt == nil
}

func (s *Server) ownedItemRecord(r *http.Request) (Item, bool) {
	item, err := scanItem(s.db.QueryRowContext(r.Context(), itemSelect+` WHERE id=?`, r.PathValue("id")))
	return item, err == nil && s.owns(r, item.CollectionID)
}

func (s *Server) loadListing(r *http.Request, item Item) (Listing, error) {
	listing := Listing{ItemID: item.ID, Title: item.Title, PriceMinor: item.AskingPrice, Currency: item.Currency, State: "draft", PhotoIDs: []string{}}
	var photoJSON string
	err := s.db.QueryRowContext(r.Context(), `SELECT id,title,description,price_minor,currency,channel,state,photo_ids_json FROM listings WHERE item_id=?`, item.ID).Scan(&listing.ID, &listing.Title, &listing.Description, &listing.PriceMinor, &listing.Currency, &listing.Channel, &listing.State, &photoJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return listing, nil
	}
	if err != nil {
		return Listing{}, err
	}
	err = json.Unmarshal([]byte(photoJSON), &listing.PhotoIDs)
	if listing.PhotoIDs == nil {
		listing.PhotoIDs = []string{}
	}
	return listing, err
}

func (s *Server) listing(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedListingItem(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
	if r.Method == "GET" {
		listing, err := s.loadListing(r, item)
		if err != nil {
			fail(w, 500, "listing unavailable")
			return
		}
		jsonOut(w, 200, listing)
		return
	}
	var listing Listing
	if !decode(w, r, &listing) {
		return
	}
	listing.Title = strings.TrimSpace(listing.Title)
	listing.Channel = strings.TrimSpace(listing.Channel)
	if listing.Title == "" || len(listing.Title) > 160 || len(listing.Description) > 10000 || len(listing.Channel) > 100 || strings.ContainsAny(listing.Channel, "\r\n\t") || !validCurrency(listing.Currency) {
		fail(w, 400, "invalid listing details")
		return
	}
	if listing.PriceMinor != nil && (*listing.PriceMinor < 0 || *listing.PriceMinor > 100000000000) {
		fail(w, 400, "invalid listing price")
		return
	}
	switch listing.State {
	case "draft", "ready", "posted", "ended":
	default:
		fail(w, 400, "invalid listing state")
		return
	}
	if len(listing.PhotoIDs) > 20 {
		fail(w, 400, "too many listing photos")
		return
	}
	seen := map[string]bool{}
	for _, photoID := range listing.PhotoIDs {
		if len(photoID) != 32 || seen[photoID] {
			fail(w, 400, "invalid listing photo selection")
			return
		}
		seen[photoID] = true
		var found int
		if err := s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM photos WHERE id=? AND item_id=?`, photoID, item.ID).Scan(&found); err != nil || found != 1 {
			fail(w, 400, "listing photo is not attached to this item")
			return
		}
	}
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "listing unavailable")
		return
	}
	defer tx.Rollback()
	// Availability must be checked in the same transaction as the listing write.
	// A sale or archive may have committed after the initial item lookup.
	if err = tx.QueryRowContext(r.Context(), `SELECT status FROM items WHERE id=? AND archived_at IS NULL`, item.ID).Scan(&item.Status); err != nil {
		fail(w, 409, "item is no longer available")
		return
	}
	if listing.State == "ready" || listing.State == "posted" {
		if listing.PriceMinor == nil || len(listing.PhotoIDs) == 0 {
			fail(w, 400, "ready listings need a price and a photo")
			return
		}
		if item.Status != "owned" && item.Status != "available" {
			fail(w, 400, "ready listings need an available item")
			return
		}
	}
	if listing.State == "posted" && listing.Channel == "" {
		fail(w, 400, "posted listings need a channel")
		return
	}
	photoJSON, _ := json.Marshal(listing.PhotoIDs)
	now := time.Now().UTC().Format(time.RFC3339)
	_, err = tx.ExecContext(r.Context(), `INSERT INTO listings(id,item_id,title,description,price_minor,currency,channel,state,photo_ids_json,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT(item_id) DO UPDATE SET title=excluded.title,description=excluded.description,price_minor=excluded.price_minor,currency=excluded.currency,channel=excluded.channel,state=excluded.state,photo_ids_json=excluded.photo_ids_json,updated_at=excluded.updated_at`, id(), item.ID, listing.Title, listing.Description, listing.PriceMinor, listing.Currency, listing.Channel, listing.State, string(photoJSON), now, now)
	if err == nil && listing.PriceMinor != nil {
		_, err = tx.ExecContext(r.Context(), `UPDATE items SET asking_price_minor=?,currency=? WHERE id=?`, listing.PriceMinor, listing.Currency, item.ID)
	}
	if err == nil && listing.State == "posted" && item.Status == "owned" {
		_, err = tx.ExecContext(r.Context(), `UPDATE items SET status='available' WHERE id=?`, item.ID)
	}
	if err == nil {
		err = insertEvent(r.Context(), tx, item.ID, "listing "+listing.State, listing.Channel)
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "could not save listing")
		return
	}
	listing, err = s.loadListing(r, item)
	if err != nil {
		fail(w, 500, "listing unavailable")
		return
	}
	jsonOut(w, 200, listing)
}

func (s *Server) listingPacket(w http.ResponseWriter, r *http.Request) {
	item, ok := s.ownedListingItem(r)
	if !ok {
		fail(w, 404, "item not found")
		return
	}
	listing, err := s.loadListing(r, item)
	if err != nil || listing.ID == "" || len(listing.PhotoIDs) == 0 {
		fail(w, 400, "save a listing with selected photos first")
		return
	}
	output, err := os.CreateTemp(s.dataDir, ".listing-packet-*.zip")
	if err != nil {
		fail(w, 500, "listing packet unavailable")
		return
	}
	defer os.Remove(output.Name())
	writer := zip.NewWriter(output)
	entry, err := writer.Create("listing.txt")
	if err == nil {
		price := "Not set"
		if listing.PriceMinor != nil {
			price = fmt.Sprintf("%s %d.%02d", listing.Currency, *listing.PriceMinor/100, *listing.PriceMinor%100)
		}
		_, err = fmt.Fprintf(entry, "%s\n\n%s\n\nPrice: %s\nChannel: %s\n", listing.Title, listing.Description, price, listing.Channel)
	}
	for index, photoID := range listing.PhotoIDs {
		if err != nil {
			break
		}
		var hashValue, kind string
		var rotation int
		err = s.db.QueryRowContext(r.Context(), `SELECT object_hash,mime,rotation FROM photos WHERE id=? AND item_id=?`, photoID, item.ID).Scan(&hashValue, &kind, &rotation)
		if err != nil || len(hashValue) != 64 {
			err = errors.New("listing photo unavailable")
			break
		}
		path := filepath.Join(s.dataDir, "objects", hashValue[:2], hashValue[2:4], hashValue)
		var source *os.File
		source, err = os.Open(path)
		if err != nil {
			break
		}
		var pixels image.Image
		orientation := 1
		if kind == "image/jpeg" {
			orientation, err = jpegOrientation(source)
		}
		if err != nil {
			source.Close()
			break
		}
		pixels, _, err = image.Decode(source)
		source.Close()
		if err != nil {
			break
		}
		pixels = rotatePhoto(orientImage(pixels, orientation), rotation)
		extension := ".jpg"
		if kind == "image/png" {
			extension = ".png"
		} else if kind != "image/jpeg" {
			err = errors.New("unsupported listing photo")
			break
		}
		entry, err = writer.Create(fmt.Sprintf("photos/%02d%s", index+1, extension))
		if err == nil && kind == "image/png" {
			err = png.Encode(entry, pixels)
		} else if err == nil {
			err = jpeg.Encode(entry, pixels, &jpeg.Options{Quality: 90})
		}
	}
	if closeErr := writer.Close(); err == nil {
		err = closeErr
	}
	if closeErr := output.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		fail(w, 500, "listing packet unavailable")
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeDownloadName(listing.Title) + "-listing.zip"}))
	http.ServeFile(w, r, output.Name())
}
