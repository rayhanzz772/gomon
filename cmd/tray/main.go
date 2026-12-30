package main

import (
	"log"
	"os"
	"path/filepath"

	"gomon/internal/app"
	"gomon/internal/tray"
)

func main() {
	if f := setupLog(); f != nil {
		defer f.Close()
		log.SetOutput(f)
	}
	if err := app.RunTray(); err != nil {
		log.Printf("gomon tray: %v", err)
		tray.Notify("Gomon gagal berjalan", err.Error())
	}
}

func setupLog() *os.File {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = os.TempDir()
	} else {
		dir = filepath.Join(dir, "gomon")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil
	}
	f, err := os.OpenFile(filepath.Join(dir, "tray.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil
	}
	return f
}
