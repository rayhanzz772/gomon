package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gomon/internal/checker"
	"gomon/internal/config"
	dashboardhandler "gomon/internal/handler/dashboard"
	metricsHandler "gomon/internal/handler/metrics"
	monitorhandler "gomon/internal/handler/monitor"
	osmetrics "gomon/internal/metrics"
	"gomon/internal/notifier"
	"gomon/internal/repository"
	"gomon/internal/scheduler"
	"gomon/internal/server"
	"gomon/internal/service"
	"gomon/internal/tray"
)

type services struct {
	pool        *pgxpool.Pool
	httpServer  *http.Server
	sampler     *osmetrics.Sampler
	dashboard   *service.Dashboard
	transitions chan struct{}
}

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	svc, err := setup(ctx, cfg)
	if err != nil {
		return err
	}
	defer svc.pool.Close()

	errCh := make(chan error, 1)
	go func() {
		errCh <- svc.httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		return shutdown(svc.httpServer)
	}
}

// RunTray menjalankan service yang sama dengan HTTP terikat ke localhost,
// lalu memblokir main goroutine dengan system tray sampai menu Keluar dipilih.
func RunTray() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}
	if os.Getenv("HOST") == "" {
		cfg.Host = "127.0.0.1"
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithCancel(sigCtx)
	defer cancel()

	svc, err := setup(ctx, cfg)
	if err != nil {
		return err
	}
	defer svc.pool.Close()

	go func() {
		err := svc.httpServer.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Printf("http server: %v", err)
			cancel()
		}
	}()

	tray.Run(ctx, tray.Deps{
		Dashboard: svc.dashboard,
		Metrics:   svc.sampler,
		URL:       dashboardURL(cfg.Host, cfg.Port),
		Interval:  cfg.MetricsInterval,
		Events:    svc.transitions,
	})

	cancel()
	return shutdown(svc.httpServer)
}

func setup(ctx context.Context, cfg config.Config) (*services, error) {
	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("postgres: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres ping: %w", err)
	}

	monitorRepo := repository.NewMonitor(pool)
	monitors := monitorhandler.NewMonitor(service.NewMonitor(monitorRepo))
	dashboardService := service.NewDashboard(repository.NewDashboard(pool), repository.NewIncident(pool))
	dashboard := dashboardhandler.NewDashboard(dashboardService)

	sampler := osmetrics.NewSampler(cfg.MetricsInterval, osmetrics.DefaultCollectors())
	httpServer := server.New(cfg.GinMode, cfg.Host, cfg.Port, server.Deps{
		Monitors:  monitors,
		Dashboard: dashboard,
		Metrics:   metricsHandler.NewMetrics(sampler, cfg.MetricsInterval),
	})
	// Sampel pertama sinkron supaya endpoint metrics tidak mengembalikan snapshot kosong.
	sampler.Start(ctx)

	// ctx yang sama dengan sinyal: Ctrl+C menghentikan scheduler, notifier, dan HTTP server bersamaan.
	dispatcher := notifier.New(
		notifier.NewTelegram(cfg.TelegramBotToken, cfg.TelegramChatID),
		notifier.NewEmail(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom, cfg.SMTPTo),
	)
	go func() { _ = dispatcher.Start(ctx) }()

	// transisi disalurkan ke notifier dan tray; buffer 1 + non-blocking supaya
	// worker checker tidak pernah menunggu UI.
	transitions := make(chan struct{}, 1)
	sched := scheduler.New(monitorRepo, repository.NewIncident(pool), checker.Check)
	sched.OnTransition = func(ev scheduler.Event) {
		dispatcher.Handle(ev)
		select {
		case transitions <- struct{}{}:
		default:
		}
	}
	go func() { _ = sched.Run(ctx) }()

	dashboardRepo := repository.NewDashboard(pool)
	go func() {
		// Retensi checks 30 hari: jalan saat boot, lalu tiap 24 jam.
		cleanup := func() {
			n, err := dashboardRepo.DeleteChecksOlderThan(ctx, time.Now().Add(-30*24*time.Hour))
			if err != nil {
				log.Printf("retention: %v", err)
			} else if n > 0 {
				log.Printf("retention: menghapus %d checks lama", n)
			}
		}
		cleanup()
		ticker := time.NewTicker(24 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cleanup()
			}
		}
	}()

	return &services{
		pool:        pool,
		httpServer:  httpServer,
		sampler:     sampler,
		dashboard:   dashboardService,
		transitions: transitions,
	}, nil
}

func shutdown(srv *http.Server) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

func dashboardURL(host, port string) string {
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}
