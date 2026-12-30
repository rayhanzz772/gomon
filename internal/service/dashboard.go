package service

import (
	"context"

	"gomon/internal/model"
)

type DashboardRepository interface {
	Stats(context.Context) (model.DashboardStats, error)
	Monitors(context.Context) ([]model.DashboardMonitor, error)
}

type IncidentLister interface {
	ListRecent(context.Context, int) ([]model.Incident, error)
}

type Dashboard struct {
	repo      DashboardRepository
	incidents IncidentLister
}

func NewDashboard(repo DashboardRepository, incidents IncidentLister) *Dashboard {
	return &Dashboard{repo: repo, incidents: incidents}
}

func (s *Dashboard) Get(ctx context.Context) (model.Dashboard, error) {
	stats, err := s.repo.Stats(ctx)
	if err != nil {
		return model.Dashboard{}, err
	}
	monitors, err := s.repo.Monitors(ctx)
	if err != nil {
		return model.Dashboard{}, err
	}
	incidents, err := s.incidents.ListRecent(ctx, 10)
	if err != nil {
		return model.Dashboard{}, err
	}
	return model.Dashboard{
		DashboardStats: stats,
		Monitors:       monitors,
		Incidents:      incidents,
	}, nil
}
