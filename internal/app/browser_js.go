package app

import (
	"net/http"
	"os"
	"path/filepath"
)

// OpenBrowser starts the API against the dedicated worker's local filesystem.
func OpenBrowser(dataDir, publicURL string) (http.Handler, error) {
	if err := os.MkdirAll(filepath.Join(dataDir, "objects"), 0700); err != nil {
		return nil, err
	}
	db, err := openRuntimeDatabase(dataDir)
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		db.Close()
		return nil, err
	}
	s := &Server{db: db, dataDir: dataDir, publicURL: publicURL, local: true}
	mux := http.NewServeMux()
	s.registerAPI(mux)
	return security(csrf(s, mux)), nil
}
