package app

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestLocationHierarchyFilteringCyclesAndArchive(t *testing.T) {
	s, item := historyItem(t)
	create := func(name, parent string) Location {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"name": name, "parentId": parent})
		w := callItem(s, s.locations, "POST", "/", "c", string(body))
		if w.Code != 201 {
			t.Fatal(w.Code, w.Body.String())
		}
		var location Location
		if err := json.Unmarshal(w.Body.Bytes(), &location); err != nil {
			t.Fatal(err)
		}
		return location
	}
	binder := create("Binder A", "")
	page := create("Page 3", binder.ID)
	pocket := create("Pocket 4", page.ID)
	if _, err := s.db.Exec(`UPDATE items SET location_id=? WHERE id=?`, pocket.ID, item.ID); err != nil {
		t.Fatal(err)
	}
	w := callItem(s, s.locations, "GET", "/", "c", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Binder A / Page 3 / Pocket 4") {
		t.Fatal(w.Code, w.Body.String())
	}
	w = improvementCall(t, s, s.inventory, "GET", "/?location="+binder.ID, nil, 200)
	if !strings.Contains(w.Body.String(), `"total":1`) {
		t.Fatal(w.Body.String())
	}
	w = callItem(s, s.editLocation, "PATCH", "/", binder.ID, `{"name":"Binder A","parentId":"`+pocket.ID+`"}`)
	if w.Code != 400 {
		t.Fatal("cycle accepted", w.Code, w.Body.String())
	}
	w = callItem(s, s.editLocation, "DELETE", "/", binder.ID, "")
	if w.Code != 409 {
		t.Fatal("parent deleted", w.Code, w.Body.String())
	}
	target := featureServer(t)
	if _, err := target.mergeArchive(context.Background(), s.dataDir, "u"); err != nil {
		t.Fatal(err)
	}
	w = improvementCall(t, target, target.allLocations, "GET", "/", nil, 200)
	if !strings.Contains(w.Body.String(), "Binder A / Page 3 / Pocket 4") {
		t.Fatal("archive lost hierarchy", w.Body.String())
	}
}
