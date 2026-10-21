package app

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
)

func TestRelatedCopiesKeepSeparateConditionAndHistory(t *testing.T) {
	s := featureServer(t)
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	create := func(body string) Item {
		t.Helper()
		response := httptest.NewRecorder()
		r := featureRequest("POST", "/api/collections/c/items", []byte(body))
		r.SetPathValue("id", "c")
		s.items(response, r)
		if response.Code != 201 {
			t.Fatalf("create: %d %s", response.Code, response.Body.String())
		}
		var item Item
		if err := json.Unmarshal(response.Body.Bytes(), &item); err != nil {
			t.Fatal(err)
		}
		return item
	}
	first := create(`{"title":"Charizard","kind":"Trading card","condition":"Near Mint","quantity":1,"notes":"First copy","details":{"set":"Base Set","cardNumber":"4/102","printRun":"Shadowless"}}`)
	second := create(`{"familyId":"` + first.FamilyID + `","title":"Charizard","kind":"Trading card","condition":"Played","quantity":1,"notes":"Second copy","details":{"set":"Base Set","cardNumber":"4/102","printRun":"Unlimited"}}`)
	if first.ID == second.ID || first.FamilyID != second.FamilyID {
		t.Fatalf("copy identity: %+v %+v", first, second)
	}
	response := httptest.NewRecorder()
	r := featureRequest("GET", "/api/items/"+second.ID+"/related", nil)
	r.SetPathValue("id", second.ID)
	s.relatedItems(response, r)
	var related inventoryPage
	if err := json.Unmarshal(response.Body.Bytes(), &related); err != nil || response.Code != 200 || related.Total != 1 || len(related.Items) != 1 {
		t.Fatalf("related copies: %d %s %v", response.Code, response.Body.String(), err)
	}
	for _, copy := range related.Items {
		want := first
		if copy.ID != want.ID || copy.Details["printRun"] != want.Details["printRun"] || copy.Notes != want.Notes || copy.Condition != want.Condition {
			t.Fatalf("related copy lost independent details: %+v", copy)
		}
	}
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('other','u','Other','','2026-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	invalid := httptest.NewRecorder()
	r = featureRequest("POST", "/api/collections/other/items", []byte(`{"familyId":"`+first.FamilyID+`","title":"Wrong collection","kind":"Trading card","quantity":1}`))
	r.SetPathValue("id", "other")
	s.items(invalid, r)
	if invalid.Code != 400 {
		t.Fatalf("cross-collection family accepted: %d", invalid.Code)
	}
}
