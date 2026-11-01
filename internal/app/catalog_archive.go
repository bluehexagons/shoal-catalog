package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

func (s *Server) mergeCatalogTools(ctx context.Context, source *sql.DB, tx *sql.Tx, uid, loaded string, collections, locations, items map[string]string) (map[string]string, error) {
	purchases := map[string]string{}
	tagRows, err := source.QueryContext(ctx, `SELECT item_id,tag FROM item_tags`)
	if err != nil {
		return nil, err
	}
	for tagRows.Next() {
		var oldID, tag string
		if err = tagRows.Scan(&oldID, &tag); err != nil {
			break
		}
		if items[oldID] == "" {
			err = fmt.Errorf("missing tagged item")
			break
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO item_tags(item_id,tag) VALUES(?,?)`, items[oldID], tag); err != nil {
			break
		}
	}
	if err == nil {
		err = tagRows.Err()
	}
	tagRows.Close()
	if err != nil {
		return nil, err
	}
	fieldIDs := map[string]string{}
	fieldDefs := map[string]CustomField{}
	fieldRows, err := source.QueryContext(ctx, customFieldSelect)
	if err != nil {
		return nil, err
	}
	for fieldRows.Next() {
		field, e := scanCustomField(fieldRows)
		if e != nil {
			err = e
			break
		}
		oldID := field.ID
		if collections[field.CollectionID] == "" || validateDefinition(&field) != "" {
			err = fmt.Errorf("invalid custom field")
			break
		}
		fieldIDs[oldID] = id()
		fieldDefs[oldID] = field
		options, _ := json.Marshal(field.Options)
		_, err = tx.ExecContext(ctx, `INSERT INTO custom_fields VALUES(?,?,?,?,?,?)`, fieldIDs[oldID], collections[field.CollectionID], field.Name, field.Kind, string(options), field.Retired)
		if err != nil {
			break
		}
	}
	if err == nil {
		err = fieldRows.Err()
	}
	fieldRows.Close()
	if err != nil {
		return nil, err
	}
	fieldRows, err = source.QueryContext(ctx, `SELECT v.item_id,v.field_id,v.value_json,i.collection_id FROM item_field_values v JOIN items i ON i.id=v.item_id`)
	if err != nil {
		return nil, err
	}
	for fieldRows.Next() {
		var itemID, fieldID, raw, collectionID string
		if err = fieldRows.Scan(&itemID, &fieldID, &raw, &collectionID); err != nil {
			break
		}
		field, ok := fieldDefs[fieldID]
		if !ok || items[itemID] == "" || field.CollectionID != collectionID {
			err = fmt.Errorf("invalid custom field reference")
			break
		}
		value, e := validateCustomValue(field, json.RawMessage(raw))
		if e != nil {
			err = fmt.Errorf("invalid custom field value: %w", e)
			break
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO item_field_values VALUES(?,?,?)`, items[itemID], fieldIDs[fieldID], value); err != nil {
			break
		}
	}
	if err == nil {
		err = fieldRows.Err()
	}
	fieldRows.Close()
	if err != nil {
		return nil, err
	}
	rows, err := source.QueryContext(ctx, acquisitionSelect)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		a, e := scanAcquisition(rows)
		if e != nil {
			err = e
			break
		}
		newID := id()
		if _, err = tx.ExecContext(ctx, `INSERT INTO acquisitions VALUES(?,?,?,?,?,?,?,?,?)`, newID, uid, a.PurchasedOn, a.Source, a.Notes, a.Currency, a.Total, a.CreatedAt, ""); err != nil {
			break
		}
		purchases[a.ID] = newID
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = source.QueryContext(ctx, `SELECT item_id,acquisition_id FROM acquisition_items`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var iid, aid string
		if err = rows.Scan(&iid, &aid); err != nil {
			break
		}
		if items[iid] == "" || purchases[aid] == "" {
			err = fmt.Errorf("missing purchase item reference")
			break
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO acquisition_items VALUES(?,?)`, items[iid], purchases[aid]); err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = source.QueryContext(ctx, `SELECT id,acquisition_id,object_hash,name,mime,created_at FROM receipts`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var rid, aid, h, name, mime, created string
		if err = rows.Scan(&rid, &aid, &h, &name, &mime, &created); err != nil {
			break
		}
		if purchases[aid] == "" || len(h) != 64 {
			err = fmt.Errorf("missing receipt purchase")
			break
		}
		if err = copyArchiveObject(loaded, s.dataDir, h); err != nil {
			break
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO receipts VALUES(?,?,?,?,?,?)`, id(), purchases[aid], h, name, mime, created); err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = source.QueryContext(ctx, `SELECT child_id,source_id,cost_minor,created_at FROM item_splits`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var child, parent, created string
		var cost sql.NullInt64
		if err = rows.Scan(&child, &parent, &cost, &created); err != nil {
			break
		}
		if items[child] == "" || items[parent] == "" {
			err = fmt.Errorf("missing split reference")
			break
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO item_splits VALUES(?,?,?,?)`, items[child], items[parent], cost, created); err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = source.QueryContext(ctx, `SELECT first_id,second_id,created_at FROM duplicate_decisions`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var first, second, created string
		if err = rows.Scan(&first, &second, &created); err != nil {
			break
		}
		first, second = items[first], items[second]
		if first == "" || second == "" {
			err = fmt.Errorf("missing duplicate reference")
			break
		}
		if first > second {
			first, second = second, first
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO duplicate_decisions VALUES(?,?,?)`, first, second, created); err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = source.QueryContext(ctx, `SELECT name,filters FROM saved_views`)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var name, body string
		if err = rows.Scan(&name, &body); err != nil {
			break
		}
		filters := map[string]string{}
		if err = json.Unmarshal([]byte(body), &filters); err != nil {
			break
		}
		if v := filters["collection"]; v != "" {
			filters["collection"] = importedViewReference(v, collections)
		}
		if v := filters["location"]; v != "" && v != "none" {
			filters["location"] = importedViewReference(v, locations)
		}
		encoded, _ := json.Marshal(filters)
		for len(name) > 70 {
			_, size := utf8.DecodeLastRuneInString(name)
			name = name[:len(name)-size]
		}
		newID := id()
		if _, err = tx.ExecContext(ctx, `INSERT INTO saved_views VALUES(?,?,?,?)`, newID, uid, name+" (import "+newID[:8]+")", string(encoded)); err != nil {
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	return purchases, err
}

// A deleted reference must continue matching nothing instead of becoming "all".
func importedViewReference(old string, references map[string]string) string {
	if mapped, found := references[old]; found {
		return mapped
	}
	return "missing-" + hash(old)[:32]
}
