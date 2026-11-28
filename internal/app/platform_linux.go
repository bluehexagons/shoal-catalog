package app

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"
)

const (
	maxArchiveBytes      uint64 = 100 << 30
	maxImportExpanded           = 4 << 30
	archiveExpandedError        = "archive exceeds the 4 GB expanded size limit"
)

func runtimeDatabaseOptions() url.Values {
	return url.Values{
		"_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "journal_mode(WAL)"},
		"_txlock": {"deferred"},
	}
}

func filenameOptions() string { return "" }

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

func exchangeDataDirs(stage, target string) error {
	return unix.Renameat2(unix.AT_FDCWD, stage, unix.AT_FDCWD, target, unix.RENAME_EXCHANGE)
}
