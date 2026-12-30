package config

import (
	"testing"
	"time"
)

func TestLoadMetricsInterval(t *testing.T) {
	t.Setenv("METRICS_INTERVAL", "")
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if cfg.MetricsInterval != 5*time.Second {
		t.Fatalf("default interval = %v, want 5s", cfg.MetricsInterval)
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
