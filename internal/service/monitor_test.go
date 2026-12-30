package service

import (
	"context"
	"errors"
	"testing"

	"gomon/internal/model"
)

type fakeMonitorRepository struct {
	created        model.MonitorInput
	enabled        bool
	notifyTelegram bool
	notifyEmail    bool
	err            error
	count          int64
	createdCalled  bool
}

func (f *fakeMonitorRepository) Create(_ context.Context, in model.MonitorInput, enabled, telegram, email bool) (model.Monitor, error) {
	f.created, f.enabled, f.notifyTelegram, f.notifyEmail = in, enabled, telegram, email
	f.createdCalled = true
	return model.Monitor{}, f.err
}

func (f *fakeMonitorRepository) Count(context.Context) (int64, error) { return f.count, f.err }

func (f *fakeMonitorRepository) List(context.Context) ([]model.Monitor, error) { return nil, f.err }
func (f *fakeMonitorRepository) Get(context.Context, int64) (model.Monitor, error) {
	return model.Monitor{}, f.err
}
func (f *fakeMonitorRepository) Update(context.Context, int64, model.MonitorInput, bool, bool, bool) (model.Monitor, error) {
	return model.Monitor{}, f.err
}
func (f *fakeMonitorRepository) Delete(context.Context, int64) error { return f.err }
func (f *fakeMonitorRepository) History(context.Context, int64, int) ([]model.HistoryBucket, error) {
	return []model.HistoryBucket{{Total: 60, Up: 60}}, f.err
}

func TestCreateMonitorAppliesDefaults(t *testing.T) {
	repo := &fakeMonitorRepository{}
	svc := NewMonitor(repo)

	if _, err := svc.Create(context.Background(), model.MonitorInput{Name: " API ", URL: "https://example.com"}); err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if repo.created.Name != "API" {
		t.Fatalf("name = %q, want trimmed", repo.created.Name)
	}
	if repo.created.Method != "GET" || repo.created.IntervalSeconds != 60 ||
		repo.created.TimeoutMS != 10000 || repo.created.ExpectedStatus != 200 {
		t.Fatalf("defaults not applied: %+v", repo.created)
	}
	if !repo.enabled || !repo.notifyTelegram || repo.notifyEmail {
		t.Fatalf("flags = enabled:%v telegram:%v email:%v", repo.enabled, repo.notifyTelegram, repo.notifyEmail)
	}
}

func TestCreateMonitorRejectsBadInput(t *testing.T) {
	cases := []model.MonitorInput{
		{Name: "x", URL: "ftp://example.com"},
		{Name: "x", URL: "https://example.com", IntervalSeconds: 5},
		{Name: "x", URL: "https://example.com", TimeoutMS: 500},
		{Name: "x", URL: "https://example.com", Method: "POST"},
		{Name: " ", URL: "https://example.com"},
	}

	for _, in := range cases {
		svc := NewMonitor(&fakeMonitorRepository{})
		if _, err := svc.Create(context.Background(), in); !errors.Is(err, model.ErrInvalidInput) {
			t.Fatalf("input %+v: err = %v, want ErrInvalidInput", in, err)
		}
	}
}

func TestHistoryRejectsBadHours(t *testing.T) {
	svc := NewMonitor(&fakeMonitorRepository{})
	for _, hours := range []int{0, -1, 721} {
		if _, err := svc.History(context.Background(), 1, hours); !errors.Is(err, model.ErrInvalidInput) {
			t.Fatalf("hours %d: err = %v, want ErrInvalidInput", hours, err)
		}
	}
}

func TestCreateMonitorRejectsAtLimit(t *testing.T) {
	repo := &fakeMonitorRepository{count: MaxMonitors}
	svc := NewMonitor(repo)

	_, err := svc.Create(context.Background(), model.MonitorInput{Name: "x", URL: "https://example.com"})
	if !errors.Is(err, model.ErrMonitorLimitReached) {
		t.Fatalf("err = %v, want ErrMonitorLimitReached", err)
	}
	if repo.createdCalled {
		t.Fatal("repo.Create dipanggil padahal limit sudah tercapai")
	}
}
