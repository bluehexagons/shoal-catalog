package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http/httptest"
	"strings"
	"testing"
)

// Interleave another committed write after the handler's initial lookup but
// before it decodes the request, without relying on goroutine timing.
type interleavedBody struct {
	*bytes.Reader
	beforeRead func()
}

func (b *interleavedBody) Read(p []byte) (int, error) {
	if b.beforeRead != nil {
		callback := b.beforeRead
		b.beforeRead = nil
		callback()
	}
	return b.Reader.Read(p)
}

func TestSetupValidatesNormalizedUsername(t *testing.T) {
	for _, name := range []string{"   ", " ab ", "bad\tname", "bad\nname"} {
		t.Run(name, func(t *testing.T) {
			s := featureServer(t)
			s.bootstrap = "setup-token"
			if _, err := s.db.Exec(`DELETE FROM sessions; DELETE FROM users`); err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(map[string]string{"username": name, "password": "valid-password-123", "token": s.bootstrap})
			response := httptest.NewRecorder()
			s.setup(response, featureRequest("POST", "/api/setup", body))
			var count int
			if err := s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&count); err != nil || count != 0 || response.Code != 400 {
				t.Fatalf("invalid name created owner: status=%d users=%d err=%v", response.Code, count, err)
			}
		})
	}
	s := featureServer(t)
	s.bootstrap = "setup-token"
	if _, err := s.db.Exec(`DELETE FROM sessions; DELETE FROM users`); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	s.setup(response, featureRequest("POST", "/api/setup", []byte(`{"username":" owner ","password":"valid-password-123","token":"setup-token"}`)))
	if response.Code != 201 {
		t.Fatalf("setup: %d %s", response.Code, response.Body.String())
	}
	var name string
	if err := s.db.QueryRow(`SELECT username FROM users`).Scan(&name); err != nil || name != "owner" || !strings.Contains(response.Body.String(), `"username":"owner"`) {
		t.Fatalf("username not normalized: %q %v %s", name, err, response.Body.String())
	}
}

func TestSetupPasswordLengthByEdition(t *testing.T) {
	for _, tc := range []struct {
		name     string
		local    bool
		password string
		want     int
	}{
		{name: "hosted rejects eight", password: "tidepool", want: 400},
		{name: "hosted accepts twelve", password: "coral-garden", want: 201},
		{name: "browser rejects seven", local: true, password: "seasalt", want: 400},
		{name: "browser accepts eight", local: true, password: "tidepool", want: 201},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := featureServer(t)
			s.bootstrap, s.local = "setup-token", tc.local
			if _, err := s.db.Exec(`DELETE FROM sessions; DELETE FROM users`); err != nil {
				t.Fatal(err)
			}
			body, _ := json.Marshal(map[string]string{
				"username": "owner", "password": tc.password, "token": s.bootstrap,
			})
			response := httptest.NewRecorder()
			s.setup(response, featureRequest("POST", "/api/setup", body))
			if response.Code != tc.want {
				t.Fatalf("setup returned %d, want %d: %s", response.Code, tc.want, response.Body.String())
			}
		})
	}
}

func TestAccountThemeDoesNotOverwriteConcurrentCredentials(t *testing.T) {
	s := featureServer(t)
	newHash := passwordHash("new-password-123")
	r := featureRequest("PATCH", "/api/account", []byte(`{"theme":"dark"}`))
	r.Body = io.NopCloser(&interleavedBody{Reader: bytes.NewReader([]byte(`{"theme":"dark"}`)), beforeRead: func() {
		if _, err := s.db.Exec(`UPDATE users SET username='renamed-owner',password_hash=? WHERE id='u'`, newHash); err != nil {
			t.Fatal(err)
		}
	}})
	response := httptest.NewRecorder()
	s.account(response, r)
	var name, stored, theme string
	if err := s.db.QueryRow(`SELECT username,password_hash,theme FROM users WHERE id='u'`).Scan(&name, &stored, &theme); err != nil || response.Code != 200 || name != "renamed-owner" || stored != newHash || theme != "dark" {
		t.Fatalf("credentials overwritten: status=%d name=%q theme=%q err=%v", response.Code, name, theme, err)
	}
}

