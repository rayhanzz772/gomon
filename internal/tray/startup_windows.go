//go:build windows

package tray

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

const (
	startupRunKey = `Software\Microsoft\Windows\CurrentVersion\Run`
	startupValue  = "GomonTray"
)

// InstallStartup mendaftarkan exe saat ini di HKCU Run agar berjalan saat login.
func InstallStartup() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("lokasi exe: %w", err)
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return fmt.Errorf("lokasi exe: %w", err)
	}
	if err := setStartupValue(startupRunKey, startupValue, exe); err != nil {
		return err
	}
	return nil
}

// UninstallStartup menghapus entri HKCU Run; aman dipanggil bila belum terpasang.
func UninstallStartup() error {
	return removeStartupValue(startupRunKey, startupValue)
}

func setStartupValue(keyPath, valueName, exe string) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("buka registry startup: %w", err)
	}
	defer key.Close()
	if err := key.SetStringValue(valueName, `"`+exe+`"`); err != nil {
		return fmt.Errorf("tulis registry startup: %w", err)
	}
	return nil
}

func removeStartupValue(keyPath, valueName string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.SET_VALUE)
	if err != nil {
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("buka registry startup: %w", err)
	}
	defer key.Close()
	if err := key.DeleteValue(valueName); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("hapus registry startup: %w", err)
	}
	return nil
}
