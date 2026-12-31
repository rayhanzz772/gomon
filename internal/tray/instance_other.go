//go:build !windows

package tray

type InstanceLock struct{}

func AcquireInstanceLock() (*InstanceLock, bool, error) { return &InstanceLock{}, true, nil }

func (l *InstanceLock) Release() {}
