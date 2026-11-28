package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ResetOwnerPassword changes the sole owner's password while the service is stopped.
// All existing sessions are revoked in the same transaction.
func ResetOwnerPassword(dataDir, password string) error {
	if !filepath.IsAbs(dataDir) {
		return errors.New("DATA_DIR must be an absolute path")
	}
	if len(password) < hostedPasswordMin || len(password) > passwordMax {
		return fmt.Errorf("password must be %d–%d characters", hostedPasswordMin, passwordMax)
	}
	info, err := os.Lstat(dataDir)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("DATA_DIR must be an existing real directory")
	}
	database := filepath.Join(dataDir, "cardhoard.sqlite3")
	info, err = os.Lstat(database)
	if err != nil || !info.Mode().IsRegular() {
		return errors.New("owner database must be an existing regular file")
	}
	lock, err := acquireDataLock(dataDir)
	if err != nil {
		return err
	}
	defer releaseDataLock(lock)
	db, err := openSQLiteFile(database, "mode=rw")
	if err != nil {
		return err
	}
	defer db.Close()
	var version int
	if err = db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version < 1 || version > schemaVersion {
		return fmt.Errorf("unsupported database schema version %d", version)
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var count int
	if err = tx.QueryRow(`SELECT count(*) FROM users`).Scan(&count); err != nil {
		return err
	}
	if count != 1 {
		return fmt.Errorf("expected exactly one owner account, found %d", count)
	}
	if _, err = tx.Exec(`UPDATE users SET password_hash=?`, passwordHash(password)); err != nil {
		return err
	}
	if _, err = tx.Exec(`DELETE FROM sessions`); err != nil {
		return err
	}
	return tx.Commit()
}
