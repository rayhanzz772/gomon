package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"gomon/internal/model"
)

type Dashboard struct {
	db *pgxpool.Pool
}

func NewDashboard(db *pgxpool.Pool) *Dashboard {
	return &Dashboard{db: db}
}

// Stats hitung khusus monitor enabled. Avg latency dan uptime dari checks 24 jam terakhir;
// uptime null bila belum ada checks sama sekali dalam 24 jam.
func (r *Dashboard) Stats(ctx context.Context) (model.DashboardStats, error) {
	const query = `
		WITH latest AS (
			SELECT DISTINCT ON (monitor_id) monitor_id, status
			FROM checks ORDER BY monitor_id, checked_at DESC
		),
		enabled AS (SELECT id FROM monitors WHERE enabled),
		win24 AS (
			SELECT c.status, c.latency_ms FROM checks c
			JOIN enabled e ON e.id = c.monitor_id
			WHERE c.checked_at >= now() - interval '24 hours'
		)
		SELECT
			(SELECT count(*) FROM enabled),
			(SELECT count(*) FROM latest l JOIN enabled e ON e.id = l.monitor_id WHERE l.status = 'up'),
			(SELECT count(*) FROM latest l JOIN enabled e ON e.id = l.monitor_id WHERE l.status = 'down'),
			(SELECT count(*) FROM enabled e WHERE NOT EXISTS (SELECT 1 FROM latest l WHERE l.monitor_id = e.id)),
			(SELECT avg(latency_ms)::float8 FROM win24 WHERE status = 'up' AND latency_ms IS NOT NULL),
			(SELECT CASE WHEN count(*) = 0 THEN NULL::float8
			             ELSE 100.0 * count(*) FILTER (WHERE status = 'up') / count(*) END
			 FROM win24)`

	var s model.DashboardStats
	err := r.db.QueryRow(ctx, query).Scan(&s.Total, &s.Up, &s.Down, &s.Unknown, &s.AvgLatencyMS, &s.Uptime24h)
	return s, err
}

func (r *Dashboard) Monitors(ctx context.Context) ([]model.DashboardMonitor, error) {
	const query = `
		SELECT m.id, m.name, m.url, m.method, m.interval_seconds, m.timeout_ms, m.expected_status,
			m.enabled, m.notify_telegram, m.notify_email, m.ssl_expires_at, m.next_check_at,
			m.created_at, m.updated_at,
			c.status, c.status_code, c.latency_ms, c.checked_at,
			(SELECT CASE WHEN count(*) = 0 THEN NULL::float8
			             ELSE 100.0 * count(*) FILTER (WHERE status = 'up') / count(*) END
			 FROM checks WHERE monitor_id = m.id AND checked_at >= now() - interval '24 hours')
		FROM monitors m
		LEFT JOIN LATERAL (
			SELECT status, status_code, latency_ms, checked_at FROM checks
			WHERE monitor_id = m.id ORDER BY checked_at DESC LIMIT 1
		) c ON true
		ORDER BY m.name, m.id`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	monitors := make([]model.DashboardMonitor, 0)
	for rows.Next() {
		var dm model.DashboardMonitor
		if err := rows.Scan(
			&dm.ID, &dm.Name, &dm.URL, &dm.Method, &dm.IntervalSeconds, &dm.TimeoutMS,
			&dm.ExpectedStatus, &dm.Enabled, &dm.NotifyTelegram, &dm.NotifyEmail, &dm.SSLExpiresAt,
			&dm.NextCheckAt, &dm.CreatedAt, &dm.UpdatedAt,
			&dm.LastStatus, &dm.LastStatusCode, &dm.LastLatencyMS, &dm.LastCheckedAt, &dm.Uptime24h,
		); err != nil {
			return nil, err
		}
		monitors = append(monitors, dm)
	}
	return monitors, rows.Err()
}

// DeleteChecksOlderThan dipakai retensi Fase 5; return jumlah row terhapus.
func (r *Dashboard) DeleteChecksOlderThan(ctx context.Context, cutoff time.Time) (int64, error) {
	const query = `DELETE FROM checks WHERE checked_at < $1`
	tag, err := r.db.Exec(ctx, query, cutoff)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
