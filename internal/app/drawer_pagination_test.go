package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDrawerPagesReachOlderSalesAndRelatedCopies(t *testing.T) {
	s := featureServer(t)
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
 INSERT INTO collections VALUES('other','u','Other','','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	tx, err := s.db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	for i := 0; i <= 205; i++ {
		if _, err = tx.Exec(`INSERT INTO items(id,collection_id,family_id,title,kind,quantity,remaining_quantity,created_at) VALUES(?,'c','i000',?,'Trading card',1,1,'2026-01-01T00:00:00Z')`, fmt.Sprintf("i%03d", i), fmt.Sprintf("Copy %03d", i)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 205; i++ {
		if _, err = tx.Exec(`INSERT INTO sales(id,item_id,quantity,gross_minor,currency,sold_at,created_at) VALUES(?,'i000',1,100,'USD','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`, fmt.Sprintf("%08d-1111-4111-8111-111111111111", i)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = tx.Exec(`UPDATE items SET quantity=205,remaining_quantity=0,status='sold' WHERE id='i000';
 INSERT INTO items(id,collection_id,family_id,title,kind,created_at,archived_at) VALUES('archived','c','i000','Archived','Trading card','2026-01-01','2026-01-02');
 INSERT INTO items(id,collection_id,family_id,title,kind,created_at) VALUES('elsewhere','other','i000','Elsewhere','Trading card','2026-01-01')`); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(); err != nil {
		t.Fatal(err)
	}
	salesSeen, copiesSeen := map[string]bool{}, map[string]bool{}
	var oldest string
	for offset := 0; offset < 205; offset += 50 {
		path := fmt.Sprintf("/?limit=50&offset=%d", offset)
		response := callItem(s, s.sales, "GET", path, "i000", "")
		var sales salesPage
		if err = json.Unmarshal(response.Body.Bytes(), &sales); err != nil || response.Code != 200 || sales.Total != 205 || sales.Offset != offset || sales.Limit != 50 {
			t.Fatalf("sales page: %d %s %v", response.Code, response.Body.String(), err)
		}
		response = callItem(s, s.relatedItems, "GET", path, "i000", "")
		var copies inventoryPage
		if err = json.Unmarshal(response.Body.Bytes(), &copies); err != nil || response.Code != 200 || copies.Total != 205 || copies.Offset != offset || copies.Limit != 50 {
			t.Fatalf("related page: %d %s %v", response.Code, response.Body.String(), err)
		}
		want := min(50, 205-offset)
		if len(sales.Sales) != want || len(copies.Items) != want {
			t.Fatalf("page lengths: sales %d copies %d want %d", len(sales.Sales), len(copies.Items), want)
		}
		for _, sale := range sales.Sales {
			if salesSeen[sale.ID] {
				t.Fatal("duplicate sale across pages")
			}
			salesSeen[sale.ID] = true
			oldest = sale.ID
		}
		for _, copy := range copies.Items {
			if copiesSeen[copy.ID] || copy.ID == "i000" || copy.ID == "archived" || copy.ID == "elsewhere" {
				t.Fatalf("unexpected related copy %s", copy.ID)
			}
			copiesSeen[copy.ID] = true
		}
	}
	if len(salesSeen) != 205 || len(copiesSeen) != 205 {
		t.Fatal("records omitted")
	}
	r := featureRequest("POST", "/", []byte(`{"reason":"Return of oldest sale"}`))
	r.SetPathValue("id", "i000")
	r.SetPathValue("saleId", oldest)
	w := httptest.NewRecorder()
	s.reverseSale(w, r)
	if w.Code != 200 || itemValue(t, s, "i000").Remaining != 1 {
		t.Fatalf("old sale reversal: %d %s", w.Code, w.Body.String())
	}
}

func TestDrawerPaginationRejectsInvalidBounds(t *testing.T) {
	s, item := historyItem(t)
	for name, handler := range map[string]http.HandlerFunc{"sales": s.sales, "related": s.relatedItems} {
		for _, query := range []string{"limit=0", "limit=101", "offset=-1", "offset=1000001", "offset=abc"} {
			response := callItem(s, handler, "GET", "/?"+query, item.ID, "")
			if response.Code != 400 {
				t.Fatalf("%s %s: %d", name, query, response.Code)
			}
		}
		response := callItem(s, handler, "GET", "/?offset=999", item.ID, "")
		if response.Code != 200 {
			t.Fatalf("%s empty page: %d", name, response.Code)
		}
	}
}
