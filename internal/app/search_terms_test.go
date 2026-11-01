package app

import (
	"encoding/json"
	"testing"
)

func TestInventorySearchTermsAcrossFields(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`UPDATE items SET title='Blue Dragon',notes='Needs grading',details_json='{"edition":"First"}' WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		query string
		want  int
	}{
		{"blue+first+grading", 1},
		{"grading+blue", 1},
		{"blue+missing", 0},
		{"blue+%25", 0},
	} {
		w := improvementCall(t, s, s.inventory, "GET", "/?q="+test.query, nil, 200)
		var page inventoryPage
		if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil || page.Total != test.want {
			t.Fatalf("query %q: %s (%v)", test.query, w.Body.String(), err)
		}
	}
}
