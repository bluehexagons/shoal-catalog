package app

import (
	"errors"
	"net/url"
	"os"
	"syscall/js"
)

const (
	maxArchiveBytes      uint64 = 256 << 20
	maxImportExpanded           = maxArchiveBytes
	archiveExpandedError        = "archive exceeds the 256 MiB expanded size limit"
)

func runtimeDatabaseOptions() url.Values {
	return url.Values{
		"_pragma": {"foreign_keys(1)", "journal_mode(MEMORY)"},
		"_txlock": {"deferred"},
	}
}

func filenameOptions() string { return "nolock=1" }

// The dedicated worker holds an exclusive Web Lock and serializes requests.
func acquireDataLock(string) (*os.File, error) { return nil, nil }
func releaseDataLock(*os.File)                 {}

func exchangeDataDirs(stage, target string) error {
	if result := js.Global().Call("shoalExchange", stage, target).String(); result != "" {
		return errors.New(result)
	}
	return nil
}
