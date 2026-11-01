package app

import "database/sql"

func migrateSearch(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS item_tags(item_id TEXT NOT NULL REFERENCES items(id),tag TEXT NOT NULL COLLATE NOCASE,PRIMARY KEY(item_id,tag))`,
		`CREATE INDEX IF NOT EXISTS item_tags_name ON item_tags(tag,item_id)`,
		`CREATE VIRTUAL TABLE IF NOT EXISTS item_search USING fts5(item_id UNINDEXED,title,sku,notes,kind,details,tags,tokenize='unicode61 remove_diacritics 2')`,
		`DELETE FROM item_search`,
		`INSERT INTO item_search(rowid,item_id,title,sku,notes,kind,details,tags) SELECT i.rowid,i.id,i.title,i.sku,i.notes,i.kind,i.details_json,COALESCE((SELECT group_concat(tag,' ') FROM item_tags WHERE item_id=i.id),'') FROM items i`,
		`CREATE TRIGGER IF NOT EXISTS item_search_insert AFTER INSERT ON items BEGIN INSERT INTO item_search(rowid,item_id,title,sku,notes,kind,details,tags) VALUES(new.rowid,new.id,new.title,new.sku,new.notes,new.kind,new.details_json,''); END`,
		`CREATE TRIGGER IF NOT EXISTS item_search_update AFTER UPDATE OF title,sku,notes,kind,details_json ON items BEGIN UPDATE item_search SET title=new.title,sku=new.sku,notes=new.notes,kind=new.kind,details=new.details_json WHERE rowid=new.rowid; END`,
		`CREATE TRIGGER IF NOT EXISTS item_search_delete AFTER DELETE ON items BEGIN DELETE FROM item_search WHERE rowid=old.rowid; END`,
		`CREATE TRIGGER IF NOT EXISTS item_tags_insert AFTER INSERT ON item_tags BEGIN UPDATE item_search SET tags=COALESCE((SELECT group_concat(tag,' ') FROM item_tags WHERE item_id=new.item_id),'') WHERE rowid=(SELECT rowid FROM items WHERE id=new.item_id); END`,
		`CREATE TRIGGER IF NOT EXISTS item_tags_delete AFTER DELETE ON item_tags BEGIN UPDATE item_search SET tags=COALESCE((SELECT group_concat(tag,' ') FROM item_tags WHERE item_id=old.item_id),'') WHERE rowid=(SELECT rowid FROM items WHERE id=old.item_id); END`,
		`PRAGMA user_version=9`,
	} {
		if _, err = tx.Exec(statement); err != nil {
			return err
		}
	}
	return tx.Commit()
}
