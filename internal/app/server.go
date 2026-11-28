package app

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const maxUpload = 10 << 20
const schemaVersion = 11
const hostedPasswordMin = 12
const browserPasswordMin = 8
const passwordMax = 256

var errCredentialsChanged = errors.New("credentials changed during sign in")

type Server struct {
	db                                    *sql.DB
	local                                 bool
	dataDir, publicURL, bootstrap, webDir string
	authMu                                sync.Mutex
	authFailures                          map[string]authFailure
	passwordWork                          chan struct{}
	photoMu                               sync.Mutex
}
type authFailure struct {
	Count int
	Until time.Time
}
type Item struct {
	SourceItemID string            `json:"sourceItemId"`
	Transferred  int               `json:"transferredQuantity"`
	ID           string            `json:"id"`
	CollectionID string            `json:"collectionId"`
	FamilyID     string            `json:"familyId"`
	Title        string            `json:"title"`
	Kind         string            `json:"kind"`
	Condition    string            `json:"condition"`
	Status       string            `json:"status"`
	LocationID   string            `json:"locationId"`
	Notes        string            `json:"notes"`
	Quantity     int               `json:"quantity"`
	Remaining    int               `json:"remainingQuantity"`
	CreatedAt    string            `json:"createdAt"`
	Photos       []Photo           `json:"photos"`
	Details      map[string]string `json:"details"`
	SKU          string            `json:"sku"`
	AskingPrice  *int64            `json:"askingPriceMinor"`
	Cost         *int64            `json:"costMinor"`
	Currency     string            `json:"currency"`
	ListingState string            `json:"listingState"`
	ArchivedAt   *string           `json:"archivedAt"`
}
type Photo struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	URL          string `json:"url"`
	Rotation     int    `json:"rotation"`
	ThumbnailURL string `json:"thumbnailUrl"`
}
type Collection struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Count       int    `json:"count"`
}
type Location struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	CollectionID string `json:"collectionId"`
	ParentID     string `json:"parentId"`
	Path         string `json:"path"`
}
type apiError struct {
	Error string `json:"error"`
}

