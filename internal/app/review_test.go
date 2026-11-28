package app

import (
	"bytes"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http/httptest"
	"testing"
)

func TestPhotoUploadRequiresDecodablePixels(t *testing.T) {
	s, item := historyItem(t)
	pixels := image.NewRGBA(image.Rect(0, 0, 2, 3))
	var pngData, jpegData bytes.Buffer
	if err := png.Encode(&pngData, pixels); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&jpegData, pixels, nil); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		data []byte
		want int
	}{
		{"truncated.png", pngData.Bytes()[:33], 400},
		{"truncated.jpg", jpegData.Bytes()[:jpegData.Len()-10], 400},
		{"valid.png", pngData.Bytes(), 201},
		{"valid.jpg", jpegData.Bytes(), 201},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, _, err := image.DecodeConfig(bytes.NewReader(test.data)); err != nil {
				t.Fatalf("fixture must have a valid header: %v", err)
			}
			before := len(itemValue(t, s, item.ID).Photos)
			var body bytes.Buffer
			form := multipart.NewWriter(&body)
			part, err := form.CreateFormFile("photo", test.name)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = part.Write(test.data); err != nil {
				t.Fatal(err)
			}
			if err = form.Close(); err != nil {
				t.Fatal(err)
			}
			r := featureRequest("POST", "/", body.Bytes())
			r.SetPathValue("id", item.ID)
			r.Header.Set("Content-Type", form.FormDataContentType())
			w := httptest.NewRecorder()
			s.upload(w, r)
			if w.Code != test.want {
				t.Fatalf("upload: %d %s", w.Code, w.Body.String())
			}
			wantPhotos := before
			if test.want == 201 {
				wantPhotos++
				var photo Photo
				if err := json.Unmarshal(w.Body.Bytes(), &photo); err != nil {
					t.Fatal(err)
				}
				view := callItem(s, s.photo, "GET", "/?view=1", photo.ID, "")
				if view.Code != 200 {
					t.Fatalf("accepted photo view: %d %s", view.Code, view.Body.String())
				}
			}
			if len(itemValue(t, s, item.ID).Photos) != wantPhotos {
				t.Fatal("invalid photo was attached")
			}
		})
	}
}

func TestItemEditRejectsConcurrentArchive(t *testing.T) {
	s, item := historyItem(t)
	body, _ := json.Marshal(map[string]any{"title": "Changed", "kind": item.Kind, "status": "owned", "quantity": item.Quantity, "currency": "USD"})
	r := featureRequest("PUT", "/", body)
	r.SetPathValue("id", item.ID)
	r.Body = io.NopCloser(&interleavedBody{Reader: bytes.NewReader(body), beforeRead: func() {
		if _, err := s.db.Exec(`UPDATE items SET archived_at='2026-10-20T00:00:00Z' WHERE id=?`, item.ID); err != nil {
			t.Fatal(err)
		}
	}})
	w := httptest.NewRecorder()
	s.item(w, r)
	saved := itemValue(t, s, item.ID)
	if w.Code != 409 || saved.Title != item.Title {
		t.Fatalf("archived item edited: status=%d title=%q", w.Code, saved.Title)
	}
}

func TestPhotoUploadRejectsConcurrentArchive(t *testing.T) {
	s, item := historyItem(t)
	media := seedPhoto(t, s, item.ID, "existing-photo")
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	part, err := form.CreateFormFile("photo", "front.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = part.Write(media); err != nil {
		t.Fatal(err)
	}
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	r := featureRequest("POST", "/", body.Bytes())
	r.SetPathValue("id", item.ID)
	r.Header.Set("Content-Type", form.FormDataContentType())
	r.Body = io.NopCloser(&interleavedBody{Reader: bytes.NewReader(body.Bytes()), beforeRead: func() {
		if _, err := s.db.Exec(`UPDATE items SET archived_at='2026-10-20T00:00:00Z' WHERE id=?`, item.ID); err != nil {
			t.Fatal(err)
		}
	}})
	w := httptest.NewRecorder()
	s.upload(w, r)
	if w.Code != 409 || len(itemValue(t, s, item.ID).Photos) != 1 {
		t.Fatalf("photo attached after archive: %d %s", w.Code, w.Body.String())
	}
}

