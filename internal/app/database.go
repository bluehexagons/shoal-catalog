package app

import (
	"database/sql"
	"net/url"
	"path/filepath"
)

func openRuntimeDatabase(dataDir string) (*sql.DB, error) {
	filename, err := filepath.Abs(filepath.Join(dataDir, "cardhoard.sqlite3"))
	if err != nil {
		return nil, err
	}
	// These settings belong to each connection, including replacements opened
	// after cancellation or a driver error. A startup-only PRAGMA is insufficient.
	dsn := url.URL{Scheme: "file", Path: filename, RawQuery: "_foreign_keys=1&_busy_timeout=5000&_journal_mode=WAL"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}