func TestListingRechecksAvailabilityAfterConcurrentSaleOrArchive(t *testing.T) {
	for _, change := range []string{"status='sold',remaining_quantity=0", "archived_at='2026-10-12T00:00:00Z'"} {
		t.Run(change, func(t *testing.T) {
			s := featureServer(t)
			if _, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
				INSERT INTO items(id,collection_id,title,kind,remaining_quantity,created_at) VALUES('i','c','Card','Trading card',1,'2026-01-01T00:00:00Z')`); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(`INSERT INTO photos(id,item_id,object_hash,name,mime,created_at) VALUES('aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa','i',?,'front.jpg','image/jpeg','2026-01-01T00:00:00Z')`, strings.Repeat("a", 64)); err != nil {
				t.Fatal(err)
			}
			body := []byte(`{"title":"Card","priceMinor":100,"currency":"USD","channel":"Shop","state":"posted","photoIds":["aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"]}`)
			r := featureRequest("PUT", "/api/items/i/listing", body)
			r.SetPathValue("id", "i")
			r.Body = io.NopCloser(&interleavedBody{Reader: bytes.NewReader(body), beforeRead: func() {
				if _, err := s.db.Exec(`UPDATE items SET ` + change + ` WHERE id='i'`); err != nil {
					t.Fatal(err)
				}
			}})
			response := httptest.NewRecorder()
			s.listing(response, r)
			var count int
			if err := s.db.QueryRow(`SELECT count(*) FROM listings`).Scan(&count); err != nil || count != 0 || (response.Code != 400 && response.Code != 409) {
				t.Fatalf("unavailable item posted: status=%d listings=%d err=%v", response.Code, count, err)
			}
		})
	}
}

func TestLoginLimitsFailuresAcrossUsernames(t *testing.T) {
	s := featureServer(t)
	for attempt := 0; attempt < 10; attempt++ {
		body, _ := json.Marshal(map[string]string{"username": strings.Repeat("x", attempt+1), "password": "incorrect-password"})
		response := httptest.NewRecorder()
		s.login(response, featureRequest("POST", "/api/login", body))
		if response.Code != 401 {
			t.Fatalf("attempt %d: %d", attempt, response.Code)
		}
	}
	response := httptest.NewRecorder()
	s.login(response, featureRequest("POST", "/api/login", []byte(`{"username":"owner","password":"old-password-123"}`)))
	if response.Code != 429 {
		t.Fatalf("changing username bypassed failure limit: %d", response.Code)
	}
}

func TestLoginRejectsExcessPasswordWorkAndRecovers(t *testing.T) {
	s := featureServer(t)
	if !s.beginPasswordWork() || !s.beginPasswordWork() {
		t.Fatal("could not reserve password jobs")
	}
	defer s.endPasswordWork()
	response := httptest.NewRecorder()
	s.login(response, featureRequest("POST", "/api/login", []byte(`{"username":"owner","password":"old-password-123"}`)))
	if response.Code != 429 || len(response.Result().Cookies()) != 0 {
		t.Fatalf("excess authentication admitted: %d", response.Code)
	}
	s.endPasswordWork()
	response = httptest.NewRecorder()
	s.login(response, featureRequest("POST", "/api/login", []byte(`{"username":" owner ","password":"old-password-123"}`)))
	if response.Code != 200 || len(response.Result().Cookies()) != 1 {
		t.Fatalf("authentication did not recover: %d %s", response.Code, response.Body.String())
	}
}

func TestCollectionDoesNotHideUnreadableRecords(t *testing.T) {
	s := featureServer(t)
	if _, err := s.db.Exec(`INSERT INTO collections VALUES('c','u','Cards','','2026-01-01T00:00:00Z');
		INSERT INTO items(id,collection_id,title,kind,created_at,details_json) VALUES('i','c','Card','Trading card','2026-01-01T00:00:00Z','invalid JSON')`); err != nil {
		t.Fatal(err)
	}
	response := httptest.NewRecorder()
	r := featureRequest("GET", "/api/collections/c/items", nil)
	r.SetPathValue("id", "c")
	s.items(response, r)
	if response.Code != 500 {
		t.Fatalf("unreadable item silently disappeared: %d %s", response.Code, response.Body.String())
	}
}

func TestPasswordChangeRejectsInFlightOldCredentials(t *testing.T) {
	s := featureServer(t)
	var prior string
	if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id='u'`).Scan(&prior); err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(prior, "old-password-123") {
		t.Fatal("old credentials could not be verified")
	}
	changed := httptest.NewRecorder()
	s.account(changed, featureRequest("PATCH", "/api/account", []byte(`{"currentPassword":"old-password-123","newPassword":"new-password-123"}`)))
	if changed.Code != 200 {
		t.Fatalf("password change: %d %s", changed.Code, changed.Body.String())
	}
	response := httptest.NewRecorder()
	err := s.createSession(response, featureRequest("POST", "/api/login", nil), "u", prior)
	if !errors.Is(err, errCredentialsChanged) || len(response.Result().Cookies()) != 0 {
		t.Fatalf("old credentials created a session after password change: %v", err)
	}
	var count int
	if err := s.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("unexpected sessions after password change: %d %v", count, err)
	}
}
