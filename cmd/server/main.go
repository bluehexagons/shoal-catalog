package main

import (
	"log"
	"os"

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
	if len(os.Args) != 1 {
		log.Print("usage: shoal-catalog [restore ARCHIVE.zip] (set DATA_DIR for restore)")
		os.Exit(2)
	}
	if err := app.Run(); err != nil {
		log.Print(err)
		os.Exit(1)
	}
}
