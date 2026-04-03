package main

import (
	"log"
	"os"

	"github.com/gaikwadyash905/file_explorer/internal/ui"
)

func main() {
	startDir, _ := os.Getwd()

	program, err := ui.NewApp(startDir)
	if err != nil {
		log.Fatal(err)
	}
	_, err = program.Run()
	if err != nil {
		log.Fatal(err)
	}
}
