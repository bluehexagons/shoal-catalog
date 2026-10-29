package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"mime/multipart"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBatchPhotosAtomicAndThumbnail(t *testing.T) {
	s, item := historyItem(t)
	var img bytes.Buffer
	png.Encode(&img, image.NewNRGBA(image.Rect(0, 0, 1200, 600)))
	upload := func(bad bool) *httptest.ResponseRecorder {
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for _, name := range []string{"front.png", "back.png"} {
			part, _ := form.CreateFormFile("photos", name)
			if bad && name == "back.png" {
				part.Write([]byte("invalid"))
			} else {
				part.Write(img.Bytes())
			}
		}
		form.Close()
		r := featureRequest("POST", "/", body.Bytes())
		r.SetPathValue("id", item.ID)
		r.Header.Set("Content-Type", form.FormDataContentType())
		w := httptest.NewRecorder()
		s.upload(w, r)
		return w
	}
	if w := upload(true); w.Code != 415 {
		t.Fatal(w.Code, w.Body.String())
	}
	if len(itemValue(t, s, item.ID).Photos) != 0 {
		t.Fatal("partial batch attached")
	}
	if w := upload(false); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	got := itemValue(t, s, item.ID)
	if len(got.Photos) != 2 {
		t.Fatal(got.Photos)
	}
	w := callItem(s, s.photo, "GET", "/?thumb=1", got.Photos[0].ID, "")
	cfg, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes()))
	if err != nil || cfg.Width != 320 || cfg.Height != 160 {
		t.Fatal(cfg, err, w.Code)
	}
	original := callItem(s, s.photo, "GET", "/?download=1", got.Photos[0].ID, "")
	if !bytes.Equal(original.Body.Bytes(), img.Bytes()) {
		t.Fatal("original changed")
	}
}
func TestSavedViewsAndMissingQueues(t *testing.T) {
	s, item := historyItem(t)
	improvementCall(t, s, s.savedViews, "POST", "/", map[string]any{"name": "Queue", "filters": map[string]string{"missing": "photos", "collection": item.CollectionID}}, 201)
	w := improvementCall(t, s, s.savedViews, "GET", "/", nil, 200)
	if !strings.Contains(w.Body.String(), "Queue") {
		t.Fatal(w.Body.String())
	}
	for _, missing := range []string{"photos", "price", "location"} {
		w = improvementCall(t, s, s.inventory, "GET", "/?missing="+missing, nil, 200)
		var page inventoryPage
		json.Unmarshal(w.Body.Bytes(), &page)
		if page.Total != 1 {
			t.Fatal(missing, w.Body.String())
		}
	}
	improvementCall(t, s, s.savedViews, "POST", "/", map[string]any{"name": "Bad", "filters": map[string]string{"offset": "50"}}, 400)
	seedPhoto(t, s, item.ID, "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
	w = improvementCall(t, s, s.inventory, "GET", "/?missing=photos", nil, 200)
	if !strings.Contains(w.Body.String(), `"total":0`) {
		t.Fatal(w.Body.String())
	}
}

func TestLedgerCurrencyTotalsReversalsDatesAndCSV(t *testing.T) {
	s, item := historyItem(t)
	for _, sale := range []struct {
		id, currency, date, channel string
		cost                        any
		gross                       int
	}{
		{"known", "USD", "2026-10-27T12:00:00Z", "=market", int64(40), 100},
		{"unknown", "USD", "2026-10-28T23:59:59Z", "local", nil, 200},
		{"reversed", "USD", "2026-10-28T14:00:00Z", "local", int64(999), 999},
		{"cad", "CAD", "2026-10-28T14:00:00Z", "local", int64(50), 300},
		{"future", "USD", "2026-10-29T00:00:00Z", "local", nil, 900},
	} {
		_, err := s.db.Exec(`INSERT INTO sales(id,item_id,quantity,gross_minor,fees_minor,shipping_minor,cost_basis_minor,currency,channel,sold_at,created_at) VALUES(?,?,1,?,10,5,?,?,?,?,?)`, sale.id, item.ID, sale.gross, sale.cost, sale.currency, sale.channel, sale.date, sale.date)
		if err != nil {
			t.Fatal(err)
		}
	}
	s.db.Exec(`INSERT INTO sale_reversals VALUES('reversed','returned','2026-10-28T16:00:00Z')`)
	w := improvementCall(t, s, s.ledger, "GET", "/?from=2026-10-27&to=2026-10-28", nil, 200)
	var page struct {
		salesPage
		Totals []ledgerTotal
	}
	if json.Unmarshal(w.Body.Bytes(), &page) != nil || page.Total != 4 || len(page.Totals) != 2 {
		t.Fatal(w.Body.String())
	}
	usd := page.Totals[1]
	if usd.Currency != "USD" || usd.Gross != 300 || usd.Net != 270 || usd.KnownCost != 40 || usd.KnownResult != 45 || usd.UnknownCosts != 1 || usd.Reversed != 1 {
		t.Fatalf("totals: %+v", usd)
	}
	csv := improvementCall(t, s, s.ledger, "GET", "/?to=2026-10-28&format=csv", nil, 200).Body.String()
	if !strings.Contains(csv, ",-15,reversed,") || !strings.Contains(csv, "'=market") || !strings.Contains(csv, "reversed") || strings.Contains(csv, "future") {
		t.Fatal(csv)
	}
	improvementCall(t, s, s.ledger, "GET", "/?from=2026-02-30", nil, 400)
	improvementCall(t, s, s.ledger, "GET", "/?from=2026-10-28&to=2026-10-27", nil, 400)
}
func TestPrintSelectionAndPrivateQR(t *testing.T) {
	s, item := historyItem(t)
	w := improvementCall(t, s, s.printItems, "POST", "/", map[string]any{"ids": []string{item.ID}}, 200)
	if !strings.Contains(w.Body.String(), item.Title) {
		t.Fatal(w.Body.String())
	}
	improvementCall(t, s, s.printItems, "POST", "/", map[string]any{"ids": []string{item.ID, "foreign"}}, 404)
	w = callItem(s, s.qrCode, "GET", "/api/items/"+item.ID+"/qr", item.ID, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal(w.Code, w.Body.String())
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(w.Body.Bytes())); err != nil {
		t.Fatal(err)
	}
	w = callItem(s, s.auth(s.qrCode), "GET", "/api/items/foreign/qr", "foreign", "")
	if w.Code != 404 {
		t.Fatal(w.Code)
	}
}
