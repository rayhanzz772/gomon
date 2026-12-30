package repository

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gomon/internal/model"
)

type Monitor struct {
	db *pgxpool.Pool
}

func NewMonitor(db *pgxpool.Pool) *Monitor {
	return &Monitor{db: db}
}

type monitorScanner interface {
	Scan(dest ...any) error
}

const monitorColumns = `id, name, url, method, interval_seconds, timeout_ms, expected_status,
	enabled, notify_telegram, notify_email, ssl_expires_at, next_check_at, created_at, updated_at`

func (r *Monitor) Create(ctx context.Context, in model.MonitorInput, enabled, notifyTelegram, notifyEmail bool) (model.Monitor, error) {
	const query = `
		INSERT INTO monitors (name, url, method, interval_seconds, timeout_ms, expected_status,
			enabled, notify_telegram, notify_email)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		RETURNING ` + monitorColumns
	return scanMonitor(r.db.QueryRow(ctx, query,
		in.Name, in.URL, in.Method, in.IntervalSeconds, in.TimeoutMS, in.ExpectedStatus,
		enabled, notifyTelegram, notifyEmail))
}

func (r *Monitor) Count(ctx context.Context) (int64, error) {
	var n int64
	err := r.db.QueryRow(ctx, `SELECT count(*) FROM monitors`).Scan(&n)
	return n, err
}

func (r *Monitor) List(ctx context.Context) ([]model.Monitor, error) {
	query := `SELECT ` + monitorColumns + ` FROM monitors ORDER BY id`
	rows, err := r.db.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	monitors := make([]model.Monitor, 0)
	for rows.Next() {
		monitor, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		monitors = append(monitors, monitor)
	}
	return monitors, rows.Err()
}

func (r *Monitor) Get(ctx context.Context, id int64) (model.Monitor, error) {
	query := `SELECT ` + monitorColumns + ` FROM monitors WHERE id = $1`
	monitor, err := scanMonitor(r.db.QueryRow(ctx, query, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Monitor{}, model.ErrMonitorNotFound
	}
	return monitor, err
}

func (r *Monitor) Update(ctx context.Context, id int64, in model.MonitorInput, enabled, notifyTelegram, notifyEmail bool) (model.Monitor, error) {
	// Monitor aktif langsung dijadwalkan ulang supaya perubahan URL tidak menunggu interval lama.
	const query = `
		UPDATE monitors
		SET name = $2, url = $3, method = $4, interval_seconds = $5, timeout_ms = $6,
			expected_status = $7, enabled = $8, notify_telegram = $9, notify_email = $10,
			next_check_at = CASE WHEN $8 THEN now() ELSE next_check_at END,
			updated_at = now()
		WHERE id = $1
		RETURNING ` + monitorColumns
	monitor, err := scanMonitor(r.db.QueryRow(ctx, query, id,
		in.Name, in.URL, in.Method, in.IntervalSeconds, in.TimeoutMS, in.ExpectedStatus,
		enabled, notifyTelegram, notifyEmail))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Monitor{}, model.ErrMonitorNotFound
	}
	return monitor, err
}

// History mengembalikan bucket per jam selama hours jam terakhir, termasuk jam tanpa checks.
func (r *Monitor) History(ctx context.Context, id int64, hours int) ([]model.HistoryBucket, error) {
	const query = `
		WITH series AS (
			SELECT generate_series(
				date_trunc('hour', now()) - make_interval(hours => $2 - 1),
				date_trunc('hour', now()),
				interval '1 hour') AS bucket
		),
		agg AS (
			SELECT date_trunc('hour', checked_at) AS bucket,
				count(*)::int AS total,
				count(*) FILTER (WHERE status = 'up')::int AS up,
				avg(latency_ms) FILTER (WHERE status = 'up' AND latency_ms IS NOT NULL)::float8 AS avg_latency_ms
			FROM checks
			WHERE monitor_id = $1
				AND checked_at >= date_trunc('hour', now()) - make_interval(hours => $2 - 1)
			GROUP BY 1
		)
		SELECT s.bucket, coalesce(a.total, 0), coalesce(a.up, 0), a.avg_latency_ms
		FROM series s
		LEFT JOIN agg a ON a.bucket = s.bucket
		ORDER BY s.bucket`
	rows, err := r.db.Query(ctx, query, id, hours)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	buckets := make([]model.HistoryBucket, 0, hours)
	for rows.Next() {
		var b model.HistoryBucket
		if err := rows.Scan(&b.Start, &b.Total, &b.Up, &b.AvgLatencyMS); err != nil {
			return nil, err
		}
		buckets = append(buckets, b)
	}
	return buckets, rows.Err()
}

func (r *Monitor) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM monitors WHERE id = $1`
	tag, err := r.db.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return model.ErrMonitorNotFound
	}
	return nil
}

func scanMonitor(row monitorScanner) (model.Monitor, error) {
	var m model.Monitor
	err := row.Scan(&m.ID, &m.Name, &m.URL, &m.Method, &m.IntervalSeconds, &m.TimeoutMS,
		&m.ExpectedStatus, &m.Enabled, &m.NotifyTelegram, &m.NotifyEmail, &m.SSLExpiresAt,
		&m.NextCheckAt, &m.CreatedAt, &m.UpdatedAt)
	return m, err
}

// ClaimDue ambil monitor yang jatuh tempo sekaligus majukan jadwalnya dalam satu statement.
// SKIP LOCKED bikin aman untuk lebih dari satu instance tanpa lock tambahan.
func (r *Monitor) ClaimDue(ctx context.Context, limit int) ([]model.Monitor, error) {
	query := `
		UPDATE monitors m
		SET next_check_at = now() + make_interval(secs => m.interval_seconds)
		WHERE m.id IN (
			SELECT id FROM monitors
			WHERE enabled AND next_check_at <= now()
			ORDER BY next_check_at
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		RETURNING ` + prefixedMonitorColumns("m")
	rows, err := r.db.Query(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	monitors := make([]model.Monitor, 0)
	for rows.Next() {
		monitor, err := scanMonitor(rows)
		if err != nil {
			return nil, err
		}
		monitors = append(monitors, monitor)
	}
	return monitors, rows.Err()
}

func prefixedMonitorColumns(prefix string) string {
	return prefix + `.id, ` + prefix + `.name, ` + prefix + `.url, ` + prefix + `.method,
		` + prefix + `.interval_seconds, ` + prefix + `.timeout_ms, ` + prefix + `.expected_status,
		` + prefix + `.enabled, ` + prefix + `.notify_telegram, ` + prefix + `.notify_email,
		` + prefix + `.ssl_expires_at, ` + prefix + `.next_check_at, ` + prefix + `.created_at,
		` + prefix + `.updated_at`
}

func (r *Monitor) SaveCheck(ctx context.Context, in model.Check) error {
	const query = `
		INSERT INTO checks (monitor_id, status, status_code, latency_ms, error)
		VALUES ($1, $2, $3, $4, $5)`
	_, err := r.db.Exec(ctx, query, in.MonitorID, in.Status, in.StatusCode, in.LatencyMS, in.Error)
	return err
}

func (r *Monitor) UpdateSSLExpiry(ctx context.Context, monitorID int64, expiry time.Time) error {
	const query = `UPDATE monitors SET ssl_expires_at = $2 WHERE id = $1`
	_, err := r.db.Exec(ctx, query, monitorID, expiry)
	return err
}
