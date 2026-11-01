package app

import "database/sql"

// Paths are derived from the tree so renaming an ancestor updates every display.
const locationPaths = `WITH RECURSIVE paths(id,path) AS (
 SELECT l.id,l.name FROM locations l WHERE NOT EXISTS (SELECT 1 FROM location_parents p WHERE p.location_id=l.id)
 UNION ALL SELECT l.id,paths.path || ' / ' || l.name FROM paths JOIN location_parents p ON p.parent_id=paths.id JOIN locations l ON l.id=p.location_id
)`

func migrateLocations(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS location_parents(location_id TEXT PRIMARY KEY REFERENCES locations(id),parent_id TEXT NOT NULL REFERENCES locations(id),CHECK(location_id<>parent_id))`,
		`CREATE INDEX IF NOT EXISTS location_parents_parent ON location_parents(parent_id)`,
		`PRAGMA user_version=8`,
	} {
		if _, err = tx.Exec(q); err != nil {
			return err
		}
	}
	return tx.Commit()
}