func Run() error {
	dataDir := env("DATA_DIR", "./data")
	if err := os.MkdirAll(filepath.Join(dataDir, "objects"), 0700); err != nil {
		return err
	}
	lock, err := acquireDataLock(dataDir)
	if err != nil {
		return err
	}
	defer releaseDataLock(lock)
	db, err := openRuntimeDatabase(dataDir)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = migrate(db); err != nil {
		return err
	}
	token := os.Getenv("CARDHOARD_BOOTSTRAP_TOKEN")
	if path := os.Getenv("BOOTSTRAP_TOKEN_FILE"); path != "" {
		b, e := os.ReadFile(path)
		if e != nil {
			return e
		}
		token = strings.TrimSpace(string(b))
	}
	publicURL := os.Getenv("PUBLIC_URL")
	s := &Server{db: db, dataDir: dataDir, publicURL: publicURL, bootstrap: token, webDir: env("WEB_DIR", "frontend/dist")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(204)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		entryPath := filepath.Join(s.webDir, "index.html")
		if info, err := os.Stat(entryPath); err != nil || !info.Mode().IsRegular() {
			fail(w, 503, "web build unavailable")
			return
		}
		entry, err := os.Open(entryPath)
		if err != nil {
			fail(w, 503, "web build unavailable")
			return
		}
		entry.Close()
		if e := db.PingContext(r.Context()); e != nil {
			fail(w, 503, "database unavailable")
			return
		}
		probe, e := os.CreateTemp(dataDir, ".ready-*")
		if e != nil {
			fail(w, 503, "data directory is not writable")
			return
		}
		probe.Close()
		os.Remove(probe.Name())
		w.WriteHeader(204)
	})
	s.registerAPI(mux)
	mux.HandleFunc("/", s.frontend)
	addr := env("LISTEN_ADDR", "127.0.0.1:8080")
	log.Printf("Shoal Catalog listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: security(csrf(s, mux)), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 60 * time.Second}
	return srv.ListenAndServe()
}
func (s *Server) registerAPI(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/session", s.session)
	mux.HandleFunc("POST /api/setup", s.setup)
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.auth(s.logout))
	mux.HandleFunc("GET /api/account", s.auth(s.account))
	mux.HandleFunc("PATCH /api/account", s.auth(s.account))
	mux.HandleFunc("GET /api/collections", s.auth(s.collections))
	mux.HandleFunc("POST /api/collections", s.auth(s.collections))
	mux.HandleFunc("PATCH /api/collections/{id}", s.auth(s.editCollection))
	mux.HandleFunc("GET /api/locations", s.auth(s.allLocations))
	mux.HandleFunc("PATCH /api/locations/{id}", s.auth(s.editLocation))
	mux.HandleFunc("DELETE /api/locations/{id}", s.auth(s.editLocation))
	mux.HandleFunc("GET /api/collections/{id}/fields", s.auth(s.collectionFields))
	mux.HandleFunc("POST /api/collections/{id}/fields", s.auth(s.collectionFields))
	mux.HandleFunc("PATCH /api/fields/{id}", s.auth(s.editCustomField))
	mux.HandleFunc("GET /api/items/{id}/fields", s.auth(s.itemCustomFields))
	mux.HandleFunc("PUT /api/items/{id}/fields", s.auth(s.itemCustomFields))
	mux.HandleFunc("GET /api/collections/{id}/items", s.auth(s.items))
	mux.HandleFunc("POST /api/collections/{id}/items", s.auth(s.items))
	mux.HandleFunc("GET /api/collections/{id}/locations", s.auth(s.locations))
	mux.HandleFunc("POST /api/collections/{id}/locations", s.auth(s.locations))
	mux.HandleFunc("GET /api/items/{id}", s.auth(s.item))
	mux.HandleFunc("GET /api/items/{id}/tags", s.auth(s.itemTags))
	mux.HandleFunc("PUT /api/items/{id}/tags", s.auth(s.itemTags))
	mux.HandleFunc("PUT /api/items/{id}", s.auth(s.item))
	mux.HandleFunc("DELETE /api/items/{id}", s.auth(s.item))
	mux.HandleFunc("POST /api/items/{id}/restore", s.auth(s.restoreItem))
	mux.HandleFunc("GET /api/items/{id}/history", s.auth(s.itemHistory))
	mux.HandleFunc("POST /api/items/{id}/photos", s.auth(s.upload))
	mux.HandleFunc("PUT /api/items/{id}/photos", s.auth(s.arrangePhotos))
	mux.HandleFunc("DELETE /api/photos/{id}", s.auth(s.removePhoto))
	mux.HandleFunc("GET /api/photos/{id}", s.auth(s.photo))
	mux.HandleFunc("GET /api/items/{id}/photos.zip", s.auth(s.downloadItemPhotos))
	mux.HandleFunc("GET /api/archive", s.auth(s.archive))
	mux.HandleFunc("POST /api/archive/import", s.auth(s.importArchive))
	mux.HandleFunc("GET /api/views", s.auth(s.savedViews))
	mux.HandleFunc("POST /api/views", s.auth(s.savedViews))
	mux.HandleFunc("DELETE /api/views/{id}", s.auth(s.deleteView))
	mux.HandleFunc("GET /api/acquisitions", s.auth(s.acquisitions))
	mux.HandleFunc("POST /api/acquisitions", s.auth(s.acquisitions))
	mux.HandleFunc("GET /api/acquisitions/{id}", s.auth(s.acquisition))
	mux.HandleFunc("POST /api/acquisitions/{id}/items", s.auth(s.linkAcquisitionItems))
	mux.HandleFunc("POST /api/acquisitions/{id}/receipts", s.auth(s.uploadReceipt))
	mux.HandleFunc("GET /api/receipts/{id}", s.auth(s.receipt))
	mux.HandleFunc("POST /api/items/{id}/split", s.auth(s.splitLot))
	mux.HandleFunc("GET /api/duplicates", s.auth(s.duplicates))
	mux.HandleFunc("POST /api/duplicates/intentional", s.auth(s.intentionalCopies))
	mux.HandleFunc("DELETE /api/duplicates/intentional", s.auth(s.intentionalCopies))
	mux.HandleFunc("GET /api/trades", s.auth(s.trades))
	mux.HandleFunc("POST /api/trades", s.auth(s.trades))
	mux.HandleFunc("GET /api/trades/{id}", s.auth(s.trade))
	mux.HandleFunc("POST /api/trades/{id}/reverse", s.auth(s.reverseTrade))
	mux.HandleFunc("GET /api/sales", s.auth(s.ledger))
	mux.HandleFunc("POST /api/print", s.auth(s.printItems))
	mux.HandleFunc("GET /api/items/{id}/qr", s.auth(s.qrCode))
	mux.HandleFunc("GET /api/locations/{id}/qr", s.auth(s.qrCode))
	mux.HandleFunc("GET /api/inventory", s.auth(s.inventory))
	mux.HandleFunc("GET /api/inventory/export", s.auth(s.exportItems))
	mux.HandleFunc("POST /api/items/bulk", s.auth(s.bulkItems))
	mux.HandleFunc("POST /api/items/import/preview", s.auth(s.previewItems))
	mux.HandleFunc("POST /api/items/import", s.auth(s.importItems))
	mux.HandleFunc("GET /api/templates", s.auth(s.templates))
	mux.HandleFunc("POST /api/templates", s.auth(s.templates))
	mux.HandleFunc("DELETE /api/templates/{id}", s.auth(s.deleteTemplate))
	mux.HandleFunc("GET /api/items/{id}/listing", s.auth(s.listing))
	mux.HandleFunc("PUT /api/items/{id}/listing", s.auth(s.listing))
	mux.HandleFunc("GET /api/items/{id}/listing.zip", s.auth(s.listingPacket))
	mux.HandleFunc("GET /api/items/{id}/sales", s.auth(s.sales))
	mux.HandleFunc("POST /api/items/{id}/sales", s.auth(s.sales))
	mux.HandleFunc("POST /api/items/{id}/sales/{saleId}/reverse", s.auth(s.reverseSale))
	mux.HandleFunc("GET /api/items/{id}/related", s.auth(s.relatedItems))
}

