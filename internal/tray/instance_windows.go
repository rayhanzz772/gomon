//go:build windows

package tray

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

const instanceMutexName = `Local\GomonTray`

type InstanceLock struct {
	handle windows.Handle
}

// AcquireInstanceLock mencegah dua tray berjalan bersamaan. ok=false berarti
// instance lain sudah memegang mutex.
func AcquireInstanceLock() (*InstanceLock, bool, error) {
	return acquireInstanceLock(instanceMutexName)
}

func acquireInstanceLock(name string) (*InstanceLock, bool, error) {
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, false, err
	}
	h, err := windows.CreateMutex(nil, false, ptr)
	if err != nil {
		if h != 0 {
			windows.CloseHandle(h)
		}
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return nil, false, nil
		}
		return nil, false, fmt.Errorf("mutex: %w", err)
	}
	return &InstanceLock{handle: h}, true, nil
}

func (l *InstanceLock) Release() {
	if l != nil && l.handle != 0 {
		windows.CloseHandle(l.handle)
		l.handle = 0
	}
}
