package scheduler

import (
	"context"
	"log"
	"sync"
	"time"

	"gomon/internal/checker"
	"gomon/internal/model"
)

type MonitorRepository interface {
	ClaimDue(context.Context, int) ([]model.Monitor, error)
	SaveCheck(context.Context, model.Check) error
	UpdateSSLExpiry(context.Context, int64, time.Time) error
}

type IncidentRepository interface {
	Open(context.Context, int64, string, int) (model.Incident, bool, error)
	Touch(context.Context, int64, string, int) error
	Resolve(context.Context, int64) (model.Incident, bool, error)
}

type Checker func(context.Context, model.Monitor) checker.Result

// Event dikirim hanya pada transisi up->down dan down->up, bukan setiap cek.
type Event struct {
	Monitor  model.Monitor
	Incident model.Incident
	Result   checker.Result
	Up       bool
}

type Scheduler struct {
	monitors  MonitorRepository
	incidents IncidentRepository
	check     Checker
	// Dipanggil sinkron dari worker; isi dengan notifier async di Fase 4. Boleh nil.
	OnTransition func(Event)

	tick    time.Duration
	workers int
	batch   int
}

func New(monitors MonitorRepository, incidents IncidentRepository, check Checker) *Scheduler {
	return &Scheduler{
		monitors:  monitors,
		incidents: incidents,
		check:     check,
		tick:      5 * time.Second,
		workers:   8,
		batch:     50,
	}
}

func (s *Scheduler) Run(ctx context.Context) error {
	ticker := time.NewTicker(s.tick)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
			if _, err := s.RunOnce(ctx); err != nil {
				log.Printf("scheduler: %v", err)
			}
		}
	}
}

// RunOnce klaim monitor jatuh tempo, lalu cek paralel dibatasi workers.
func (s *Scheduler) RunOnce(ctx context.Context) (int, error) {
	due, err := s.monitors.ClaimDue(ctx, s.batch)
	if err != nil {
		return 0, err
	}

	sem := make(chan struct{}, s.workers)
	var wg sync.WaitGroup
	for _, m := range due {
		wg.Add(1)
		sem <- struct{}{}
		go func(m model.Monitor) {
			defer wg.Done()
			defer func() { <-sem }()
			s.process(ctx, m)
		}(m)
	}
	wg.Wait()
	return len(due), nil
}

func (s *Scheduler) process(ctx context.Context, m model.Monitor) {
	result := s.check(ctx, m)

	record := model.Check{
		MonitorID: m.ID,
		Status:    result.Status,
		LatencyMS: &result.LatencyMS,
	}
	if result.StatusCode != 0 {
		record.StatusCode = &result.StatusCode
	}
	if result.Error != "" {
		record.Error = &result.Error
	}
	if err := s.monitors.SaveCheck(ctx, record); err != nil {
		log.Printf("scheduler: save check monitor %d: %v", m.ID, err)
	}

	if result.SSLExpiresAt != nil {
		if err := s.monitors.UpdateSSLExpiry(ctx, m.ID, *result.SSLExpiresAt); err != nil {
			log.Printf("scheduler: update ssl monitor %d: %v", m.ID, err)
		}
	}

	if result.Status == checker.StatusDown {
		s.onDown(ctx, m, result)
		return
	}
	s.onUp(ctx, m, result)
}

func (s *Scheduler) onDown(ctx context.Context, m model.Monitor, result checker.Result) {
	incident, opened, err := s.incidents.Open(ctx, m.ID, result.Error, result.StatusCode)
	if err != nil {
		log.Printf("scheduler: open incident monitor %d: %v", m.ID, err)
		return
	}
	if !opened {
		if err := s.incidents.Touch(ctx, m.ID, result.Error, result.StatusCode); err != nil {
			log.Printf("scheduler: touch incident monitor %d: %v", m.ID, err)
		}
		return
	}
	s.emit(Event{Monitor: m, Incident: incident, Result: result, Up: false})
}

func (s *Scheduler) onUp(ctx context.Context, m model.Monitor, result checker.Result) {
	incident, resolved, err := s.incidents.Resolve(ctx, m.ID)
	if err != nil {
		log.Printf("scheduler: resolve incident monitor %d: %v", m.ID, err)
		return
	}
	if !resolved {
		return
	}
	s.emit(Event{Monitor: m, Incident: incident, Result: result, Up: true})
}

func (s *Scheduler) emit(ev Event) {
	if s.OnTransition != nil {
		s.OnTransition(ev)
	}
}
