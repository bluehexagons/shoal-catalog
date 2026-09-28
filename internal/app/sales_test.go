package app

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestSalesConsumeStockExactlyOnce(t *testing.T) {
	s := featureServer(t)
	_, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
		INSERT INTO items(id,collection_id,title,kind,status,quantity,remaining_quantity,created_at,cost_minor) VALUES('i','c','Card lot','Trading card','available',3,3,'2026-01-01T00:00:00Z',900);
		INSERT INTO listings(id,item_id,title,state,created_at,updated_at) VALUES('l','i','Card lot','posted','2026-01-01T00:00:00Z','2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	request := func(body string) (int, Sale) {
		t.Helper()
		response := httptest.NewRecorder()
		r := featureRequest("POST", "/api/items/i/sales", []byte(body))
		r.SetPathValue("id", "i")
		s.sales(response, r)
		var sale Sale
		if response.Code < 300 {
			if err := json.Unmarshal(response.Body.Bytes(), &sale); err != nil {
				t.Fatal(err)
			}
		}
		return response.Code, sale
	}
	first := `{"id":"11111111-1111-4111-8111-111111111111","quantity":2,"grossMinor":3000,"feesMinor":250,"shippingMinor":500,"costBasisMinor":600,"currency":"USD","channel":"Shop"}`
	code, sale := request(first)
	if code != 201 || sale.NetMinor != 2250 || sale.ResultMinor == nil || *sale.ResultMinor != 1650 {
		t.Fatalf("first sale: %d %+v", code, sale)
	}
	code, retried := request(first)
	if code != 200 || retried.ID != sale.ID {
		t.Fatalf("retry: %d %+v", code, retried)
	}
	code, _ = request(`{"id":"11111111-1111-4111-8111-111111111111","quantity":1,"grossMinor":3000,"feesMinor":250,"shippingMinor":500,"costBasisMinor":600,"currency":"USD","channel":"Shop"}`)
	if code != 409 {
		t.Fatalf("changed retry: %d", code)
	}
	code, _ = request(`{"id":"22222222-2222-4222-8222-222222222222","quantity":2,"grossMinor":1000,"currency":"USD"}`)
	if code != 409 {
		t.Fatalf("oversell: %d", code)
	}
	var remaining, total, count int
	var status, listing string
	if err := s.db.QueryRow(`SELECT remaining_quantity,quantity,status FROM items WHERE id='i'`).Scan(&remaining, &total, &status); err != nil || remaining != 1 || total != 3 || status != "available" {
		t.Fatalf("partial stock: %d/%d %s %v", remaining, total, status, err)
	}
	code, _ = request(`{"id":"33333333-3333-4333-8333-333333333333","quantity":1,"grossMinor":1500,"currency":"USD"}`)
	if code != 201 {
		t.Fatalf("final sale: %d", code)
	}
	if err := s.db.QueryRow(`SELECT remaining_quantity,status FROM items WHERE id='i'`).Scan(&remaining, &status); err != nil || remaining != 0 || status != "sold" {
		t.Fatalf("final stock: %d %s %v", remaining, status, err)
	}
	if err := s.db.QueryRow(`SELECT state FROM listings WHERE item_id='i'`).Scan(&listing); err != nil || listing != "ended" {
		t.Fatalf("listing state: %s %v", listing, err)
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM sales WHERE item_id='i'`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("sale count: %d %v", count, err)
	}
	code, _ = request(`{"id":"33333333-3333-4333-8333-333333333333","quantity":1,"grossMinor":1500,"currency":"USD"}`)
	if code != 200 {
		t.Fatalf("final retry: %d", code)
	}
}

func TestSalesStayWithinOwner(t *testing.T) {
	s := featureServer(t)
	_, err := s.db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('other','other','hash');
		INSERT INTO collections VALUES('c','other','Private','','2026-01-01T00:00:00Z');
		INSERT INTO items(id,collection_id,title,kind,remaining_quantity,created_at) VALUES('i','c','Private card','Trading card',1,'2026-01-01T00:00:00Z')`)
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "POST"} {
		response := httptest.NewRecorder()
		r := featureRequest(method, "/api/items/i/sales", []byte(`{}`))
		r.SetPathValue("id", "i")
		s.sales(response, r)
		if response.Code != 404 {
			t.Fatalf("%s foreign sale: %d", method, response.Code)
		}
	}
}
