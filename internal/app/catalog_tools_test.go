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
