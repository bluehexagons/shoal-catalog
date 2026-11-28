package app

import (
	"database/sql"
	"net/url"
	"path/filepath"

	"github.com/ncruces/go-sqlite3/driver"
	"github.com/ncruces/go-sqlite3/ext/fts5"
)

func openRuntimeDatabase(dataDir string) (*sql.DB, error) {
	// These settings belong to each connection, including replacements opened
	// after cancellation or a driver error. A startup-only PRAGMA is insufficient.
	options := url.Values{
		"_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "journal_mode(WAL)"},
		"_txlock": {"deferred"},
	}
	db, err := openSQLiteFile(filepath.Join(dataDir, "cardhoard.sqlite3"), options.Encode())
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
	if options != "" {
		if dsn.RawQuery != "" {
			dsn.RawQuery += "&"
		}
		dsn.RawQuery += options
	}
	return driver.Open(dsn.String(), fts5.Register)
}

func sqliteFileURI(filename string) (url.URL, error) {
	absolute, err := filepath.Abs(filename)
	// Escape filename characters that SQLite and its driver interpret as URI syntax.
	return url.URL{Scheme: "file", Path: absolute, RawQuery: filenameOptions()}, err
}
