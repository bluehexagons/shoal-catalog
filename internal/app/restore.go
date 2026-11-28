package app

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

const (
	maxArchiveBytes   uint64 = 100 << 30
	maxArchiveEntries        = 100000
	// Accommodate the manifest for every permitted object, including legacy indentation.
	maxManifestBytes = 32 << 20
)

var objectName = regexp.MustCompile(`^objects/([0-9a-f]{2})/([0-9a-f]{2})/([0-9a-f]{64})$`)

func acquireDataLock(dataDir string) (*os.File, error) {
	file, err := os.OpenFile(filepath.Join(dataDir, ".lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = unix.Flock(int(file.Fd()), unix.LOCK_EX|unix.LOCK_NB); err != nil {
		file.Close()
		return nil, fmt.Errorf("data directory is already in use: %w", err)
	}
	return file, nil
}
func releaseDataLock(file *os.File) { _ = unix.Flock(int(file.Fd()), unix.LOCK_UN); _ = file.Close() }

// Restore validates an archive before replacing the target. The old directory remains
// beside the restored one for operator rollback. The server must be stopped.
func Restore(dataDir, archivePath string) error {
	return restore(dataDir, archivePath, os.Rename)
}

func restore(dataDir, archivePath string, retain func(string, string) error) error {
	if dataDir == "" {
		return errors.New("DATA_DIR must be set for restore")
	}
	target, err := filepath.Abs(dataDir)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(target, 0700); err != nil {
		return err
	}
	info, err := os.Lstat(target)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return errors.New("DATA_DIR must be a real directory")
	}
	lock, err := acquireDataLock(target)
	if err != nil {
		return err
	}
	defer releaseDataLock(lock)
	archive, err := zip.OpenReader(archivePath)
	if err != nil {
		return err
	}
	defer archive.Close()
	if len(archive.File) > maxArchiveEntries {
		return errors.New("too many archive entries")
	}
	var manifest archiveManifest
	files := make(map[string]*zip.File, len(archive.File))
	total := uint64(0)
	for _, f := range archive.File {
		name := f.Name
		if _, exists := files[name]; exists {
			return fmt.Errorf("duplicate archive entry: %s", name)
		}
		if f.FileInfo().Mode().IsRegular() == false {
			return fmt.Errorf("non-regular archive entry: %s", name)
		}
		if name != "database.sqlite" && name != "README.txt" && name != "manifest.json" && !validObjectName(name) {
			return fmt.Errorf("unsafe archive entry: %s", name)
		}
		if f.UncompressedSize64 > maxArchiveBytes-total {
			return errors.New("archive exceeds size limit")
		}
		total += f.UncompressedSize64
		files[name] = f
	}
	mf := files["manifest.json"]
	if mf == nil || files["database.sqlite"] == nil {
		return errors.New("archive is missing required entries")
	}
	if mf.UncompressedSize64 > maxManifestBytes {
		return errors.New("manifest is too large")
	}
	manifestReader, err := mf.Open()
	if err != nil {
		return err
	}
	body, err := io.ReadAll(io.LimitReader(manifestReader, maxManifestBytes+1))
	manifestReader.Close()
	if err != nil {
		return fmt.Errorf("read archive manifest: %w", err)
	}
	if len(body) > maxManifestBytes {
		return errors.New("manifest is too large")
	}
	if err = json.Unmarshal(body, &manifest); err != nil {
		return fmt.Errorf("invalid archive manifest: %w", err)
	}
	if manifest.Format != "cardhoard-archive-v1" {
		return fmt.Errorf("unsupported archive format: %s", manifest.Format)
	}
	declared := map[string]archiveEntry{}
	for _, entry := range manifest.Entries {
		if entry.Path == "manifest.json" || files[entry.Path] == nil {
			return fmt.Errorf("invalid manifest entry: %s", entry.Path)
		}
		if _, exists := declared[entry.Path]; exists {
			return fmt.Errorf("duplicate manifest entry: %s", entry.Path)
		}
		if entry.Size < 0 || uint64(entry.Size) != files[entry.Path].UncompressedSize64 || len(entry.SHA256) != 64 {
			return fmt.Errorf("invalid manifest metadata: %s", entry.Path)
		}
		if validObjectName(entry.Path) && filepath.Base(entry.Path) != entry.SHA256 {
			return fmt.Errorf("object hash does not match manifest checksum: %s", entry.Path)
		}
		declared[entry.Path] = entry
	}
	if len(declared) != len(files)-1 {
		return errors.New("archive has unlisted payload entries")
	}
	parent := filepath.Dir(target)
	stage, err := os.MkdirTemp(parent, "."+filepath.Base(target)+".restore-*")
	if err != nil {
		return err
	}
	cleanupStage := true
	defer func() {
		if cleanupStage {
			os.RemoveAll(stage)
		}
	}()
	for _, f := range archive.File {
		if f.Name == "manifest.json" {
			continue
		}
		entry := declared[f.Name]
		dst := filepath.Join(stage, filepath.FromSlash(f.Name))
		if err = os.MkdirAll(filepath.Dir(dst), 0700); err != nil {
			return err
		}
		source, e := f.Open()
		if e != nil {
			return e
		}
		output, e := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			source.Close()
			return e
		}
		digest := sha256.New()
		n, e := io.Copy(io.MultiWriter(output, digest), io.LimitReader(source, entry.Size+1))
		if e == nil {
			e = output.Sync()
		}
		if closeErr := output.Close(); e == nil {
			e = closeErr
		}
		source.Close()
		if e != nil {
			return e
		}
		if n != entry.Size || hex.EncodeToString(digest.Sum(nil)) != entry.SHA256 {
			return fmt.Errorf("checksum mismatch: %s", f.Name)
		}
	}
	database, err := openSQLiteFile(filepath.Join(stage, "database.sqlite"), "mode=rw")
	if err != nil {
		return err
	}
	defer database.Close()
	var version int
	if err = database.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return err
	}
	if version < 1 || version > schemaVersion {
		return fmt.Errorf("unsupported database schema: %d", version)
	}
	var integrity string
	if err = database.QueryRow(`PRAGMA integrity_check`).Scan(&integrity); err != nil {
		return err
	}
	if integrity != "ok" {
		return fmt.Errorf("database integrity failed: %s", integrity)
	}
	fk, err := database.Query(`PRAGMA foreign_key_check`)
	if err != nil {
		return err
	}
	if fk.Next() {
		fk.Close()
		return errors.New("database foreign keys are invalid")
	}
	if err = fk.Err(); err != nil {
		return err
	}
	fk.Close()
	mediaQuery := `SELECT DISTINCT object_hash FROM photos`
	if version >= 7 {
		mediaQuery = `SELECT object_hash FROM photos UNION SELECT object_hash FROM receipts`
	}
	rows, err := database.Query(mediaQuery)
	if err != nil {
		return err
	}
	for rows.Next() {
		var h string
		if err = rows.Scan(&h); err != nil {
			break
		}
		if len(h) != 64 {
			err = fmt.Errorf("invalid database media hash")
			break
		}
		name := "objects/" + h[:2] + "/" + h[2:4] + "/" + h
		if !validObjectName(name) || files[name] == nil {
			err = fmt.Errorf("missing database media: %s", h)
			break
		}
	}
	if err == nil {
		err = rows.Err()
	}
	rows.Close()
	if err != nil {
		return err
	}
	if _, err = database.Exec(`DELETE FROM sessions; PRAGMA journal_mode=DELETE; VACUUM;`); err != nil {
		return err
	}
	database.Close()
	if err = os.Rename(filepath.Join(stage, "database.sqlite"), filepath.Join(stage, "cardhoard.sqlite3")); err != nil {
		return err
	}
	stageLock, err := acquireDataLock(stage)
	if err != nil {
		return err
	}
	defer releaseDataLock(stageLock)
	backup := target + ".before-restore-" + time.Now().UTC().Format("20060102T150405")
	if _, err = os.Stat(backup); err == nil {
		return fmt.Errorf("backup path already exists: %s", backup)
	}
	if err = unix.Renameat2(unix.AT_FDCWD, stage, unix.AT_FDCWD, target, unix.RENAME_EXCHANGE); err != nil {
		return fmt.Errorf("atomic restore switch unavailable: %w", err)
	}
	// After the exchange, stage contains the original data. Never clean it up,
	// even when moving it to the rollback directory fails.
	cleanupStage = false
	if err = retain(stage, backup); err != nil {
		return fmt.Errorf("restored data is active; prior data remains at %s: %w", stage, err)
	}
	log.Printf("restore complete; previous data retained at %s", backup)
	return nil
}
func validObjectName(name string) bool {
	parts := objectName.FindStringSubmatch(name)
	return parts != nil && strings.HasPrefix(parts[3], parts[1]+parts[2])
}
