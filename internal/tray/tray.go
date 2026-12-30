package tray

import (
	"context"
	"log"
	"os/exec"
	"runtime"
	"time"

	"github.com/gen2brain/beeep"
	"github.com/getlantern/systray"

	"gomon/internal/model"
)

type DashboardProvider interface {
	Get(context.Context) (model.Dashboard, error)
}

type MetricsProvider interface {
	Snapshot() model.MetricsSnapshot
}

type Deps struct {
	Dashboard         DashboardProvider
	Metrics           MetricsProvider
	URL               string
	Interval          time.Duration
	DashboardInterval time.Duration
	Events            <-chan struct{}
	OpenBrowser       func(string) error
	Notify            func(title, message string) error
}

// Notify menampilkan toast desktop; gagal notifikasi tidak menghentikan tray.
func Notify(title, message string) error {
	if err := beeep.Notify(title, message, iconPNG); err != nil {
		log.Printf("tray notify: %v", err)
		return err
	}
	return nil
}

func openBrowser(target string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
	case "darwin":
		return exec.Command("open", target).Start()
	default:
		return exec.Command("xdg-open", target).Start()
	}
}

type trayApp struct {
	deps    Deps
	ctx     context.Context
	cancel  context.CancelFunc
	status  *systray.MenuItem
	metrics *systray.MenuItem
	seen    map[int64]bool
	started bool
	last    *model.Dashboard
}

// Run memblokir main goroutine dengan message loop tray sampai ctx dibatalkan
// atau menu Keluar dipilih.
func Run(ctx context.Context, deps Deps) {
	if deps.Interval <= 0 {
		deps.Interval = 3 * time.Second
	}
	if deps.DashboardInterval <= 0 {
		deps.DashboardInterval = 15 * time.Second
	}
	if deps.OpenBrowser == nil {
		deps.OpenBrowser = openBrowser
	}
	if deps.Notify == nil {
		deps.Notify = Notify
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	a := &trayApp{deps: deps, ctx: runCtx, cancel: cancel, seen: map[int64]bool{}}
	go func() {
		<-runCtx.Done()
		systray.Quit()
	}()
	go RunOverlay(runCtx, deps.Metrics, deps.Interval)
	systray.Run(a.onReady, func() {})
}

func (a *trayApp) onReady() {
	systray.SetIcon(iconICO)
	systray.SetTooltip("Gomon — memuat…")
	a.status = systray.AddMenuItem("Memuat status…", "Status monitor")
	a.status.Disable()
	a.metrics = systray.AddMenuItem("Memuat metrics…", "OS metrics")
	a.metrics.Disable()
	systray.AddSeparator()
	open := systray.AddMenuItem("Buka Dashboard", a.deps.URL)
	quit := systray.AddMenuItem("Keluar", "Keluar dari Gomon")

	go a.loop()
	go func() {
		for {
			select {
			case <-open.ClickedCh:
				if err := a.deps.OpenBrowser(a.deps.URL); err != nil {
					log.Printf("tray browser: %v", err)
				}
			case <-quit.ClickedCh:
				a.cancel()
				systray.Quit()
				return
			case <-a.ctx.Done():
				return
			}
		}
	}()
}

func (a *trayApp) loop() {
	// Status monitor datang dari DB; metrics cukup baca snapshot memori.
	// Transisi scheduler memicu refresh status instan, poll lambat jadi fallback.
	a.refreshDashboard()
	a.refreshMetrics()
	metricsTicker := time.NewTicker(a.deps.Interval)
	dashboardTicker := time.NewTicker(a.deps.DashboardInterval)
	defer metricsTicker.Stop()
	defer dashboardTicker.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-metricsTicker.C:
			a.refreshMetrics()
		case <-dashboardTicker.C:
			a.refreshDashboard()
		case <-a.deps.Events:
			a.refreshDashboard()
		}
	}
}

func (a *trayApp) refreshMetrics() {
	snap := a.deps.Metrics.Snapshot()
	a.metrics.SetTitle(MetricsLine(snap))
	if a.last != nil {
		systray.SetTooltip(Tooltip(*a.last, snap))
	} else {
		systray.SetTooltip("Gomon — status tidak tersedia\n" + MetricsLine(snap))
	}
}

func (a *trayApp) refreshDashboard() {
	snap := a.deps.Metrics.Snapshot()
	ctx, cancel := context.WithTimeout(a.ctx, 3*time.Second)
	d, err := a.deps.Dashboard.Get(ctx)
	cancel()
	if err != nil {
		log.Printf("tray dashboard: %v", err)
		a.last = nil
		a.status.SetTitle("Status tidak tersedia")
		systray.SetTooltip("Gomon — status tidak tersedia\n" + MetricsLine(snap))
		return
	}

	a.last = &d
	a.status.SetTitle(StatusLine(d))
	systray.SetTooltip(Tooltip(d, snap))
	if a.started {
		for _, inc := range NewOpenIncidents(a.seen, d.Incidents) {
			title := "Monitor down: " + IncidentName(d, inc)
			msg := inc.Cause
			if msg == "" {
				msg = "Monitor tidak dapat diakses"
			}
			go a.deps.Notify(title, msg)
		}
	}
	a.seen = OpenIncidentIDs(d.Incidents)
	a.started = true
}
