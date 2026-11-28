package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestResetOwnerPasswordRevokesSessions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "data ?#%'")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	db, err := openRuntimeDatabase(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO users(id,username,password_hash) VALUES('u','owner',?)`, passwordHash("old-password-123")); err != nil {
		t.Fatal(err)
	}
	if _, err = db.Exec(`INSERT INTO sessions VALUES('token','u','2099-01-01T00:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = ResetOwnerPassword(dir, "new-password-456"); err != nil {
		t.Fatal(err)
	}
	db, err = openSQLiteFile(filepath.Join(dir, "cardhoard.sqlite3"), "mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var stored string
	if err = db.QueryRow(`SELECT password_hash FROM users WHERE username='owner'`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if !verifyPassword(stored, "new-password-456") || verifyPassword(stored, "old-password-123") {
		t.Fatal("owner password was not replaced")
	}
	var sessions int
	if err = db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&sessions); err != nil || sessions != 0 {
		t.Fatalf("sessions: %d, %v", sessions, err)
	}
}

func TestResetOwnerPasswordRequiresStoppedServiceAndSingleOwner(t *testing.T) {
	dir := t.TempDir()
	db, err := openSQLiteFile(filepath.Join(dir, "cardhoard.sqlite3"), "")
	if err != nil {
		t.Fatal(err)
	}
	if err = migrate(db); err != nil {
		t.Fatal(err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	if err = ResetOwnerPassword(dir, "new-password-456"); err == nil || !strings.Contains(err.Error(), "exactly one owner") {
		t.Fatalf("missing owner accepted: %v", err)
	}
	lock, err := acquireDataLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer releaseDataLock(lock)
	if err = ResetOwnerPassword(dir, "new-password-456"); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("active service accepted: %v", err)
	}
}

func TestResetOwnerPasswordRejectsUnsafeInputs(t *testing.T) {
	dir := t.TempDir()
	if err := ResetOwnerPassword(dir, "short"); err == nil {
		t.Fatal("short password accepted")
	}
	if err := ResetOwnerPassword("relative", "new-password-456"); err == nil {
		t.Fatal("relative data path accepted")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := ResetOwnerPassword(link, "new-password-456"); err == nil {
		t.Fatal("symlinked data directory accepted")
	}
}
