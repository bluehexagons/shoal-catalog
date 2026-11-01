package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func tradeRequest(item Item) map[string]any {
	return map[string]any{"id": "11111111-1111-4111-8111-111111111111", "tradeDate": "2026-10-31", "counterparty": "Friend", "currency": "USD", "cashPaidMinor": 100, "cashReceivedMinor": 0, "outgoing": []map[string]any{{"itemId": item.ID, "quantity": 1, "expectedRemaining": item.Remaining}}, "incoming": []map[string]any{{"collectionId": item.CollectionID, "title": "Received card", "kind": "Trading card", "quantity": 2}}}
}
func reverseTradeCall(t *testing.T, s *Server, id, reason string, want int) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"reason": reason})
	w := callItem(s, s.reverseTrade, "POST", "/", id, string(body))
	if w.Code != want {
		t.Fatal(w.Code, w.Body.String())
	}
}
func getTrade(t *testing.T, s *Server, id string) Trade {
	t.Helper()
	w := callItem(s, s.trade, "GET", "/", id, "")
	var trade Trade
	if err := json.Unmarshal(w.Body.Bytes(), &trade); err != nil || w.Code != 200 {
		t.Fatal(w.Code, w.Body.String(), err)
	}
	return trade
}
func TestTradeAtomicRetryStockAndReverse(t *testing.T) {
	s, item := historyItem(t)
	input := tradeRequest(item)
	improvementCall(t, s, s.trades, "POST", "/", input, 201)
	improvementCall(t, s, s.trades, "POST", "/", input, 200)
	id := input["id"].(string)
	trade := getTrade(t, s, id)
	if len(trade.Outgoing) != 1 || len(trade.Incoming) != 1 || itemValue(t, s, item.ID).Remaining != 2 || itemValue(t, s, trade.Incoming[0].ItemID).Remaining != 2 {
		t.Fatal(trade)
	}
	// Ordinary item and bulk edits must never recreate traded units.
	source := itemValue(t, s, item.ID)
	body, _ := json.Marshal(source)
	if w := callItem(s, s.item, "PUT", "/", item.ID, string(body)); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID}, "status": "available"}, 200)
	if itemValue(t, s, item.ID).Remaining != 2 {
		t.Fatal("edit recreated traded stock")
	}
	changed := tradeRequest(item)
	changed["counterparty"] = "Other"
	improvementCall(t, s, s.trades, "POST", "/", changed, 409)
	receivedID := trade.Incoming[0].ItemID
	// A later sale blocks reversal; reversing that sale permits the trade reversal.
	saleID := "22222222-2222-4222-8222-222222222222"
	if w := callItem(s, s.sales, "POST", "/", receivedID, `{"id":"`+saleID+`","quantity":1,"grossMinor":100,"currency":"USD"}`); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	reverseTradeCall(t, s, id, "Changed mind", 409)
	if itemValue(t, s, item.ID).Remaining != 2 {
		t.Fatal("failed reversal changed outgoing stock")
	}
	req := featureRequest("POST", "/", []byte(`{"reason":"Return"}`))
	req.SetPathValue("id", receivedID)
	req.SetPathValue("saleId", saleID)
	w := httptest.NewRecorder()
	s.reverseSale(w, req)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	reverseTradeCall(t, s, id, "Changed mind", 200)
	reverseTradeCall(t, s, id, "Changed mind", 200)
	reverseTradeCall(t, s, id, "Different", 409)
	if itemValue(t, s, item.ID).Remaining != 3 || itemValue(t, s, receivedID).ArchivedAt == nil {
		t.Fatal("reversal stock incorrect")
	}
	if w = callItem(s, s.restoreItem, "POST", "/", receivedID, ""); w.Code != 409 {
		t.Fatal("returned item could be restored", w.Code, w.Body.String())
	}
	if getTrade(t, s, id).ReversedAt == "" {
		t.Fatal("reversal missing")
	}
}
func TestTradeRollbackOwnershipAndSaleReversal(t *testing.T) {
	s, item := historyItem(t)
	bad := tradeRequest(item)
	bad["incoming"] = []map[string]any{{"collectionId": "foreign", "title": "Bad", "kind": "Other", "quantity": 1}}
	improvementCall(t, s, s.trades, "POST", "/", bad, 404)
	if itemValue(t, s, item.ID).Remaining != 3 {
		t.Fatal("partial trade committed")
	}
	var count int
	s.db.QueryRow(`SELECT count(*) FROM trades`).Scan(&count)
	if count != 0 {
		t.Fatal("failed trade persisted")
	}
	saleID := "22222222-2222-4222-8222-222222222222"
	if w := callItem(s, s.sales, "POST", "/", item.ID, `{"id":"`+saleID+`","quantity":1,"grossMinor":100,"currency":"USD"}`); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	current := itemValue(t, s, item.ID)
	input := tradeRequest(current)
	input["outgoing"] = []map[string]any{{"itemId": item.ID, "quantity": 2, "expectedRemaining": 2}}
	improvementCall(t, s, s.trades, "POST", "/", input, 201)
	if got := itemValue(t, s, item.ID); got.Remaining != 0 || got.Status != "traded" {
		t.Fatal(got)
	}
	req := featureRequest("POST", "/", []byte(`{"reason":"Refund"}`))
	req.SetPathValue("id", item.ID)
	req.SetPathValue("saleId", saleID)
	w := httptest.NewRecorder()
	s.reverseSale(w, req)
	if w.Code != 200 || itemValue(t, s, item.ID).Remaining != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
	reverseTradeCall(t, s, input["id"].(string), "Undo", 200)
	if itemValue(t, s, item.ID).Remaining != 3 {
		t.Fatal("stock wrong after reversals")
	}
}
func TestTradeArchiveImportRemapsAndReverses(t *testing.T) {
	s, item := historyItem(t)
	input := tradeRequest(item)
	improvementCall(t, s, s.trades, "POST", "/", input, 201)
	archive := httptest.NewRecorder()
	s.archive(archive, featureRequest("GET", "/", nil))
	if archive.Code != 200 {
		t.Fatal(archive.Code)
	}
	path := filepath.Join(t.TempDir(), "archive.zip")
	if err := os.WriteFile(path, archive.Body.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	restored := filepath.Join(t.TempDir(), "restore")
	if err := Restore(restored, path); err != nil {
		t.Fatal(err)
	}
	target := featureServer(t)
	if _, err := target.mergeArchive(context.Background(), restored, "u"); err != nil {
		t.Fatal(err)
	}
	var id string
	if err := target.db.QueryRow(`SELECT id FROM trades`).Scan(&id); err != nil || id == input["id"] {
		t.Fatal(id, err)
	}
	trade := getTrade(t, target, id)
	if len(trade.Outgoing) != 1 || len(trade.Incoming) != 1 || trade.Outgoing[0].ItemID == item.ID {
		t.Fatal(trade)
	}
	reverseTradeCall(t, target, id, "Returned", 200)
	if itemValue(t, target, trade.Outgoing[0].ItemID).Remaining != 3 || itemValue(t, target, trade.Incoming[0].ItemID).ArchivedAt == nil {
		t.Fatal("imported reversal wrong")
	}
	var event string
	target.db.QueryRow(`SELECT detail FROM events WHERE type='trade given'`).Scan(&event)
	if !bytes.Equal([]byte(event), []byte(id)) {
		t.Fatal("trade event reference not remapped", event)
	}
	if w := callItem(target, target.restoreItem, "POST", "/", trade.Incoming[0].ItemID, ""); w.Code != 409 {
		t.Fatal(w.Code, w.Body.String())
	}
	if strings.TrimSpace(trade.Counterparty) != "Friend" {
		t.Fatal(trade)
	}
}

func TestTradeConcurrentStockAndBadInput(t *testing.T) {
	s, item := historyItem(t)
	for _, bad := range []map[string]any{
		{"id": "invalid", "tradeDate": "2026-10-31", "currency": "USD"},
		{"id": "33333333-3333-4333-8333-333333333333", "tradeDate": "2026-02-30", "currency": "USD", "cashPaidMinor": 1, "cashReceivedMinor": 1},
	} {
		improvementCall(t, s, s.trades, "POST", "/", bad, 400)
	}
	first := tradeRequest(item)
	first["outgoing"] = []map[string]any{{"itemId": item.ID, "quantity": 3, "expectedRemaining": 3}}
	second := tradeRequest(item)
	second["id"] = "33333333-3333-4333-8333-333333333333"
	second["outgoing"] = []map[string]any{{"itemId": item.ID, "quantity": 3, "expectedRemaining": 3}}
	results := make(chan int, 2)
	for _, input := range []map[string]any{first, second} {
		go func(input map[string]any) {
			body, _ := json.Marshal(input)
			w := httptest.NewRecorder()
			s.trades(w, featureRequest("POST", "/", body))
			results <- w.Code
		}(input)
	}
	a, b := <-results, <-results
	if !((a == 201 && b == 409) || (a == 409 && b == 201)) {
		t.Fatalf("concurrent statuses %d %d", a, b)
	}
	if got := itemValue(t, s, item.ID); got.Remaining != 0 || got.Status != "traded" {
		t.Fatal(got)
	}
	var n int
	if err := s.db.QueryRow(`SELECT count(*) FROM trades`).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
