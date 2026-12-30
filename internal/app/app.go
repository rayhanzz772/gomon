package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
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
)

func Run() error {
	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("config: %w", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("postgres: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("postgres ping: %w", err)
	}

	monitorRepo := repository.NewMonitor(pool)
	monitors := monitorhandler.NewMonitor(service.NewMonitor(monitorRepo))
	dashboard := dashboardhandler.NewDashboard(service.NewDashboard(repository.NewDashboard(pool), repository.NewIncident(pool)))

	sampler := osmetrics.NewSampler(cfg.MetricsInterval, osmetrics.DefaultCollectors())
	httpServer := server.New(cfg.GinMode, cfg.Port, server.Deps{
		Monitors:  monitors,
		Dashboard: dashboard,
		Metrics:   metricsHandler.NewMetrics(sampler),
	})
	// Sampel pertama sinkron supaya endpoint metrics tidak mengembalikan snapshot kosong.
	sampler.Start(ctx)

	// ctx yang sama dengan sinyal: Ctrl+C menghentikan scheduler, notifier, dan HTTP server bersamaan.
	dispatcher := notifier.New(
		notifier.NewTelegram(cfg.TelegramBotToken, cfg.TelegramChatID),
		notifier.NewEmail(cfg.SMTPHost, cfg.SMTPPort, cfg.SMTPUsername, cfg.SMTPPassword, cfg.SMTPFrom, cfg.SMTPTo),
	)
	go func() { _ = dispatcher.Start(ctx) }()

	sched := scheduler.New(monitorRepo, repository.NewIncident(pool), checker.Check)
	sched.OnTransition = dispatcher.Handle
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

	errCh := make(chan error, 1)
	go func() {
		errCh <- httpServer.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := httpServer.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutdown: %w", err)
		}
		return nil
	}
}