func env(k, fallback string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return fallback
}
func migrate(db *sql.DB) error {
	var version int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version > schemaVersion {
		return fmt.Errorf("unsupported database schema version %d", version)
	}
	_, e := db.Exec(`CREATE TABLE IF NOT EXISTS users (id TEXT PRIMARY KEY, username TEXT NOT NULL UNIQUE, password_hash TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS sessions (token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), expires_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS collections (id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES users(id), name TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS locations (id TEXT PRIMARY KEY, collection_id TEXT NOT NULL REFERENCES collections(id), name TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS items (id TEXT PRIMARY KEY, collection_id TEXT NOT NULL REFERENCES collections(id), title TEXT NOT NULL, kind TEXT NOT NULL, condition TEXT NOT NULL DEFAULT '', status TEXT NOT NULL DEFAULT 'owned', location_id TEXT REFERENCES locations(id), notes TEXT NOT NULL DEFAULT '', quantity INTEGER NOT NULL DEFAULT 1 CHECK(quantity>0), created_at TEXT NOT NULL, archived_at TEXT);
 CREATE INDEX IF NOT EXISTS items_collection ON items(collection_id,archived_at);
 CREATE TABLE IF NOT EXISTS photos (id TEXT PRIMARY KEY, item_id TEXT NOT NULL REFERENCES items(id), object_hash TEXT NOT NULL, name TEXT NOT NULL, mime TEXT NOT NULL, created_at TEXT NOT NULL);
 CREATE TABLE IF NOT EXISTS events (id TEXT PRIMARY KEY, item_id TEXT NOT NULL REFERENCES items(id), type TEXT NOT NULL, detail TEXT NOT NULL, created_at TEXT NOT NULL);`)
	if e != nil {
		return e
	}
	if version == 0 {
		if _, e = db.Exec(`PRAGMA user_version=1`); e != nil {
			return e
		}
	}
	if version <= 1 {
		tx, e := db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		if _, e = tx.Exec(`ALTER TABLE users ADD COLUMN theme TEXT NOT NULL DEFAULT 'auto'`); e != nil {
			return e
		}
		if _, e = tx.Exec(`ALTER TABLE items ADD COLUMN details_json TEXT NOT NULL DEFAULT '{}'`); e != nil {
			return e
		}
		if _, e = tx.Exec(`PRAGMA user_version=2`); e != nil {
			return e
		}
		if e = tx.Commit(); e != nil {
			return e
		}
		version = 2
	}
	if version <= 2 {
		tx, e := db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		for _, statement := range []string{
			`ALTER TABLE items ADD COLUMN sku TEXT NOT NULL DEFAULT ''`,
			`ALTER TABLE items ADD COLUMN asking_price_minor INTEGER`,
			`ALTER TABLE items ADD COLUMN cost_minor INTEGER`,
			`ALTER TABLE items ADD COLUMN currency TEXT NOT NULL DEFAULT 'USD'`,
			`CREATE TABLE listings (id TEXT PRIMARY KEY, item_id TEXT NOT NULL UNIQUE REFERENCES items(id), title TEXT NOT NULL, description TEXT NOT NULL DEFAULT '', price_minor INTEGER, currency TEXT NOT NULL DEFAULT 'USD', channel TEXT NOT NULL DEFAULT '', state TEXT NOT NULL DEFAULT 'draft', photo_ids_json TEXT NOT NULL DEFAULT '[]', created_at TEXT NOT NULL, updated_at TEXT NOT NULL)`,
			`CREATE INDEX listings_state ON listings(state,item_id)`,
			`PRAGMA user_version=3`,
		} {
			if _, e = tx.Exec(statement); e != nil {
				return e
			}
		}
		if e = tx.Commit(); e != nil {
			return e
		}
		version = 3
	}
	if version <= 3 {
		tx, e := db.Begin()
		if e != nil {
			return e
		}
		defer tx.Rollback()
		for _, statement := range []string{
			`ALTER TABLE items ADD COLUMN remaining_quantity INTEGER NOT NULL DEFAULT 0 CHECK(remaining_quantity>=0)`,
			`UPDATE items SET remaining_quantity=CASE WHEN status IN ('sold','traded') THEN 0 ELSE quantity END`,
			`ALTER TABLE items ADD COLUMN family_id TEXT NOT NULL DEFAULT ''`,
			`UPDATE items SET family_id=id`,
			`CREATE INDEX items_family ON items(family_id,archived_at)`,
			`CREATE TABLE sales (id TEXT PRIMARY KEY, item_id TEXT NOT NULL REFERENCES items(id), quantity INTEGER NOT NULL CHECK(quantity>0), gross_minor INTEGER NOT NULL CHECK(gross_minor>=0), fees_minor INTEGER NOT NULL DEFAULT 0 CHECK(fees_minor>=0), shipping_minor INTEGER NOT NULL DEFAULT 0 CHECK(shipping_minor>=0), cost_basis_minor INTEGER CHECK(cost_basis_minor>=0), currency TEXT NOT NULL, channel TEXT NOT NULL DEFAULT '', sold_at TEXT NOT NULL, notes TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL)`,
			`CREATE INDEX sales_item ON sales(item_id,sold_at DESC)`,
			`PRAGMA user_version=4`,
		} {
			if _, e = tx.Exec(statement); e != nil {
				return e
			}
		}
		if e = tx.Commit(); e != nil {
			return e
		}
		version = 4
	}
	if version <= 4 {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, statement := range []string{
			`ALTER TABLE photos ADD COLUMN sort_order INTEGER NOT NULL DEFAULT 0`,
			`ALTER TABLE photos ADD COLUMN rotation INTEGER NOT NULL DEFAULT 0 CHECK(rotation IN (0,90,180,270))`,
			`UPDATE photos SET sort_order=(SELECT count(*) FROM photos p WHERE p.item_id=photos.item_id AND (p.created_at>photos.created_at OR (p.created_at=photos.created_at AND p.id>photos.id)))`,
			`CREATE INDEX photos_order ON photos(item_id,sort_order,id)`,
			`ALTER TABLE sales ADD COLUMN prior_status TEXT NOT NULL DEFAULT 'owned'`,
			`CREATE TABLE sale_reversals(sale_id TEXT PRIMARY KEY REFERENCES sales(id),reason TEXT NOT NULL,created_at TEXT NOT NULL)`,
			`CREATE TABLE templates(id TEXT PRIMARY KEY,owner_id TEXT NOT NULL REFERENCES users(id),collection_id TEXT NOT NULL REFERENCES collections(id),name TEXT NOT NULL,draft_json TEXT NOT NULL,UNIQUE(owner_id,collection_id,name))`,
			`CREATE TABLE item_imports(owner_id TEXT NOT NULL REFERENCES users(id),request_id TEXT NOT NULL,payload_hash TEXT NOT NULL,result_json TEXT NOT NULL,PRIMARY KEY(owner_id,request_id))`,
			`CREATE INDEX events_item_time ON events(item_id,created_at)`,
			`PRAGMA user_version=5`,
		} {
			if _, err = tx.Exec(statement); err != nil {
				return err
			}
		}
		if err = tx.Commit(); err != nil {
			return err
		}
	}
	if version < 6 {
		_, err := db.Exec(`CREATE TABLE IF NOT EXISTS saved_views(id TEXT PRIMARY KEY, owner_id TEXT NOT NULL REFERENCES users(id), name TEXT NOT NULL, filters TEXT NOT NULL, UNIQUE(owner_id,name)); PRAGMA user_version=6;`)
		if err != nil {
			return err
		}
	}
	if version < 7 {
		if err := migrateCatalogTools(db); err != nil {
			return err
		}
		version = 7
	}
	if version < 8 {
		if err := migrateLocations(db); err != nil {
			return err
		}
		version = 8
	}
	if version < 9 {
		if err := migrateSearch(db); err != nil {
			return err
		}
		version = 9
	}
	if version < 10 {
		if err := migrateCustomFields(db); err != nil {
			return err
		}
		version = 10
	}
	if version < 11 {
		return migrateTrades(db)
	}
	return nil
}
func security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}
func jsonOut(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, msg string) { jsonOut(w, status, apiError{msg}) }
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	if !strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		fail(w, 415, "JSON required")
		return false
	}
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(v); e != nil {
		fail(w, 400, "invalid JSON")
		return false
	}
	var extra any
	if d.Decode(&extra) != io.EOF {
		fail(w, 400, "invalid JSON")
		return false
	}
	return true
}
func id() string {
	b := make([]byte, 16)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func hash(v string) string { h := sha256.Sum256([]byte(v)); return hex.EncodeToString(h[:]) }
func (s *Server) passwordMin() int {
	if s.local {
		return browserPasswordMin
	}
	return hostedPasswordMin
}

func passwordHash(pass string) string {
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		panic(e)
	}
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(argon2.IDKey([]byte(pass), salt, 3, 64*1024, 2, 32))
}
func verifyPassword(stored, pass string) bool {
	p := strings.Split(stored, ":")
	if len(p) != 2 {
		return false
	}
	salt, e := hex.DecodeString(p[0])
	if e != nil || len(salt) != 16 {
		return false
	}
	want, e := hex.DecodeString(p[1])
	if e != nil || len(want) != 32 {
		return false
	}
	actual := argon2.IDKey([]byte(pass), salt, 3, 64*1024, 2, 32)
	return subtle.ConstantTimeCompare(actual, want) == 1
}
func (s *Server) ownerCount() (int, error) {
	var n int
	e := s.db.QueryRow(`SELECT count(*) FROM users`).Scan(&n)
	return n, e
}
func (s *Server) session(w http.ResponseWriter, r *http.Request) {
	n, e := s.ownerCount()
	if e != nil {
		fail(w, 500, "database error")
		return
	}
	user := s.currentUser(r)
	jsonOut(w, 200, map[string]any{"configured": n > 0, "authenticated": user != "", "username": user})
}
func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	var x struct{ Token, Username, Password string }
	if !decode(w, r, &x) {
		return
	}
	key := "setup:" + clientAddress(r)
	if !s.authAllowed(key) {
		fail(w, 429, "too many attempts; try again later")
		return
	}
	if !s.local && s.bootstrap == "" {
		fail(w, 503, "setup token is not configured")
		return
	}
	x.Username = strings.TrimSpace(x.Username)
	if len(x.Username) < 3 || len(x.Username) > 40 || strings.ContainsAny(x.Username, "\r\n\t") {
		fail(w, 400, "username must be 3–40 characters")
		return
	}
	if len(x.Password) < s.passwordMin() || len(x.Password) > passwordMax {
		fail(w, 400, fmt.Sprintf("password must be %d–%d characters", s.passwordMin(), passwordMax))
		return
	}
	if !s.local && subtle.ConstantTimeCompare([]byte(hash(x.Token)), []byte(hash(s.bootstrap))) != 1 {
		s.authFailed(key)
		fail(w, 403, "invalid setup token")
		return
	}
	if !s.beginPasswordWork() {
		fail(w, 429, "authentication is busy; try again shortly")
		return
	}
	defer s.endPasswordWork()
	tx, e := s.db.BeginTx(r.Context(), nil)
	if e != nil {
		fail(w, 500, "database error")
		return
	}
	defer tx.Rollback()
	var n int
	if e = tx.QueryRow(`SELECT count(*) FROM users`).Scan(&n); e != nil || n != 0 {
		fail(w, 409, "setup is closed")
		return
	}
	uid := id()
	stored := passwordHash(x.Password)
	if _, e = tx.Exec(`INSERT INTO users(id,username,password_hash) VALUES(?,?,?)`, uid, x.Username, stored); e != nil {
		fail(w, 400, "username unavailable")
		return
	}
	if e = tx.Commit(); e != nil {
		fail(w, 500, "database error")
		return
	}
	if e = s.createSession(w, r, uid, stored); e != nil {
		fail(w, 500, "could not start session")
		return
	}
	s.authClear(key)
	jsonOut(w, 201, map[string]string{"username": x.Username})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var x struct{ Username, Password string }
	if !decode(w, r, &x) {
		return
	}
	x.Username = strings.TrimSpace(x.Username)
	if len(x.Username) > 40 || len(x.Password) > passwordMax {
		fail(w, 401, "invalid credentials")
		return
	}
	key := "login:" + clientAddress(r)
	if !s.authAllowed(key) {
		fail(w, 429, "too many attempts; try again later")
		return
	}
	if !s.beginPasswordWork() {
		fail(w, 429, "authentication is busy; try again shortly")
		return
	}
	defer s.endPasswordWork()
	var uid, stored string
	e := s.db.QueryRow(`SELECT id,password_hash FROM users WHERE username=?`, x.Username).Scan(&uid, &stored)
	if e != nil || !verifyPassword(stored, x.Password) {
		s.authFailed(key)
		time.Sleep(350 * time.Millisecond)
		fail(w, 401, "invalid credentials")
		return
	}
	if e = s.createSession(w, r, uid, stored); e != nil {
		if errors.Is(e, errCredentialsChanged) {
			fail(w, 401, "invalid credentials")
			return
		}
		fail(w, 500, "could not start session")
		return
	}
	s.authClear(key)
	jsonOut(w, 200, map[string]string{"username": x.Username})
}

