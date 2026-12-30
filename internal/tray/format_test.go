package tray

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"gomon/internal/model"
)

func f64(v float64) *float64 { return &v }

func TestStatusLine(t *testing.T) {
	d := model.Dashboard{DashboardStats: model.DashboardStats{Total: 6, Up: 5, Down: 1}}
	if got := StatusLine(d); got != "5 up · 1 down · 6 total" {
		t.Fatalf("status = %q", got)
	}
}

func TestMetricsLine(t *testing.T) {
	busy := 25.4
	snap := model.MetricsSnapshot{
		CPU:    &model.CPUMetrics{UsagePercent: f64(12.6)},
		Memory: &model.MemoryMetrics{UsagePercent: 70.2},
		Disk: &model.DiskMetrics{IO: []model.DiskIO{
			{Device: "D:", BusyPercent: f64(12)},
			{Device: "C:", BusyPercent: &busy},
		}},
	}
	if got := MetricsLine(snap); got != "CPU 13% · RAM 70% · SSD 25%" {
		t.Fatalf("metrics = %q", got)
	}
	if got := TaskbarText(snap); got != "CPU 13% | RAM 70% | SSD 25%" {
		t.Fatalf("taskbar = %q", got)
	}

	empty := MetricsLine(model.MetricsSnapshot{})
	if empty != "CPU – · RAM – · SSD –" {
		t.Fatalf("empty metrics = %q", empty)
	}
	if got := TaskbarText(model.MetricsSnapshot{}); got != "CPU – | RAM – | SSD –" {
		t.Fatalf("empty taskbar = %q", got)
	}

	noUsage := MetricsLine(model.MetricsSnapshot{
		CPU:  &model.CPUMetrics{},
		Disk: &model.DiskMetrics{IO: []model.DiskIO{{Device: "D:", BusyPercent: f64(50)}}},
	})
	if noUsage != "CPU – · RAM – · SSD 50%" {
		t.Fatalf("fallback metrics = %q", noUsage)
	}
}

func TestTooltip(t *testing.T) {
	d := model.Dashboard{DashboardStats: model.DashboardStats{Total: 1, Up: 1}}
	tip := Tooltip(d, model.MetricsSnapshot{})
	if !strings.HasPrefix(tip, "Gomon — 1 up · 0 down · 1 total\n") || !strings.Contains(tip, "CPU –") {
		t.Fatalf("tooltip = %q", tip)
	}
}

func TestNewOpenIncidents(t *testing.T) {
	resolved := time.Now()
	incidents := []model.Incident{
		{ID: 1, MonitorID: 10},
		{ID: 2, MonitorID: 11, ResolvedAt: &resolved},
		{ID: 3, MonitorID: 12},
	}
	seen := OpenIncidentIDs(incidents[:2])
	if len(seen) != 1 || !seen[1] {
		t.Fatalf("seen = %v", seen)
	}

	fresh := NewOpenIncidents(seen, incidents)
	if len(fresh) != 1 || fresh[0].ID != 3 {
		t.Fatalf("fresh = %+v", fresh)
	}
	all := NewOpenIncidents(nil, incidents)
	if len(all) != 2 {
		t.Fatalf("all = %+v", all)
	}
}

func TestIncidentName(t *testing.T) {
	d := model.Dashboard{Monitors: []model.DashboardMonitor{
		{Monitor: model.Monitor{ID: 7, Name: "API"}},
	}}
	if got := IncidentName(d, model.Incident{MonitorID: 7}); got != "API" {
		t.Fatalf("name = %q", got)
	}
	if got := IncidentName(d, model.Incident{MonitorID: 9, MonitorName: "Web"}); got != "Web" {
		t.Fatalf("name = %q", got)
	}
	if got := IncidentName(d, model.Incident{MonitorID: 9}); got != "#9" {
		t.Fatalf("name = %q", got)
	}
}

func TestEmbeddedIcons(t *testing.T) {
	if !bytes.HasPrefix(iconICO, []byte{0, 0, 1, 0}) {
		t.Fatal("icon.ico tidak valid")
	}
	if !bytes.HasPrefix(iconPNG, []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatal("icon.png tidak valid")
	}
}
