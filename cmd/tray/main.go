package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"

	"gomon/internal/app"
	"gomon/internal/config"
	"gomon/internal/tray"
)

func main() {
	if f := setupLog(); f != nil {
		defer f.Close()
		log.SetOutput(f)
	}
	if path, err := config.LoadDotEnv(); err != nil {
		log.Printf("gomon tray: .env: %v", err)
	} else if path != "" {
		log.Printf("gomon tray: memuat %s", path)
	}

	install := flag.Bool("install-startup", false, "daftarkan Gomon agar berjalan saat login Windows")
	uninstall := flag.Bool("uninstall-startup", false, "hapus Gomon dari startup Windows")
	flag.Parse()

	if *install && *uninstall {
		log.Printf("gomon tray: pilih salah satu dari --install-startup atau --uninstall-startup")
		return
	}
	if *install {
		if err := tray.InstallStartup(); err != nil {
			log.Printf("gomon tray: install startup: %v", err)
			_ = tray.Notify("Gomon gagal memasang startup", err.Error())
			os.Exit(1)
		}
		log.Printf("gomon tray: startup terpasang")
		return
	}
	if *uninstall {
		if err := tray.UninstallStartup(); err != nil {
			log.Printf("gomon tray: uninstall startup: %v", err)
			_ = tray.Notify("Gomon gagal menghapus startup", err.Error())
			os.Exit(1)
		}
		log.Printf("gomon tray: startup dihapus")
		return
	}

	lock, ok, err := tray.AcquireInstanceLock()
	if err != nil {
		log.Printf("gomon tray: %v", err)
		_ = tray.Notify("Gomon gagal berjalan", err.Error())
		return
	}
	if !ok {
		log.Printf("gomon tray: instance lain sudah berjalan")
		_ = tray.Notify("Gomon sudah berjalan", "Tray Gomon sudah aktif.")
		return
	}
	defer lock.Release()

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