// Argon2 uses 64 MiB per operation. Bound concurrent password work across all
// endpoints so unauthenticated requests cannot exhaust the service's memory.
func (s *Server) beginPasswordWork() bool {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.passwordWork == nil {
		s.passwordWork = make(chan struct{}, 2)
	}
	select {
	case s.passwordWork <- struct{}{}:
		return true
	default:
		return false
	}
}

func (s *Server) endPasswordWork() { <-s.passwordWork }

func (s *Server) createSession(w http.ResponseWriter, r *http.Request, uid, verifiedHash string) error {
	token := id() + id()
	expires := time.Now().Add(14 * 24 * time.Hour)
	// A password change may commit while Argon2 verifies the prior hash. Tie the
	// session insert to the hash that was verified so revocation cannot be bypassed.
	result, err := s.db.ExecContext(r.Context(), `INSERT INTO sessions(token_hash,user_id,expires_at) SELECT ?,id,? FROM users WHERE id=? AND password_hash=?`, hash(token), expires.UTC().Format(time.RFC3339), uid, verifiedHash)
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if count != 1 {
		return errCredentialsChanged
	}
	http.SetCookie(w, &http.Cookie{Name: "shoal_session", Value: token, Path: "/", HttpOnly: true, Secure: s.requestSecure(r), SameSite: http.SameSiteStrictMode, Expires: expires})
	return nil
}
func (s *Server) authAllowed(key string) bool {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	failure, ok := s.authFailures[key]
	return !ok || time.Now().After(failure.Until) || failure.Count < 10
}
func (s *Server) authFailed(key string) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	if s.authFailures == nil {
		s.authFailures = map[string]authFailure{}
	}
	if len(s.authFailures) > 1000 {
		for candidate, previous := range s.authFailures {
			if time.Now().After(previous.Until) {
				delete(s.authFailures, candidate)
			}
		}
	}
	failure := s.authFailures[key]
	if time.Now().After(failure.Until) {
		failure = authFailure{Until: time.Now().Add(5 * time.Minute)}
	}
	failure.Count++
	s.authFailures[key] = failure
}
func (s *Server) authClear(key string) {
	s.authMu.Lock()
	defer s.authMu.Unlock()
	delete(s.authFailures, key)
}
func (s *Server) currentUser(r *http.Request) string {
	c, e := r.Cookie("shoal_session")
	if e != nil {
		return ""
	}
	var name string
	_ = s.db.QueryRowContext(r.Context(), `SELECT u.username FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=? AND s.expires_at>?`, hash(c.Value), time.Now().UTC().Format(time.RFC3339)).Scan(&name)
	return name
}
func (s *Server) userID(r *http.Request) string {
	c, e := r.Cookie("shoal_session")
	if e != nil {
		return ""
	}
	var uid string
	_ = s.db.QueryRowContext(r.Context(), `SELECT user_id FROM sessions WHERE token_hash=? AND expires_at>?`, hash(c.Value), time.Now().UTC().Format(time.RFC3339)).Scan(&uid)
	return uid
}
func (s *Server) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.userID(r) == "" {
			fail(w, 401, "sign in required")
			return
		}
		next(w, r)
	}
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, e := r.Cookie("shoal_session"); e == nil {
		_, _ = s.db.Exec(`DELETE FROM sessions WHERE token_hash=?`, hash(c.Value))
	}
	http.SetCookie(w, &http.Cookie{Name: "shoal_session", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.requestSecure(r), SameSite: http.SameSiteStrictMode})
	w.WriteHeader(204)
}
func (s *Server) owns(r *http.Request, cid string) bool {
	var n int
	_ = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM collections WHERE id=? AND owner_id=?`, cid, s.userID(r)).Scan(&n)
	return n == 1
}
func (s *Server) collections(w http.ResponseWriter, r *http.Request) {
	uid := s.userID(r)
	if r.Method == "POST" {
		var x struct{ Name, Description string }
		if !decode(w, r, &x) {
			return
		}
		x.Name = strings.TrimSpace(x.Name)
		if x.Name == "" || len(x.Name) > 100 || len(x.Description) > 1000 {
			fail(w, 400, "invalid collection")
			return
		}
		c := Collection{ID: id(), Name: x.Name, Description: x.Description}
		_, e := s.db.ExecContext(r.Context(), `INSERT INTO collections VALUES(?,?,?,?,?)`, c.ID, uid, c.Name, c.Description, time.Now().UTC().Format(time.RFC3339))
		if e != nil {
			fail(w, 500, "could not create collection")
			return
		}
		jsonOut(w, 201, c)
		return
	}
	rows, e := s.db.QueryContext(r.Context(), `SELECT c.id,c.name,c.description,count(i.id) FROM collections c LEFT JOIN items i ON i.collection_id=c.id AND i.archived_at IS NULL WHERE c.owner_id=? GROUP BY c.id ORDER BY c.created_at DESC`, uid)
	if e != nil {
		fail(w, 500, "database error")
		return
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		var c Collection
		if rows.Scan(&c.ID, &c.Name, &c.Description, &c.Count) != nil {
			fail(w, 500, "collections unavailable")
			return
		}
		out = append(out, c)
	}
	if rows.Err() != nil {
		fail(w, 500, "collections unavailable")
		return
	}
	jsonOut(w, 200, out)
}
func (s *Server) locations(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	if !s.owns(r, cid) {
		fail(w, 404, "collection not found")
		return
	}
	if r.Method == "POST" {
		var x Location
		if !decode(w, r, &x) {
			return
		}
		x.Name = strings.TrimSpace(x.Name)
		if x.Name == "" || len(x.Name) > 100 {
			fail(w, 400, "invalid location")
			return
		}
		x.ID = id()
		x.CollectionID = cid
		tx, e := s.db.BeginTx(r.Context(), nil)
		if e != nil {
			fail(w, 500, "database error")
			return
		}
		defer tx.Rollback()
		if x.ParentID != "" {
			var n int
			if e = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM locations WHERE id=? AND collection_id=?`, x.ParentID, cid).Scan(&n); e != nil {
				fail(w, 500, "database error")
				return
			}
			if n != 1 {
				fail(w, 400, "parent location is not in this collection")
				return
			}
		}
		if _, e = tx.ExecContext(r.Context(), `INSERT INTO locations VALUES(?,?,?)`, x.ID, cid, x.Name); e == nil && x.ParentID != "" {
			_, e = tx.ExecContext(r.Context(), `INSERT INTO location_parents VALUES(?,?)`, x.ID, x.ParentID)
		}
		if e == nil {
			e = tx.Commit()
		}
		if e != nil {
			fail(w, 500, "could not create location")
			return
		}
		jsonOut(w, 201, x)
		return
	}
	rows, e := s.db.QueryContext(r.Context(), locationPaths+` SELECT l.id,l.name,l.collection_id,COALESCE(p.parent_id,''),paths.path FROM locations l LEFT JOIN location_parents p ON p.location_id=l.id JOIN paths ON paths.id=l.id WHERE l.collection_id=? ORDER BY paths.path,l.id`, cid)
	if e != nil {
		fail(w, 500, "database error")
		return
	}
	defer rows.Close()
	out := []Location{}
	for rows.Next() {
		var x Location
		if rows.Scan(&x.ID, &x.Name, &x.CollectionID, &x.ParentID, &x.Path) != nil {
			fail(w, 500, "locations unavailable")
			return
		}
		out = append(out, x)
	}
	if rows.Err() != nil {
		fail(w, 500, "locations unavailable")
		return
	}
	jsonOut(w, 200, out)
}
func scanItem(row interface{ Scan(...any) error }) (Item, error) {
	var i Item
	var photoID, detailsJSON string
	var rotation int
	var asking, cost sql.NullInt64
	e := row.Scan(&i.ID, &i.CollectionID, &i.FamilyID, &i.Title, &i.Kind, &i.Condition, &i.Status, &i.LocationID, &i.Notes, &i.Quantity, &i.Remaining, &i.CreatedAt, &photoID, &detailsJSON, &i.SKU, &asking, &cost, &i.Currency, &i.ListingState, &i.ArchivedAt, &rotation, &i.SourceItemID, &i.Transferred)
	if asking.Valid {
		i.AskingPrice = &asking.Int64
	}
	if cost.Valid {
		i.Cost = &cost.Int64
	}
	if e == nil {
		e = json.Unmarshal([]byte(detailsJSON), &i.Details)
	}
	if i.Details == nil {
		i.Details = map[string]string{}
	}
	i.Photos = []Photo{}
	if photoID != "" {
		i.Photos = append(i.Photos, Photo{ID: photoID, URL: photoURL(photoID, rotation), Rotation: rotation, ThumbnailURL: thumbnailURL(photoID, rotation)})
	}
	return i, e
}

