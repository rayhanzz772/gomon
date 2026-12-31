//go:build !windows

package tray

import "errors"

var errStartupUnsupported = errors.New("autostart hanya didukung di Windows")

func InstallStartup() error   { return errStartupUnsupported }
func UninstallStartup() error { return errStartupUnsupported }
