//go:build windows

package tray

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestStartupValueRoundTrip(t *testing.T) {
	keyPath := `Software\GomonTrayTest`
	registry.DeleteKey(registry.CURRENT_USER, keyPath)
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, keyPath) })

	want := `C:\Program Files\Gomon\gomon-tray.exe`
	if err := setStartupValue(keyPath, "GomonTrayTest", want); err != nil {
		t.Fatalf("setStartupValue() error = %v", err)
	}
	key, err := registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := key.GetStringValue("GomonTrayTest")
	key.Close()
	if err != nil {
		t.Fatal(err)
	}
	if got != `"`+want+`"` {
		t.Fatalf("startup value = %q, want quoted path", got)
	}

	if err := removeStartupValue(keyPath, "GomonTrayTest"); err != nil {
		t.Fatalf("removeStartupValue() error = %v", err)
	}
	if err := removeStartupValue(keyPath, "GomonTrayTest"); err != nil {
		t.Fatalf("removeStartupValue() second call error = %v", err)
	}
	key, err = registry.OpenKey(registry.CURRENT_USER, keyPath, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer key.Close()
	if _, _, err := key.GetStringValue("GomonTrayTest"); !errors.Is(err, registry.ErrNotExist) {
		t.Fatalf("value masih ada, err = %v", err)
	}
}

func TestInstanceLock(t *testing.T) {
	name := `Local\GomonTrayTestLock`
	first, ok, err := acquireInstanceLock(name)
	if err != nil || !ok {
		t.Fatalf("acquire pertama: ok=%v err=%v", ok, err)
	}
	defer first.Release()

	second, ok, err := acquireInstanceLock(name)
	if err != nil {
		t.Fatalf("acquire kedua error = %v", err)
	}
	if ok {
		second.Release()
		t.Fatal("acquire kedua harusnya gagal karena mutex sudah dipegang")
	}

	first.Release()
	third, ok, err := acquireInstanceLock(name)
	if err != nil || !ok {
		t.Fatalf("acquire setelah release: ok=%v err=%v", ok, err)
	}
	third.Release()
}