const itemSelect = `SELECT id,collection_id,COALESCE(NULLIF(family_id,''),id),title,kind,condition,status,COALESCE(location_id,''),notes,quantity,remaining_quantity,created_at,COALESCE((SELECT p.id FROM photos p WHERE p.item_id=items.id ORDER BY p.sort_order,p.id LIMIT 1),''),details_json,sku,asking_price_minor,cost_minor,currency,COALESCE((SELECT l.state FROM listings l WHERE l.item_id=items.id),''),archived_at,COALESCE((SELECT p.rotation FROM photos p WHERE p.item_id=items.id ORDER BY p.sort_order,p.id LIMIT 1),0),COALESCE((SELECT source_id FROM item_splits WHERE child_id=items.id),''),(SELECT count(*) FROM item_splits WHERE source_id=items.id) FROM items`

func (s *Server) items(w http.ResponseWriter, r *http.Request) {
	cid := r.PathValue("id")
	if !s.owns(r, cid) {
		fail(w, 404, "collection not found")
		return
	}
	if r.Method == "POST" {
		var i Item
		if !decode(w, r, &i) {
			return
		}
		if e := s.validateItem(r, cid, &i); e != "" {
			fail(w, 400, e)
			return
		}
		i.ID = id()
		if i.FamilyID == "" {
			i.FamilyID = i.ID
		} else {
			var count int
			if e := s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM items WHERE collection_id=? AND family_id=? AND archived_at IS NULL`, cid, i.FamilyID).Scan(&count); e != nil || count == 0 {
				fail(w, 400, "related item is not in this collection")
				return
			}
		}
		i.CollectionID = cid
		i.CreatedAt = time.Now().UTC().Format(time.RFC3339)
		tx, e := s.db.BeginTx(r.Context(), nil)
		if e != nil {
			fail(w, 500, "database error")
			return
		}
		defer tx.Rollback()
		detailsJSON, _ := json.Marshal(i.Details)
		i.Remaining = i.Quantity
		if i.Status == "sold" || i.Status == "traded" {
			i.Remaining = 0
		}
		_, e = tx.ExecContext(r.Context(), `INSERT INTO items(id,collection_id,family_id,title,kind,condition,status,location_id,notes,quantity,remaining_quantity,created_at,details_json,sku,asking_price_minor,cost_minor,currency) VALUES(?,?,?,?,?,?,?,NULLIF(?,''),?,?,?,?,?,?,?,?,?)`, i.ID, cid, i.FamilyID, i.Title, i.Kind, i.Condition, i.Status, i.LocationID, i.Notes, i.Quantity, i.Remaining, i.CreatedAt, string(detailsJSON), i.SKU, i.AskingPrice, i.Cost, i.Currency)
		if e == nil {
			e = insertEvent(r.Context(), tx, i.ID, "created", i.Title)
		}
		if e == nil {
			e = tx.Commit()
		}
		if e != nil {
			fail(w, 500, "could not create item")
			return
		}
		i.Photos = []Photo{}
		jsonOut(w, 201, i)
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(q) > 100 {
		fail(w, 400, "search is too long")
		return
	}
	pattern := "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q) + "%"
	rows, e := s.db.QueryContext(r.Context(), itemSelect+` WHERE collection_id=? AND archived_at IS NULL AND (title LIKE ? ESCAPE '\' OR kind LIKE ? ESCAPE '\' OR notes LIKE ? ESCAPE '\' OR details_json LIKE ? ESCAPE '\') ORDER BY created_at DESC LIMIT 200`, cid, pattern, pattern, pattern, pattern)
	if e != nil {
		fail(w, 500, "database error")
		return
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		i, e := scanItem(rows)
		if e != nil {
			fail(w, 500, "items unavailable")
			return
		}
		out = append(out, i)
	}
	if rows.Err() != nil {
		fail(w, 500, "items unavailable")
		return
	}
	jsonOut(w, 200, out)
}
func validateItemFields(i *Item) string {
	i.Title = strings.TrimSpace(i.Title)
	i.Kind = strings.TrimSpace(i.Kind)
	if i.Title == "" || len(i.Title) > 160 || i.Kind == "" || len(i.Kind) > 80 || len(i.Condition) > 100 || len(i.Notes) > 10000 || i.Quantity < 1 || i.Quantity > 1000000 {
		return "invalid item details"
	}
	if i.Details == nil {
		i.Details = map[string]string{}
	}
	if len(i.Details) > 24 {
		return "too many item details"
	}
	for key, value := range i.Details {
		if len(key) < 1 || len(key) > 40 || len(value) > 200 {
			return "invalid item detail"
		}
		for _, char := range key {
			if !((char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9') || char == '_' || char == '-') {
				return "invalid item detail key"
			}
		}
	}
	encodedDetails, _ := json.Marshal(i.Details)
	if len(encodedDetails) > 4096 {
		return "item details are too long"
	}
	if i.Status == "" {
		i.Status = "owned"
	}
	i.SKU = strings.TrimSpace(i.SKU)
	if len(i.SKU) > 80 || strings.ContainsAny(i.SKU, "\r\n\t") {
		return "SKU must be 80 characters or fewer"
	}
	if i.Currency == "" {
		i.Currency = "USD"
	}
	if !validCurrency(i.Currency) {
		return "unsupported currency"
	}
	if (i.AskingPrice != nil && (*i.AskingPrice < 0 || *i.AskingPrice > 100000000000)) || (i.Cost != nil && (*i.Cost < 0 || *i.Cost > 100000000000)) {
		return "invalid price or cost"
	}
	switch i.Status {
	case "owned", "available", "reserved", "sold", "traded":
	default:
		return "invalid status"
	}
	return ""
}
func (s *Server) validateItem(r *http.Request, cid string, i *Item) string {
	if message := validateItemFields(i); message != "" {
		return message
	}
	if i.LocationID != "" {
		var n int
		_ = s.db.QueryRowContext(r.Context(), `SELECT count(*) FROM locations WHERE id=? AND collection_id=?`, i.LocationID, cid).Scan(&n)
		if n != 1 {
			return "location is not in this collection"
		}
	}
	return ""
}
func (s *Server) item(w http.ResponseWriter, r *http.Request) {
	iid := r.PathValue("id")
	old, ok := s.ownedItemRecord(r)
	if !ok || (r.Method != "GET" && old.ArchivedAt != nil) {
		fail(w, 404, "item not found")
		return
	}
	switch r.Method {
	case "GET":
		old.Photos = []Photo{}
		rows, e := s.db.QueryContext(r.Context(), `SELECT id,name,rotation FROM photos WHERE item_id=? ORDER BY sort_order,id`, iid)
		if e != nil {
			fail(w, 500, "photos unavailable")
			return
		}
		defer rows.Close()
		for rows.Next() {
			var p Photo
			if rows.Scan(&p.ID, &p.Name, &p.Rotation) != nil {
				fail(w, 500, "photos unavailable")
				return
			}
			p.URL = photoURL(p.ID, p.Rotation)
			p.ThumbnailURL = thumbnailURL(p.ID, p.Rotation)
			old.Photos = append(old.Photos, p)
		}
		if rows.Err() != nil {
			fail(w, 500, "photos unavailable")
			return
		}
		jsonOut(w, 200, old)
	case "PUT":
		var fields map[string]json.RawMessage
		if !decode(w, r, &fields) {
			return
		}
		var i Item
		encoded, _ := json.Marshal(fields)
		if e := json.Unmarshal(encoded, &i); e != nil {
			fail(w, 400, "invalid item details")
			return
		}
		if _, supplied := fields["sku"]; !supplied {
			i.SKU = old.SKU
		}
		if _, supplied := fields["askingPriceMinor"]; !supplied {
			i.AskingPrice = old.AskingPrice
		}
		if _, supplied := fields["costMinor"]; !supplied {
			i.Cost = old.Cost
		}
		if _, supplied := fields["currency"]; !supplied {
			i.Currency = old.Currency
		}
		if e := s.validateItem(r, old.CollectionID, &i); e != "" {
			fail(w, 400, e)
			return
		}
		tx, e := s.db.BeginTx(r.Context(), nil)
		if e != nil {
			fail(w, 500, "database error")
			return
		}
		defer tx.Rollback()
		// Recheck the record after decoding; another tab may have archived or moved it.
		if e = tx.QueryRowContext(r.Context(), `SELECT COALESCE(location_id,'') FROM items WHERE id=? AND archived_at IS NULL`, iid).Scan(&old.LocationID); e != nil {
			fail(w, 409, "item is no longer available")
			return
		}
		detailsJSON, _ := json.Marshal(i.Details)
		var soldUnits int
		if e = tx.QueryRowContext(r.Context(), `SELECT COALESCE(SUM(quantity),0) FROM sales WHERE item_id=? AND NOT EXISTS(SELECT 1 FROM sale_reversals WHERE sale_id=sales.id)`, iid).Scan(&soldUnits); e != nil {
			fail(w, 500, "database error")
			return
		}
		var transferred int
		if e = tx.QueryRowContext(r.Context(), `SELECT count(*) FROM item_splits WHERE source_id=?`, iid).Scan(&transferred); e != nil {
			fail(w, 500, "database error")
			return
		}
		var tradedUnits int
		if e = tx.QueryRowContext(r.Context(), activeTradeUnits, iid).Scan(&tradedUnits); e != nil {
			fail(w, 500, "database error")
			return
		}
		if i.Quantity < soldUnits+transferred+tradedUnits {
			fail(w, 400, "quantity cannot be less than recorded sales, trades, and split units")
			return
		}
		remaining := i.Quantity - soldUnits - transferred - tradedUnits
		if i.Status == "sold" || i.Status == "traded" {
			remaining = 0
		} else if remaining == 0 {
			fail(w, 400, "increase quantity before making this item available")
			return
		}
		_, e = tx.ExecContext(r.Context(), `UPDATE items SET title=?,kind=?,condition=?,status=?,location_id=NULLIF(?,''),notes=?,quantity=?,remaining_quantity=?,details_json=?,sku=?,asking_price_minor=?,cost_minor=?,currency=? WHERE id=?`, i.Title, i.Kind, i.Condition, i.Status, i.LocationID, i.Notes, i.Quantity, remaining, string(detailsJSON), i.SKU, i.AskingPrice, i.Cost, i.Currency, iid)
		if e == nil && (i.Status == "sold" || i.Status == "traded") {
			_, e = tx.ExecContext(r.Context(), `UPDATE listings SET state='ended',updated_at=? WHERE item_id=? AND state IN ('ready','posted')`, time.Now().UTC().Format(time.RFC3339), iid)
		}
		if e == nil && old.LocationID != i.LocationID {
			e = insertEvent(r.Context(), tx, iid, "moved", old.LocationID+" -> "+i.LocationID)
		}
		if e == nil {
			e = insertEvent(r.Context(), tx, iid, "updated", i.Title)
		}
		if e == nil {
			e = tx.Commit()
		}
		if e != nil {
			fail(w, 500, "could not update item")
			return
		}
		jsonOut(w, 200, map[string]string{"id": iid})
	case "DELETE":
		tx, e := s.db.BeginTx(r.Context(), nil)
		if e != nil {
			fail(w, 500, "database error")
			return
		}
		defer tx.Rollback()
		_, e = tx.ExecContext(r.Context(), `UPDATE items SET archived_at=? WHERE id=?`, time.Now().UTC().Format(time.RFC3339), iid)
		if e == nil {
			_, e = tx.ExecContext(r.Context(), `UPDATE listings SET state='ended',updated_at=? WHERE item_id=? AND state IN ('ready','posted')`, time.Now().UTC().Format(time.RFC3339), iid)
		}
		if e == nil {
			e = insertEvent(r.Context(), tx, iid, "archived", "")
		}
		if e == nil {
			e = tx.Commit()
		}
		if e != nil {
			fail(w, 500, "could not archive item")
			return
		}
		w.WriteHeader(204)
	}
}
func insertEvent(ctx context.Context, tx *sql.Tx, iid, kind, detail string) error {
	_, e := tx.ExecContext(ctx, `INSERT INTO events VALUES(?,?,?,?,?)`, id(), iid, kind, detail, time.Now().UTC().Format(time.RFC3339))
	return e
}
func (s *Server) photo(w http.ResponseWriter, r *http.Request) {
	var hashValue, kind, name string
	var rotation int
	e := s.db.QueryRowContext(r.Context(), `SELECT p.object_hash,p.mime,p.name,p.rotation FROM photos p JOIN items i ON i.id=p.item_id JOIN collections c ON c.id=i.collection_id WHERE p.id=? AND c.owner_id=?`, r.PathValue("id"), s.userID(r)).Scan(&hashValue, &kind, &name, &rotation)
	if e != nil || len(hashValue) != 64 {
		fail(w, 404, "photo not found")
		return
	}
	path := filepath.Join(s.dataDir, "objects", hashValue[:2], hashValue[2:4], hashValue)
	if (r.URL.Query().Get("view") == "1" || r.URL.Query().Get("thumb") == "1") && r.URL.Query().Get("download") != "1" {
		var err error
		path, err = s.photoViewSize(path, hashValue, kind, rotation, r.URL.Query().Get("thumb") == "1")
		if err != nil {
			fail(w, 500, "photo view unavailable")
			return
		}
	}
	w.Header().Set("Content-Type", kind)
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeDownloadName(name)}))
	} else {
		w.Header().Set("Content-Disposition", "inline")
	}
	http.ServeFile(w, r, path)
}
func (s *Server) frontend(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") {
		fail(w, 404, "not found")
		return
	}
	route := filepath.Clean("/" + r.URL.Path)
	path := filepath.Join(s.webDir, route)
	if info, e := os.Stat(path); e == nil && !info.IsDir() {
		if kind := mime.TypeByExtension(filepath.Ext(path)); kind != "" {
			w.Header().Set("Content-Type", kind)
		}
		http.ServeFile(w, r, path)
		return
	}
	if route == "/assets" || strings.HasPrefix(route, "/assets/") {
		w.Header().Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	// Revalidate the entry page so a new build's asset URLs are picked up.
	w.Header().Set("Cache-Control", "no-cache")
	http.ServeFile(w, r, filepath.Join(s.webDir, "index.html"))
}
func clientAddress(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
func loopbackProxy(r *http.Request) bool {
	return net.ParseIP(clientAddress(r)).IsLoopback() && os.Getenv("TRUST_PROXY") == "loopback"
}
func (s *Server) requestSecure(r *http.Request) bool {
	return r.TLS != nil || strings.HasPrefix(s.publicURL, "https://") || (loopbackProxy(r) && r.Header.Get("X-Forwarded-Proto") == "https")
}
func (s *Server) sameOrigin(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, e := url.Parse(origin)
	if e != nil {
		return false
	}
	if s.publicURL != "" {
		p, e := url.Parse(s.publicURL)
		return e == nil && u.Scheme == p.Scheme && u.Host == p.Host
	}
	if loopbackProxy(r) {
		if host, proto := r.Header.Get("X-Forwarded-Host"), r.Header.Get("X-Forwarded-Proto"); host != "" && proto != "" {
			return u.Host == host && u.Scheme == proto
		}
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return u.Host == r.Host && u.Scheme == scheme
}
func csrf(s *Server, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" && !s.sameOrigin(r) {
			fail(w, 403, "origin mismatch")
			return
		}
		next.ServeHTTP(w, r)
	})
}
