package scheduler

import (
	"context"
	"sync"
	"testing"
	"time"

	"gomon/internal/checker"
	"gomon/internal/model"
)

type fakeMonitors struct {
	due       []model.Monitor
	saved     []model.Check
	sslID     int64
	sslExpiry time.Time
}

func (f *fakeMonitors) ClaimDue(context.Context, int) ([]model.Monitor, error) { return f.due, nil }
func (f *fakeMonitors) SaveCheck(_ context.Context, in model.Check) error {
	f.saved = append(f.saved, in)
	return nil
}
func (f *fakeMonitors) UpdateSSLExpiry(_ context.Context, id int64, expiry time.Time) error {
	f.sslID, f.sslExpiry = id, expiry
	return nil
}

type fakeIncidents struct {
	mu        sync.Mutex
	open      bool
	openCount int
	touches   int
	resolves  int
}

func (f *fakeIncidents) Open(context.Context, int64, string, int) (model.Incident, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.open {
		return model.Incident{}, false, nil
	}
	f.open = true
	f.openCount++
	return model.Incident{ID: 1}, true, nil
}

func (f *fakeIncidents) Touch(context.Context, int64, string, int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.touches++
	return nil
}

func (f *fakeIncidents) Resolve(context.Context, int64) (model.Incident, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.resolves++
	if !f.open {
		return model.Incident{}, false, nil
	}
	f.open = false
	return model.Incident{ID: 1}, true, nil
}

func TestDownOpensIncidentOnce(t *testing.T) {
	monitors := &fakeMonitors{due: []model.Monitor{{ID: 7, URL: "https://example.com"}}}
	incidents := &fakeIncidents{}
	var events []Event

	s := New(monitors, incidents, func(context.Context, model.Monitor) checker.Result {
		return checker.Result{Status: checker.StatusDown, StatusCode: 500, LatencyMS: 42, Error: "unexpected status 500"}
	})
	s.OnTransition = func(ev Event) { events = append(events, ev) }

	ctx := context.Background()
	if _, err := s.RunOnce(ctx); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if _, err := s.RunOnce(ctx); err != nil {
		t.Fatalf("RunOnce kedua: %v", err)
	}

	if len(monitors.saved) != 2 {
		t.Fatalf("saved checks = %d, want 2", len(monitors.saved))
	}
	if monitors.saved[0].Status != checker.StatusDown || monitors.saved[0].StatusCode == nil || *monitors.saved[0].StatusCode != 500 {
		t.Fatalf("check pertama = %+v", monitors.saved[0])
	}
	if incidents.openCount != 1 {
		t.Fatalf("incident dibuka %d kali, want 1", incidents.openCount)
	}
	if incidents.touches != 1 {
		t.Fatalf("touch = %d, want 1", incidents.touches)
	}
	if len(events) != 1 || events[0].Up {
		t.Fatalf("events = %+v, want tepat satu event down", events)
	}
}

func TestUpResolvesIncident(t *testing.T) {
	monitors := &fakeMonitors{due: []model.Monitor{{ID: 7, URL: "https://example.com"}}}
	incidents := &fakeIncidents{open: true}
	var events []Event

	s := New(monitors, incidents, func(context.Context, model.Monitor) checker.Result {
		return checker.Result{Status: checker.StatusUp, StatusCode: 200, LatencyMS: 10}
	})
	s.OnTransition = func(ev Event) { events = append(events, ev) }

	if _, err := s.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}

	if len(events) != 1 || !events[0].Up {
		t.Fatalf("events = %+v, want tepat satu event up", events)
	}
}

func TestSSLExpirySaved(t *testing.T) {
	expiry := time.Now().Add(30 * 24 * time.Hour)
	monitors := &fakeMonitors{due: []model.Monitor{{ID: 9, URL: "https://example.com"}}}

	s := New(monitors, &fakeIncidents{}, func(context.Context, model.Monitor) checker.Result {
		return checker.Result{Status: checker.StatusUp, StatusCode: 200, SSLExpiresAt: &expiry}
	})

	if _, err := s.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	if monitors.sslID != 9 || !monitors.sslExpiry.Equal(expiry) {
		t.Fatalf("ssl tersimpan = id %d expiry %v, want 9/%v", monitors.sslID, monitors.sslExpiry, expiry)
	}
}

func TestNoDueNoCheck(t *testing.T) {
	called := false
	s := New(&fakeMonitors{}, &fakeIncidents{}, func(context.Context, model.Monitor) checker.Result {
		called = true
		return checker.Result{Status: checker.StatusUp}
	})

	n, err := s.RunOnce(context.Background())
	if err != nil || n != 0 || called {
		t.Fatalf("n=%d err=%v checker_dipanggil=%v, want 0/nil/false", n, err, called)
	}
}
