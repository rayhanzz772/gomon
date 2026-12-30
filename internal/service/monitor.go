package service

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"gomon/internal/model"
)

// MaxMonitors batas total monitor terdaftar (termasuk yang disabled).
const MaxMonitors = 50

type MonitorRepository interface {
	Create(context.Context, model.MonitorInput, bool, bool, bool) (model.Monitor, error)
	Count(context.Context) (int64, error)
	List(context.Context) ([]model.Monitor, error)
	Get(context.Context, int64) (model.Monitor, error)
	Update(context.Context, int64, model.MonitorInput, bool, bool, bool) (model.Monitor, error)
	Delete(context.Context, int64) error
	History(context.Context, int64, int) ([]model.HistoryBucket, error)
}

type Monitor struct {
	repo MonitorRepository
}

func NewMonitor(repo MonitorRepository) *Monitor {
	return &Monitor{repo: repo}
}

func (s *Monitor) Create(ctx context.Context, in model.MonitorInput) (model.Monitor, error) {
	in, err := normalize(in)
	if err != nil {
		return model.Monitor{}, err
	}
	count, err := s.repo.Count(ctx)
	if err != nil {
		return model.Monitor{}, err
	}
	if count >= MaxMonitors {
		return model.Monitor{}, fmt.Errorf("%w: maksimal %d monitor", model.ErrMonitorLimitReached, MaxMonitors)
	}
	return s.repo.Create(ctx, in, boolOr(in.Enabled, true), boolOr(in.NotifyTelegram, true), boolOr(in.NotifyEmail, false))
}

func (s *Monitor) List(ctx context.Context) ([]model.Monitor, error) {
	return s.repo.List(ctx)
}

func (s *Monitor) Get(ctx context.Context, id int64) (model.Monitor, error) {
	return s.repo.Get(ctx, id)
}

func (s *Monitor) Update(ctx context.Context, id int64, in model.MonitorInput) (model.Monitor, error) {
	in, err := normalize(in)
	if err != nil {
		return model.Monitor{}, err
	}
	return s.repo.Update(ctx, id, in, boolOr(in.Enabled, true), boolOr(in.NotifyTelegram, true), boolOr(in.NotifyEmail, false))
}

func (s *Monitor) Delete(ctx context.Context, id int64) error {
	return s.repo.Delete(ctx, id)
}

// History mengembalikan bucket per jam untuk satu monitor.
func (s *Monitor) History(ctx context.Context, id int64, hours int) ([]model.HistoryBucket, error) {
	if hours < 1 || hours > 720 {
		return nil, fmt.Errorf("%w: hours harus 1-720", model.ErrInvalidInput)
	}
	if _, err := s.repo.Get(ctx, id); err != nil {
		return nil, err
	}
	return s.repo.History(ctx, id, hours)
}

// normalize menerapkan default dan menolak nilai yang bikin scheduler berputar terlalu cepat.
func normalize(in model.MonitorInput) (model.MonitorInput, error) {
	in.Name = strings.TrimSpace(in.Name)
	in.URL = strings.TrimSpace(in.URL)
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	if in.Method == "" {
		in.Method = "GET"
	}
	if in.IntervalSeconds == 0 {
		in.IntervalSeconds = 60
	}
	if in.TimeoutMS == 0 {
		in.TimeoutMS = 10000
	}
	if in.ExpectedStatus == 0 {
		in.ExpectedStatus = 200
	}

	if in.Name == "" {
		return in, fmt.Errorf("%w: name wajib diisi", model.ErrInvalidInput)
	}
	u, err := url.Parse(in.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return in, fmt.Errorf("%w: url harus http atau https", model.ErrInvalidInput)
	}
	if in.Method != "GET" && in.Method != "HEAD" {
		return in, fmt.Errorf("%w: method hanya GET atau HEAD", model.ErrInvalidInput)
	}
	if in.IntervalSeconds < 10 {
		return in, fmt.Errorf("%w: interval_seconds minimal 10", model.ErrInvalidInput)
	}
	if in.TimeoutMS < 1000 {
		return in, fmt.Errorf("%w: timeout_ms minimal 1000", model.ErrInvalidInput)
	}
	if in.ExpectedStatus < 100 || in.ExpectedStatus > 599 {
		return in, fmt.Errorf("%w: expected_status harus 100-599", model.ErrInvalidInput)
	}
	return in, nil
}

func boolOr(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}
