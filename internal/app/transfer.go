package app

import (
	"crypto/sha256"
	"database/sql"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const maxTransferRows = 1000

type transferField struct {
	Name    string          `json:"name"`
	Kind    string          `json:"kind"`
	Options []string        `json:"options"`
	Retired bool            `json:"retired"`
	Value   json.RawMessage `json:"value"`
}

type transferLocation struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type transferRecord struct {
	Title        string             `json:"title"`
	Kind         string             `json:"kind"`
	Condition    string             `json:"condition"`
	Status       string             `json:"status"`
	Quantity     int                `json:"quantity"`
	SKU          string             `json:"sku"`
	Currency     string             `json:"currency"`
	AskingPrice  *int64             `json:"askingPriceMinor"`
	Cost         *int64             `json:"costMinor"`
	Location     string             `json:"location"`
	LocationPath []transferLocation `json:"locationPath,omitempty"`
	Notes        string             `json:"notes"`
	Details      map[string]string  `json:"details"`
	Archived     bool               `json:"archived"`
	Tags         []string           `json:"tags,omitempty"`
	CustomFields []transferField    `json:"customFields,omitempty"`
}
type transferInput struct {
	RequestID    string            `json:"requestId"`
	CollectionID string            `json:"collectionId"`
	Format       string            `json:"format"`
	Content      string            `json:"content"`
	Mapping      map[string]string `json:"mapping"`
	Delimiter    string            `json:"delimiter"`
	Duplicates   string            `json:"duplicates"`
	Digest       string            `json:"digest"`
}
type transferRow struct {
	Row       int            `json:"row"`
	Item      transferRecord `json:"item"`
	Error     string         `json:"error"`
	Duplicate string         `json:"duplicate"`
}
type transferPreview struct {
	Rows       []transferRow     `json:"rows"`
	Columns    []string          `json:"columns"`
	Mapping    map[string]string `json:"mapping"`
	Valid      int               `json:"valid"`
	Invalid    int               `json:"invalid"`
	Duplicates int               `json:"duplicates"`
	Digest     string            `json:"digest"`
}

var transferColumns = []string{"title", "kind", "condition", "status", "quantity", "sku", "currency", "askingPrice", "cost", "location", "notes", "details", "archived", "tags", "customFields", "locationPath"}

func decodeTransfer(w http.ResponseWriter, r *http.Request) (transferInput, bool) {
	var input transferInput
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "JSON required")
		return input, false
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		fail(w, 400, "invalid import request (4 MB maximum)")
		return input, false
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		fail(w, 400, "invalid import request")
		return input, false
	}
	if input.Duplicates == "" {
		input.Duplicates = "skip"
	}
	if input.Duplicates != "skip" && input.Duplicates != "allow" {
		fail(w, 400, "choose skip or allow for duplicates")
		return input, false
	}
	return input, true
}
func transferMoney(value string) (*int64, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}
	parts := strings.Split(value, ".")
	if len(parts) > 2 || len(parts[0]) == 0 || len(parts[0]) > 10 {
		return nil, errors.New("invalid money amount")
	}
	for _, ch := range parts[0] {
		if ch < '0' || ch > '9' {
			return nil, errors.New("amounts must be nonnegative decimals")
		}
	}
	whole, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return nil, err
	}
	fraction := "00"
	if len(parts) == 2 {
		if len(parts[1]) < 1 || len(parts[1]) > 2 {
			return nil, errors.New("amounts need at most two decimal places")
		}
		fraction = parts[1]
		for _, ch := range fraction {
			if ch < '0' || ch > '9' {
				return nil, errors.New("invalid decimal amount")
			}
		}
		fraction += strings.Repeat("0", 2-len(fraction))
	}
	cents, _ := strconv.ParseInt(fraction, 10, 64)
	amount := whole*100 + cents
	if amount > 100000000000 {
		return nil, errors.New("amount exceeds the item limit")
	}
	return &amount, nil
}
func recordItem(record transferRecord) Item {
	return Item{Title: record.Title, Kind: record.Kind, Condition: record.Condition, Status: record.Status, Quantity: record.Quantity, SKU: record.SKU, Currency: record.Currency, AskingPrice: record.AskingPrice, Cost: record.Cost, Notes: record.Notes, Details: record.Details}
}
func normalizeTransfer(record *transferRecord) string {
	if record.Kind == "" {
		record.Kind = "Other"
	}
	if record.Status == "" {
		record.Status = "owned"
	}
	if record.Currency == "" {
		record.Currency = "USD"
	}
	record.Location = strings.TrimSpace(record.Location)
	if len(record.Location) > 100 {
		return "location is too long"
	}
	if len(record.LocationPath) > 1000 {
		return "location path is too deep"
	}
	seenLocations := map[string]bool{}
	for i := range record.LocationPath {
		segment := &record.LocationPath[i]
		segment.Name = strings.TrimSpace(segment.Name)
		if segment.ID == "" || len(segment.ID) > 64 || strings.ContainsFunc(segment.ID, unicode.IsControl) || segment.Name == "" || len(segment.Name) > 100 || seenLocations[segment.ID] {
			return "invalid location path"
		}
		seenLocations[segment.ID] = true
	}
	if len(record.LocationPath) > 0 {
		leaf := record.LocationPath[len(record.LocationPath)-1].Name
		if record.Location != "" && record.Location != leaf {
			return "location and location path do not match"
		}
		record.Location = leaf
	}
	if message := normalizeTags(record.Tags); message != "" {
		return message
	}
	if len(record.CustomFields) > 50 {
		return "too many custom fields"
	}
	for i := range record.CustomFields {
		field := &record.CustomFields[i]
		definition := CustomField{Name: field.Name, Kind: field.Kind, Options: field.Options, Retired: field.Retired}
		if message := validateDefinition(&definition); message != "" {
			return "custom field: " + message
		}
		for _, prior := range record.CustomFields[:i] {
			if strings.EqualFold(prior.Name, definition.Name) {
				return "duplicate custom field"
			}
		}
		value, err := validateCustomValue(definition, field.Value)
		if err != nil {
			return "custom field " + definition.Name + ": " + err.Error()
		}
		field.Name, field.Options, field.Value = definition.Name, definition.Options, json.RawMessage(value)
	}
	item := recordItem(*record)
	if message := validateItemFields(&item); message != "" {
		return message
	}
	record.Title = item.Title
	record.Kind = item.Kind
	record.SKU = item.SKU
	record.Details = item.Details
	return ""
}
func parseTransfer(input transferInput) (transferPreview, error) {
	preview := transferPreview{Rows: []transferRow{}, Columns: []string{}, Mapping: input.Mapping}
	if preview.Mapping == nil {
		preview.Mapping = map[string]string{}
	}
	if input.Format == "json" {
		var bundle struct {
			Format string           `json:"format"`
			Items  []transferRecord `json:"items"`
		}
		decoder := json.NewDecoder(strings.NewReader(input.Content))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&bundle); err != nil {
			return preview, fmt.Errorf("invalid Shoal items JSON: %w", err)
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF || bundle.Format != "shoal-items-v1" {
			return preview, errors.New("expected a shoal-items-v1 JSON export")
		}
		for index, record := range bundle.Items {
			preview.Rows = append(preview.Rows, transferRow{Row: index + 1, Item: record})
		}
	} else if input.Format == "csv" {
		reader := csv.NewReader(strings.NewReader(strings.TrimPrefix(input.Content, "\ufeff")))
		reader.FieldsPerRecord = -1
		switch input.Delimiter {
		case "", ",":
		case ";":
			reader.Comma = ';'
		case "tab":
			reader.Comma = '\t'
		default:
			return preview, errors.New("invalid CSV delimiter")
		}
		columns, err := reader.Read()
		if err != nil {
			return preview, errors.New("CSV header is missing or invalid")
		}
		seen := map[string]bool{}
		for _, name := range columns {
			if seen[name] || strings.TrimSpace(name) == "" {
				return preview, errors.New("CSV headers must be nonempty and unique")
			}
			seen[name] = true
		}
		preview.Columns = columns
		if len(input.Mapping) == 0 {
			aliases := map[string]string{"name": "title", "type": "kind", "count": "quantity", "price": "askingPrice", "askingprice": "askingPrice", "acquisitioncost": "cost"}
			for _, column := range columns {
				key := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(column), " ", ""))
				if target, ok := aliases[key]; ok {
					preview.Mapping[target] = column
					continue
				}
				for _, target := range transferColumns {
					if strings.EqualFold(key, target) {
						preview.Mapping[target] = column
					}
				}
			}
		}
		for target, column := range preview.Mapping {
			known := false
			for _, x := range transferColumns {
				if target == x {
					known = true
				}
			}
			if strings.HasPrefix(target, "detail:") && len(target) > 7 && len(target) <= 47 {
				known = true
			}
			if !known || column != "" && !seen[column] {
				return preview, errors.New("invalid CSV field mapping")
			}
		}
		for index := 2; ; index++ {
			values, err := reader.Read()
			if err == io.EOF {
				break
			}
			if err != nil {
				return preview, fmt.Errorf("CSV row %d: %w", index, err)
			}
			if len(preview.Rows) >= maxTransferRows {
				return preview, errors.New("imports are limited to 1000 rows")
			}
			row := transferRow{Row: index}
			if len(values) != len(columns) {
				row.Error = "row length does not match the header"
				preview.Rows = append(preview.Rows, row)
				continue
			}
			source := map[string]string{}
			for j, column := range columns {
				source[column] = values[j]
				// Shoal CSVs mark reversible spreadsheet escaping. External files stay literal.
				for k, name := range columns {
					if name == "_shoal_csv" && values[k] == "1" {
						source[column] = strings.TrimPrefix(values[j], "'")
						break
					}
				}
			}
			get := func(field string) string { return source[preview.Mapping[field]] }
			row.Item = transferRecord{Title: get("title"), Kind: strings.TrimSpace(get("kind")), Condition: get("condition"), Status: strings.TrimSpace(get("status")), Quantity: 1, SKU: get("sku"), Currency: strings.ToUpper(strings.TrimSpace(get("currency"))), Location: get("location"), Notes: get("notes"), Details: map[string]string{}}
			if value := strings.TrimSpace(get("quantity")); value != "" {
				row.Item.Quantity, err = strconv.Atoi(value)
				if err != nil {
					row.Error = "quantity must be a whole number"
				}
			}
			if row.Item.AskingPrice, err = transferMoney(get("askingPrice")); err != nil {
				row.Error = "asking price: " + err.Error()
			}
			if row.Item.Cost, err = transferMoney(get("cost")); err != nil {
				row.Error = "cost: " + err.Error()
			}
			if value := get("details"); strings.TrimSpace(value) != "" {
				if json.Unmarshal([]byte(value), &row.Item.Details) != nil {
					row.Error = "details must be a JSON object of text fields"
				}
			}
			if value := strings.TrimSpace(get("tags")); value != "" {
				if json.Unmarshal([]byte(value), &row.Item.Tags) != nil {
					row.Error = "tags must be a JSON array of strings"
				}
			}
			if value := strings.TrimSpace(get("customFields")); value != "" {
				if json.Unmarshal([]byte(value), &row.Item.CustomFields) != nil {
					row.Error = "custom fields must be a JSON array"
				}
			}
			if value := strings.TrimSpace(get("locationPath")); value != "" {
				if json.Unmarshal([]byte(value), &row.Item.LocationPath) != nil {
					row.Error = "location path must be a JSON array"
				}
			}
			if row.Item.Details == nil {
				row.Item.Details = map[string]string{}
			}
			for field, column := range preview.Mapping {
				if strings.HasPrefix(field, "detail:") && column != "" && source[column] != "" {
					row.Item.Details[strings.TrimPrefix(field, "detail:")] = source[column]
				}
			}
			if value := strings.TrimSpace(get("archived")); value != "" {
				row.Item.Archived, err = strconv.ParseBool(value)
				if err != nil {
					row.Error = "archived must be true or false"
				}
			}
			preview.Rows = append(preview.Rows, row)
		}
	} else {
		return preview, errors.New("choose CSV or JSON")
	}
	if len(preview.Rows) == 0 || len(preview.Rows) > maxTransferRows {
		return preview, errors.New("choose a file with 1–1000 item rows")
	}
	for index := range preview.Rows {
		if preview.Rows[index].Error == "" {
			preview.Rows[index].Error = normalizeTransfer(&preview.Rows[index].Item)
		}
	}
	return preview, nil
}
func identityKey(title, kind string, details map[string]string) string {
	body, _ := json.Marshal(details)
	return "identity:" + hash(strings.ToLower(strings.TrimSpace(title))+"\x00"+strings.ToLower(kind)+"\x00"+string(body))
}
func duplicateKey(record transferRecord) string {
	if record.SKU != "" {
		return "sku:" + strings.ToLower(record.SKU)
	}
	return identityKey(record.Title, record.Kind, record.Details)
}
func prepareTransfer(tx *sql.Tx, input transferInput, uid string) (transferPreview, error) {
	preview, err := parseTransfer(input)
	if err != nil {
		return preview, err
	}
	var n int
	if err = tx.QueryRow(`SELECT count(*) FROM collections WHERE id=? AND owner_id=?`, input.CollectionID, uid).Scan(&n); err != nil || n != 1 {
		return preview, errors.New("choose one of your collections")
	}
	rows, err := tx.Query(`SELECT id,title,kind,sku,details_json FROM items WHERE collection_id=? ORDER BY id`, input.CollectionID)
	if err != nil {
		return preview, err
	}
	known := map[string]string{}
	for rows.Next() {
		var iid, title, kind, sku, body string
		if err = rows.Scan(&iid, &title, &kind, &sku, &body); err != nil {
			break
		}
		var details map[string]string
		if err = json.Unmarshal([]byte(body), &details); err != nil {
			break
		}
		key := identityKey(title, kind, details)
		if known[key] == "" {
			known[key] = "Existing item " + title
		}
		if sku != "" {
			key = "sku:" + strings.ToLower(strings.TrimSpace(sku))
			if known[key] == "" {
				known[key] = "Existing SKU " + sku
			}
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return preview, err
	}
	pathDefinitions := map[string]string{}
	for index := range preview.Rows {
		row := &preview.Rows[index]
		if row.Error != "" {
			continue
		}
		parent := ""
		for _, segment := range row.Item.LocationPath {
			definition, _ := json.Marshal([]string{parent, segment.Name})
			if previous, ok := pathDefinitions[segment.ID]; ok && previous != string(definition) {
				row.Error = "inconsistent location path"
				break
			}
			pathDefinitions[segment.ID] = string(definition)
			parent = segment.ID
		}
	}
	definitions := map[string]CustomField{}
	rows, err = tx.Query(customFieldSelect+` WHERE collection_id=?`, input.CollectionID)
	if err != nil {
		return preview, err
	}
	for rows.Next() {
		field, e := scanCustomField(rows)
		if e != nil {
			err = e
			break
		}
		definitions[strings.ToLower(field.Name)] = field
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return preview, err
	}
	for index := range preview.Rows {
		row := &preview.Rows[index]
		if row.Error != "" {
			continue
		}
		for _, incoming := range row.Item.CustomFields {
			key := strings.ToLower(incoming.Name)
			if existing, ok := definitions[key]; ok {
				oldOptions, _ := json.Marshal(existing.Options)
				newOptions, _ := json.Marshal(incoming.Options)
				if existing.Kind != incoming.Kind || string(oldOptions) != string(newOptions) || existing.Retired != incoming.Retired {
					row.Error = "custom field conflicts with collection definition: " + incoming.Name
					break
				}
			} else {
				if len(definitions) >= 50 {
					row.Error = "at most 50 custom fields per collection"
					break
				}
				definitions[key] = CustomField{Name: incoming.Name, Kind: incoming.Kind, Options: incoming.Options, Retired: incoming.Retired}
			}
		}
	}
	for index := range preview.Rows {
		row := &preview.Rows[index]
		if row.Error != "" {
			preview.Invalid++
			continue
		}
		preview.Valid++
		key := duplicateKey(row.Item)
		if previous := known[key]; previous != "" {
			row.Duplicate = previous
			preview.Duplicates++
			if input.Duplicates != "allow" {
				continue
			}
		}
		label := fmt.Sprintf("Row %d in this file", row.Row)
		// Match later rows just as if accepted rows already existed in the catalog.
		for _, key := range []string{key, identityKey(row.Item.Title, row.Item.Kind, row.Item.Details)} {
			if known[key] == "" {
				known[key] = label
			}
		}
	}
	body, _ := json.Marshal(struct {
		Owner, Collection, Duplicates string
		Rows                          []transferRow
	}{uid, input.CollectionID, input.Duplicates, preview.Rows})
	digest := sha256.Sum256(body)
	preview.Digest = hex.EncodeToString(digest[:])
	return preview, nil
}
func (s *Server) previewItems(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeTransfer(w, r)
	if !ok {
		return
	}
	uid := s.userID(r)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	preview, err := prepareTransfer(tx, input, uid)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	jsonOut(w, 200, preview)
}
func (s *Server) importItems(w http.ResponseWriter, r *http.Request) {
	input, ok := decodeTransfer(w, r)
	if !ok {
		return
	}
	uid := s.userID(r)
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	if len(input.RequestID) < 16 || len(input.RequestID) > 100 {
		fail(w, 400, "a request ID is required for retry-safe imports")
		return
	}
	payload, _ := json.Marshal(input)
	payloadHash := hash(string(payload))
	var savedHash, savedResult string
	receiptError := tx.QueryRowContext(r.Context(), `SELECT payload_hash,result_json FROM item_imports WHERE owner_id=? AND request_id=?`, uid, input.RequestID).Scan(&savedHash, &savedResult)
	if receiptError == nil {
		if savedHash != payloadHash {
			fail(w, 409, "request ID was already used for a different import")
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(200)
		_, _ = w.Write([]byte(savedResult + "\n"))
		return
	}
	if receiptError != sql.ErrNoRows {
		fail(w, 500, "database error")
		return
	}
	preview, err := prepareTransfer(tx, input, uid)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	if input.Digest == "" || input.Digest != preview.Digest {
		fail(w, 409, "preview changed; review the file again before importing")
		return
	}
	if preview.Invalid > 0 {
		fail(w, 400, "fix invalid rows before importing")
		return
	}
	children := map[string][]string{}
	rows, err := tx.QueryContext(r.Context(), `SELECT l.id,l.name,COALESCE(p.parent_id,'') FROM locations l LEFT JOIN location_parents p ON p.location_id=l.id WHERE l.collection_id=? ORDER BY l.id`, input.CollectionID)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	for rows.Next() {
		var lid, name, parent string
		if err = rows.Scan(&lid, &name, &parent); err != nil {
			break
		}
		key := parent + "\x00" + name
		children[key] = append(children[key], lid)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	importedLocations := map[string]string{}
	claimedLocations := map[string]bool{}
	fieldIDs := map[string]string{}
	rows, err = tx.QueryContext(r.Context(), `SELECT id,name FROM custom_fields WHERE collection_id=?`, input.CollectionID)
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	for rows.Next() {
		var fieldID, name string
		if err = rows.Scan(&fieldID, &name); err != nil {
			break
		}
		fieldIDs[strings.ToLower(name)] = fieldID
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "database error")
		return
	}
	ids := []string{}
	skipped := 0
	now := time.Now().UTC().Format(time.RFC3339)
	for _, row := range preview.Rows {
		if input.Duplicates == "skip" && row.Duplicate != "" {
			skipped++
			continue
		}
		record := row.Item
		lid := ""
		if len(record.LocationPath) > 0 {
			for _, segment := range record.LocationPath {
				mapped := importedLocations[segment.ID]
				if mapped == "" {
					key := lid + "\x00" + segment.Name
					for _, candidate := range children[key] {
						if candidate == segment.ID && !claimedLocations[candidate] {
							mapped = candidate
							break
						}
					}
					if mapped == "" {
						for _, candidate := range children[key] {
							if !claimedLocations[candidate] {
								mapped = candidate
								break
							}
						}
					}
					if mapped == "" {
						mapped = id()
						if _, err = tx.ExecContext(r.Context(), `INSERT INTO locations(id,collection_id,name) VALUES(?,?,?)`, mapped, input.CollectionID, segment.Name); err != nil {
							break
						}
						if lid != "" {
							if _, err = tx.ExecContext(r.Context(), `INSERT INTO location_parents VALUES(?,?)`, mapped, lid); err != nil {
								break
							}
						}
						children[key] = append(children[key], mapped)
					}
					importedLocations[segment.ID] = mapped
					claimedLocations[mapped] = true
				}
				lid = mapped
			}
			if err != nil {
				break
			}
		} else if record.Location != "" {
			key := "\x00" + record.Location
			if len(children[key]) > 0 {
				lid = children[key][0]
			} else {
				lid = id()
				if _, err = tx.ExecContext(r.Context(), `INSERT INTO locations(id,collection_id,name) VALUES(?,?,?)`, lid, input.CollectionID, record.Location); err != nil {
					break
				}
				children[key] = append(children[key], lid)
			}
		}
		iid := id()
		details, _ := json.Marshal(record.Details)
		remaining := record.Quantity
		if record.Status == "sold" || record.Status == "traded" {
			remaining = 0
		}
		var archived any
		if record.Archived {
			archived = now
		}
		_, err = tx.ExecContext(r.Context(), `INSERT INTO items(id,collection_id,family_id,title,kind,condition,status,location_id,notes,quantity,remaining_quantity,created_at,details_json,sku,asking_price_minor,cost_minor,currency,archived_at) VALUES(?,?,?,?,?,?,?,NULLIF(?,''),?,?,?,?,?,?,?,?,?,?)`, iid, input.CollectionID, iid, record.Title, record.Kind, record.Condition, record.Status, lid, record.Notes, record.Quantity, remaining, now, string(details), record.SKU, record.AskingPrice, record.Cost, record.Currency, archived)
		if err == nil {
			for _, tag := range record.Tags {
				if _, err = tx.ExecContext(r.Context(), `INSERT INTO item_tags(item_id,tag) VALUES(?,?)`, iid, tag); err != nil {
					break
				}
			}
		}
		if err == nil {
			for _, field := range record.CustomFields {
				key := strings.ToLower(field.Name)
				fieldID := fieldIDs[key]
				if fieldID == "" {
					fieldID = id()
					options, _ := json.Marshal(field.Options)
					_, err = tx.ExecContext(r.Context(), `INSERT INTO custom_fields VALUES(?,?,?,?,?,?)`, fieldID, input.CollectionID, field.Name, field.Kind, string(options), field.Retired)
					if err != nil {
						break
					}
					fieldIDs[key] = fieldID
				}
				_, err = tx.ExecContext(r.Context(), `INSERT INTO item_field_values VALUES(?,?,?)`, iid, fieldID, string(field.Value))
				if err != nil {
					break
				}
			}
		}
		if err == nil {
			err = insertEvent(r.Context(), tx, iid, "imported", record.Title)
		}
		if err != nil {
			break
		}
		ids = append(ids, iid)
	}
	result := map[string]any{"imported": len(ids), "skipped": skipped, "ids": ids}
	receipt, _ := json.Marshal(result)
	if err == nil {
		_, err = tx.ExecContext(r.Context(), `INSERT INTO item_imports(owner_id,request_id,payload_hash,result_json) VALUES(?,?,?,?)`, uid, input.RequestID, payloadHash, string(receipt))
	}
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "import failed; no items were added")
		return
	}
	jsonOut(w, 200, result)
}
func csvMoney(value *int64) string {
	if value == nil {
		return ""
	}
	return fmt.Sprintf("%d.%02d", *value/100, *value%100)
}
func spreadsheetText(value string) string {
	trimmed := strings.TrimLeft(value, " \t\r\n")
	if trimmed != "" && strings.ContainsRune("=+-@'＝＋－＠", []rune(trimmed)[0]) || strings.HasPrefix(value, "\t") || strings.HasPrefix(value, "\r") || strings.HasPrefix(value, "\n") {
		return "'" + value
	}
	return value
}
func (s *Server) exportItems(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	where, args, order, err := inventoryQuery(r.URL.Query(), uid)
	if err != nil {
		fail(w, 400, err.Error())
		return
	}
	format := r.URL.Query().Get("format")
	if format != "csv" && format != "json" {
		fail(w, 400, "choose CSV or JSON")
		return
	}
	// Read items and their metadata from one snapshot so concurrent edits
	// cannot leave an export with mismatched locations, tags, or field values.
	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	defer tx.Rollback()
	type locationNode struct{ name, parent, collection string }
	nodes := map[string]locationNode{}
	rows, err := tx.QueryContext(r.Context(), `SELECT l.id,l.name,COALESCE(p.parent_id,''),l.collection_id FROM locations l JOIN collections c ON c.id=l.collection_id LEFT JOIN location_parents p ON p.location_id=l.id WHERE c.owner_id=?`, uid)
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	for rows.Next() {
		var lid string
		var node locationNode
		if err = rows.Scan(&lid, &node.name, &node.parent, &node.collection); err != nil {
			break
		}
		nodes[lid] = node
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	locationPathsByID := map[string][]transferLocation{}
	for lid, node := range nodes {
		path := []transferLocation{}
		seen := map[string]bool{}
		current := lid
		for current != "" {
			next, ok := nodes[current]
			if !ok || next.collection != node.collection || seen[current] || len(path) >= 1000 {
				fail(w, 500, "invalid location hierarchy")
				return
			}
			seen[current] = true
			path = append(path, transferLocation{ID: current, Name: next.name})
			current = next.parent
		}
		for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
			path[i], path[j] = path[j], path[i]
		}
		locationPathsByID[lid] = path
	}
	tagsByItem := map[string][]string{}
	rows, err = tx.QueryContext(r.Context(), `SELECT t.item_id,t.tag FROM item_tags t JOIN items i ON i.id=t.item_id JOIN collections c ON c.id=i.collection_id WHERE c.owner_id=? ORDER BY t.tag COLLATE NOCASE,t.tag`, uid)
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	for rows.Next() {
		var iid, tag string
		if err = rows.Scan(&iid, &tag); err != nil {
			break
		}
		tagsByItem[iid] = append(tagsByItem[iid], tag)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	fieldsByItem := map[string][]transferField{}
	rows, err = tx.QueryContext(r.Context(), `SELECT v.item_id,f.name,f.kind,f.options_json,f.retired,v.value_json FROM item_field_values v JOIN custom_fields f ON f.id=v.field_id JOIN items i ON i.id=v.item_id JOIN collections c ON c.id=i.collection_id WHERE c.owner_id=? ORDER BY f.name COLLATE NOCASE,f.id`, uid)
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	for rows.Next() {
		var iid, options, value string
		var field transferField
		if err = rows.Scan(&iid, &field.Name, &field.Kind, &options, &field.Retired, &value); err != nil {
			break
		}
		if err = json.Unmarshal([]byte(options), &field.Options); err != nil || !json.Valid([]byte(value)) {
			if err == nil {
				err = errors.New("invalid field value")
			}
			break
		}
		field.Value = json.RawMessage(value)
		fieldsByItem[iid] = append(fieldsByItem[iid], field)
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	rows, err = tx.QueryContext(r.Context(), itemSelect+where+` ORDER BY `+order+` LIMIT 10001`, args...)
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	records := []transferRecord{}
	for rows.Next() {
		item, scanErr := scanItem(rows)
		if scanErr != nil {
			err = scanErr
			break
		}
		quantity := item.Quantity
		cost := item.Cost
		if item.Remaining > 0 {
			quantity = item.Remaining
			basisUnits := item.Quantity - item.Transferred
			if basisUnits < item.Remaining || basisUnits <= 0 {
				err = errors.New("invalid remaining stock")
				break
			}
			if cost != nil && item.Remaining < basisUnits {
				amount := *cost * int64(item.Remaining) / int64(basisUnits)
				cost = &amount
			}
		}
		records = append(records, transferRecord{Title: item.Title, Kind: item.Kind, Condition: item.Condition, Status: item.Status, Quantity: quantity, SKU: item.SKU, Currency: item.Currency, AskingPrice: item.AskingPrice, Cost: cost, Location: nodes[item.LocationID].name, LocationPath: locationPathsByID[item.LocationID], Notes: item.Notes, Details: item.Details, Archived: item.ArchivedAt != nil, Tags: tagsByItem[item.ID], CustomFields: fieldsByItem[item.ID]})
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err == nil {
		err = tx.Commit()
	}
	if err != nil {
		fail(w, 500, "export unavailable")
		return
	}
	if len(records) > 10000 {
		fail(w, 413, "narrow the filters to export at most 10,000 items")
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="shoal-inventory.`+format+`"`)
	if format == "json" {
		jsonOut(w, 200, struct {
			Format string           `json:"format"`
			Items  []transferRecord `json:"items"`
		}{"shoal-items-v1", records})
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	writer := csv.NewWriter(w)
	_ = writer.Write(append(append([]string{}, transferColumns...), "_shoal_csv"))
	for _, record := range records {
		details, _ := json.Marshal(record.Details)
		tags, _ := json.Marshal(record.Tags)
		fields, _ := json.Marshal(record.CustomFields)
		path, _ := json.Marshal(record.LocationPath)
		values := []string{record.Title, record.Kind, record.Condition, record.Status, strconv.Itoa(record.Quantity), record.SKU, record.Currency, csvMoney(record.AskingPrice), csvMoney(record.Cost), record.Location, record.Notes, string(details), strconv.FormatBool(record.Archived), string(tags), string(fields), string(path)}
		for index := range values {
			values[index] = spreadsheetText(values[index])
		}
		values = append(values, "1")
		if writer.Write(values) != nil {
			return
		}
	}
	writer.Flush()
}
