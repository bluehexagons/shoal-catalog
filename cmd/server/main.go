package main

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"

	"github.com/bluehexagons/shoal-catalog/internal/app"
)

func main() {
	if len(os.Args) == 3 && os.Args[1] == "restore" {
		if err := app.Restore(os.Getenv("DATA_DIR"), os.Args[2]); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) == 2 && os.Args[1] == "reset-owner-password" {
		// Read one extra byte beyond the largest valid password and CRLF so
		// password validation also rejects oversized input after truncation.
		secret, err := io.ReadAll(io.LimitReader(os.Stdin, 259))
		if err != nil {
			log.Print(err)
			os.Exit(1)
		}
		password := strings.TrimSuffix(strings.TrimSuffix(string(secret), "\n"), "\r")
		if err = app.ResetOwnerPassword(os.Getenv("DATA_DIR"), password); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		fmt.Println("Owner password reset; existing sessions revoked")
		return
	}
	if len(os.Args) != 1 {
		log.Print("usage: shoal-catalog [restore ARCHIVE.zip | reset-owner-password] (set DATA_DIR for maintenance)")
		os.Exit(2)
	}
	if err := app.Run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
