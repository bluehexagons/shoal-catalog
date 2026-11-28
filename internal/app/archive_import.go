package app

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

const maxImportUpload = 1 << 30
const maxImportExpanded = 4 << 30

type ImportResult struct {
	Collections int `json:"collections"`
	Items       int `json:"items"`
	Photos      int `json:"photos"`
	Listings    int `json:"listings"`
	Sales       int `json:"sales"`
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
	source, err := openSQLiteFile(filepath.Join(loaded, "cardhoard.sqlite3"), "mode=rw")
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
	rows, err = source.QueryContext(ctx, `SELECT location_id,parent_id FROM location_parents`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var child, parent string
		if err = rows.Scan(&child, &parent); err != nil {
			break
		}
		if locations[child] == "" || locations[parent] == "" {
			err = errors.New("archive location parent missing")
			break
		}
		var sameCollection int
		if err = tx.QueryRowContext(ctx, `SELECT count(*) FROM locations a JOIN locations b ON a.collection_id=b.collection_id WHERE a.id=? AND b.id=?`, locations[child], locations[parent]).Scan(&sameCollection); err != nil {
			break
		}
		if sameCollection != 1 {
			err = errors.New("archive location parent outside collection")
			break
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO location_parents VALUES(?,?)`, locations[child], locations[parent]); err != nil {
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
	var unreachable int
	if err = tx.QueryRowContext(ctx, locationPaths+` SELECT count(*) FROM locations WHERE id IN (SELECT id FROM locations WHERE collection_id IN (SELECT id FROM collections WHERE owner_id=?)) AND id NOT IN (SELECT id FROM paths)`, ownerID).Scan(&unreachable); err != nil {
		return result, err
	}
	if unreachable != 0 {
		return result, errors.New("archive location hierarchy contains a cycle")
	}
	rows, err = source.QueryContext(ctx, `SELECT collection_id,name,draft_json FROM templates ORDER BY name,id`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var cid, name, body string
		if err = rows.Scan(&cid, &name, &body); err != nil {
			break
		}
		newCID, ok := collections[cid]
		if !ok {
			err = errors.New("template collection missing")
			break
		}
		var draft Item
		if err = json.Unmarshal([]byte(body), &draft); err != nil {
			break
		}
		if draft.LocationID != "" {
			mapped, ok := locations[draft.LocationID]
			if !ok {
				err = errors.New("template location missing")
				break
			}
			draft.LocationID = mapped
		}
		draft.FamilyID = ""
		draft.ID = ""
		draft.SKU = ""
		encoded, _ := json.Marshal(draft)
		_, err = tx.ExecContext(ctx, `INSERT INTO templates(id,owner_id,collection_id,name,draft_json) VALUES(?,?,?,?,?)`, id(), ownerID, newCID, name, string(encoded))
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
	items := map[string]string{}
	families := map[string]string{}
	rows, err = source.QueryContext(ctx, `SELECT id,collection_id,family_id,title,kind,condition,status,location_id,notes,quantity,remaining_quantity,created_at,archived_at,details_json,sku,asking_price_minor,cost_minor,currency FROM items`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var oldID, collectionID, familyID, title, kind, condition, status, notes, created, details, sku, currency string
		var location, archived sql.NullString
		var asking, cost sql.NullInt64
		var quantity, remaining int
		if err = rows.Scan(&oldID, &collectionID, &familyID, &title, &kind, &condition, &status, &location, &notes, &quantity, &remaining, &created, &archived, &details, &sku, &asking, &cost, &currency); err != nil {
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
		_, err = tx.ExecContext(ctx, `INSERT INTO items(id,collection_id,family_id,title,kind,condition,status,location_id,notes,quantity,remaining_quantity,created_at,archived_at,details_json,sku,asking_price_minor,cost_minor,currency) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`, newID, newCollection, "", title, kind, condition, status, newLocation, notes, quantity, remaining, created, archived, details, sku, asking, cost, currency)
		if err != nil {
			break
		}
		items[oldID] = newID
		if familyID == "" {
			familyID = oldID
		}
		families[newID] = familyID
		result.Items++
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	for newID, oldFamily := range families {
		newFamily, ok := items[oldFamily]
		if !ok {
			return result, errors.New("archive item has no related family")
		}
		if _, err = tx.ExecContext(ctx, `UPDATE items SET family_id=? WHERE id=?`, newFamily, newID); err != nil {
			return result, err
		}
	}
	copied := map[string]bool{}
	photoIDs := map[string]string{}
	rows, err = source.QueryContext(ctx, `SELECT id,item_id,object_hash,name,mime,created_at,sort_order,rotation FROM photos`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var oldID, itemID, hashValue, name, kind, created string
		var order, rotation int
		if err = rows.Scan(&oldID, &itemID, &hashValue, &name, &kind, &created, &order, &rotation); err != nil {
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
		newID := id()
		_, err = tx.ExecContext(ctx, `INSERT INTO photos(id,item_id,object_hash,name,mime,created_at,sort_order,rotation) VALUES(?,?,?,?,?,?,?,?)`, newID, newItem, hashValue, name, kind, created, order, rotation)
		if err != nil {
			break
		}
		photoIDs[oldID] = newID
		result.Photos++
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	rows, err = source.QueryContext(ctx, `SELECT item_id,title,description,price_minor,currency,channel,state,photo_ids_json,created_at,updated_at FROM listings`)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		var oldItem, title, description, currency, channel, state, photoJSON, created, updated string
		var price sql.NullInt64
		if err = rows.Scan(&oldItem, &title, &description, &price, &currency, &channel, &state, &photoJSON, &created, &updated); err != nil {
			break
		}
		newItem, ok := items[oldItem]
		if !ok {
			err = errors.New("archive listing has no item")
			break
		}
		var selected []string
		if err = json.Unmarshal([]byte(photoJSON), &selected); err != nil {
			break
		}
		for index, oldPhoto := range selected {
			mapped, exists := photoIDs[oldPhoto]
			if !exists {
				err = errors.New("archive listing has no selected photo")
				break
			}
			selected[index] = mapped
		}
		if err != nil {
			break
		}
		photoJSONBytes, _ := json.Marshal(selected)
		_, err = tx.ExecContext(ctx, `INSERT INTO listings(id,item_id,title,description,price_minor,currency,channel,state,photo_ids_json,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)`, id(), newItem, title, description, price, currency, channel, state, string(photoJSONBytes), created, updated)
		if err != nil {
			break
		}
		result.Listings++
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	rows, err = source.QueryContext(ctx, saleSelect)
	if err != nil {
		return result, err
	}
	for rows.Next() {
		sale, scanErr := scanSale(rows)
		if scanErr != nil {
			err = scanErr
			break
		}
		newItem, ok := items[sale.ItemID]
		if !ok {
			err = errors.New("archive sale has no item")
			break
		}
		newSaleID := id()
		_, err = tx.ExecContext(ctx, `INSERT INTO sales(id,item_id,quantity,gross_minor,fees_minor,shipping_minor,cost_basis_minor,currency,channel,sold_at,notes,created_at,prior_status) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`, newSaleID, newItem, sale.Quantity, sale.GrossMinor, sale.FeesMinor, sale.ShippingMinor, sale.CostBasis, sale.Currency, sale.Channel, sale.SoldAt, sale.Notes, sale.CreatedAt, sale.PriorStatus)
		if err != nil {
			break
		}
		if sale.ReversedAt != "" {
			if _, err = tx.ExecContext(ctx, `INSERT INTO sale_reversals VALUES(?,?,?)`, newSaleID, sale.ReversalReason, sale.ReversedAt); err != nil {
				break
			}
		}
		result.Sales++
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return result, err
	}
	purchases, err := s.mergeCatalogTools(ctx, source, tx, ownerID, loaded, collections, locations, items)
	if err != nil {
		return result, err
	}
	tradeIDs, err := mergeTrades(ctx, source, tx, ownerID, items)
	if err != nil {
		return result, err
	}
	rows, err = source.QueryContext(ctx, `SELECT item_id,type,detail,created_at FROM events ORDER BY created_at,rowid`)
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
		if eventType == "split from lot" {
			detail = items[detail]
		}
		if eventType == "trade given" || eventType == "trade received" || eventType == "trade reversed" {
			mapped, ok := tradeIDs[detail]
			if !ok {
				err = errors.New("archive event has no trade")
				break
			}
			detail = mapped
		}
		if eventType == "purchase linked" {
			detail = purchases[detail]
		}
		if eventType == "moved" {
			if from, to, found := strings.Cut(detail, " -> "); found {
				// Preserve location references after the imported records receive new IDs.
				if mapped, exists := locations[from]; exists {
					from = mapped
				}
				if mapped, exists := locations[to]; exists {
					to = mapped
				}
				detail = from + " -> " + to
			}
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
