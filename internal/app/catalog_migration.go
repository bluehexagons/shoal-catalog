package app

import "database/sql"

func migrateCatalogTools(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS acquisitions(id TEXT PRIMARY KEY,owner_id TEXT NOT NULL REFERENCES users(id),purchased_on TEXT NOT NULL,source TEXT NOT NULL,notes TEXT NOT NULL,currency TEXT NOT NULL,total_minor INTEGER CHECK(total_minor>=0),created_at TEXT NOT NULL,payload_hash TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS acquisition_items(item_id TEXT PRIMARY KEY REFERENCES items(id),acquisition_id TEXT NOT NULL REFERENCES acquisitions(id))`,
		`CREATE INDEX IF NOT EXISTS acquisition_items_purchase ON acquisition_items(acquisition_id)`,
		`CREATE TABLE IF NOT EXISTS receipts(id TEXT PRIMARY KEY,acquisition_id TEXT NOT NULL REFERENCES acquisitions(id),object_hash TEXT NOT NULL,name TEXT NOT NULL,mime TEXT NOT NULL,created_at TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS item_splits(child_id TEXT PRIMARY KEY REFERENCES items(id),source_id TEXT NOT NULL REFERENCES items(id),cost_minor INTEGER,created_at TEXT NOT NULL)`,
		`CREATE INDEX IF NOT EXISTS item_splits_source ON item_splits(source_id)`,
		`CREATE TABLE IF NOT EXISTS split_requests(id TEXT PRIMARY KEY,source_id TEXT NOT NULL REFERENCES items(id),payload_hash TEXT NOT NULL,result_json TEXT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS duplicate_decisions(first_id TEXT NOT NULL REFERENCES items(id),second_id TEXT NOT NULL REFERENCES items(id),created_at TEXT NOT NULL,PRIMARY KEY(first_id,second_id),CHECK(first_id<second_id))`,
		`CREATE INDEX IF NOT EXISTS items_duplicate_title ON items(collection_id,kind,title COLLATE NOCASE)`,
		`PRAGMA user_version=7`,
	} {
		if _, err = tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
