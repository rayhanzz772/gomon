package config

import (
	"testing"
	"time"
)

func TestLoadMetricsInterval(t *testing.T) {
	t.Setenv("METRICS_INTERVAL", "")
	t.Setenv("HOST", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MetricsInterval != 3*time.Second {
		t.Fatalf("default interval = %v, want 3s", cfg.MetricsInterval)
	}
	if cfg.Host != "0.0.0.0" {
		t.Fatalf("default host = %q, want 0.0.0.0", cfg.Host)
	}

	t.Setenv("HOST", "127.0.0.1")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.Host != "127.0.0.1" {
		t.Fatalf("host = %q, want 127.0.0.1", cfg.Host)
	}

	t.Setenv("METRICS_INTERVAL", "2s")
	cfg, err = Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MetricsInterval != 2*time.Second {
		t.Fatalf("interval = %v, want 2s", cfg.MetricsInterval)
	}

	for _, bad := range []string{"500ms", "abc", "-1s"} {
		t.Setenv("METRICS_INTERVAL", bad)
		if _, err := Load(); err == nil {
			t.Fatalf("METRICS_INTERVAL %q harus ditolak", bad)
		}
	}
}