func TestBulkArchiveHandlesArchivedImportsAndRetries(t *testing.T) {
	s, item := historyItem(t)
	input := transferInput{RequestID: "review-mixed-import", CollectionID: "c", Format: "csv", Content: "title,archived\nCurrent,false\nArchived,true\n", Duplicates: "allow"}
	var preview transferPreview
	response := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
	if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil {
		t.Fatal(err)
	}
	input.Digest = preview.Digest
	response = improvementCall(t, s, s.importItems, "POST", "/", input, 200)
	var imported struct {
		IDs []string `json:"ids"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &imported); err != nil {
		t.Fatal(err)
	}
	for index, want := range []int{1, 0} {
		response = improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": imported.IDs, "archive": true}, 200)
		var result map[string]int
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result["changed"] != want {
			t.Fatalf("archive attempt %d: %s %v", index, response.Body.String(), err)
		}
	}
	for _, iid := range imported.IDs {
		if itemValue(t, s, iid).ArchivedAt == nil {
			t.Fatal("undo left current import")
		}
	}
	if itemValue(t, s, item.ID).ArchivedAt != nil {
		t.Fatal("undo touched unrelated item")
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": imported.IDs, "status": "available"}, 404)
}

func TestReversalRejectsManuallyChangedStock(t *testing.T) {
	s, item := historyItem(t)
	saleID := "33333333-3333-4333-8333-333333333333"
	response := callItem(s, s.sales, "POST", "/", item.ID, `{"id":"`+saleID+`","quantity":1,"grossMinor":100,"currency":"USD"}`)
	if response.Code != 201 {
		t.Fatal(response.Body.String())
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID}, "status": "sold"}, 200)
	reverse := func(want int) {
		r := featureRequest("POST", "/", []byte(`{"reason":"Mistake"}`))
		r.SetPathValue("id", item.ID)
		r.SetPathValue("saleId", saleID)
		w := httptest.NewRecorder()
		s.reverseSale(w, r)
		if w.Code != want {
			t.Fatalf("reverse: %d %s", w.Code, w.Body.String())
		}
	}
	reverse(409)
	if saved := itemValue(t, s, item.ID); saved.Remaining != 0 || saved.Status != "sold" {
		t.Fatal("rejected reversal changed stock")
	}
	improvementCall(t, s, s.bulkItems, "POST", "/", map[string]any{"ids": []string{item.ID}, "status": "owned"}, 200)
	reverse(200)
	if saved := itemValue(t, s, item.ID); saved.Remaining != 3 {
		t.Fatalf("restored stock: %d", saved.Remaining)
	}
}

func TestImportMixedSKUsUseSameDuplicateRulesAsExistingItems(t *testing.T) {
	s, _ := historyItem(t)
	for _, mode := range []string{"skip", "allow"} {
		input := transferInput{CollectionID: "c", Format: "csv", Content: "title,kind,sku\nUnique,Other,FIRST\nUnique,Other,\nUnique,Other,SECOND\nUnique,Other,\n", Duplicates: mode}
		var preview transferPreview
		response := improvementCall(t, s, s.previewItems, "POST", "/", input, 200)
		if err := json.Unmarshal(response.Body.Bytes(), &preview); err != nil {
			t.Fatal(err)
		}
		if preview.Duplicates != 2 || preview.Rows[1].Duplicate == "" || preview.Rows[2].Duplicate != "" || preview.Rows[3].Duplicate == "" {
			t.Fatalf("mixed-SKU preview: %s", response.Body.String())
		}
	}
}

func TestLocationRemovalPreservesMovementLabels(t *testing.T) {
	s, item := historyItem(t)
	if _, err := s.db.Exec(`INSERT INTO locations VALUES('old','c','Binder A'),('current','c','Binder B')`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE items SET location_id='current' WHERE id=?`, item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO events VALUES('move',?,'moved','old -> current','2026-01-01'),('from-none',?,'moved',' -> old','2026-01-01')`, item.ID, item.ID); err != nil {
		t.Fatal(err)
	}
	response := callItem(s, s.editLocation, "DELETE", "/", "old", "")
	if response.Code != 204 {
		t.Fatal(response.Body.String())
	}
	for eid, want := range map[string]string{"move": `{"from":"Binder A","to":"Binder B"}`, "from-none": `{"from":"No location","to":"Binder A"}`} {
		var kind, detail string
		if err := s.db.QueryRow(`SELECT type,detail FROM events WHERE id=?`, eid).Scan(&kind, &detail); err != nil || kind != "location changed" || detail != want {
			t.Fatalf("lost history: %s %s %v", kind, detail, err)
		}
	}
}
