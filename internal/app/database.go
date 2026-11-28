package app

import (
	"database/sql"
	"net/url"
	"path/filepath"
)

func openRuntimeDatabase(dataDir string) (*sql.DB, error) {
	// These settings belong to each connection, including replacements opened
	// after cancellation or a driver error. A startup-only PRAGMA is insufficient.
	db, err := openSQLiteFile(filepath.Join(dataDir, "cardhoard.sqlite3"), "_foreign_keys=1&_busy_timeout=5000&_journal_mode=WAL")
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

func openSQLiteFile(filename, options string) (*sql.DB, error) {
	dsn, err := sqliteFileURI(filename)
	if err != nil {
		return nil, err
	}
	dsn.RawQuery = options
	return sql.Open("sqlite", dsn.String())
}

func sqliteFileURI(filename string) (url.URL, error) {
	absolute, err := filepath.Abs(filename)
	// Escape filename characters that SQLite and its driver interpret as URI syntax.
	return url.URL{Scheme: "file", Path: absolute}, err
}
