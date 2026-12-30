package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"gomon/internal/model"
)

type Incident struct {
	db *pgxpool.Pool
}

func NewIncident(db *pgxpool.Pool) *Incident {
	return &Incident{db: db}
}

type incidentScanner interface {
	Scan(dest ...any) error
}

const incidentColumns = `id, monitor_id, cause, last_error, last_status_code, started_at, resolved_at`

// Open buat incident baru. false = sudah ada incident terbuka (index unik parsial menahan).
func (r *Incident) Open(ctx context.Context, monitorID int64, cause string, statusCode int) (model.Incident, bool, error) {
	const query = `
		INSERT INTO incidents (monitor_id, cause, last_error, last_status_code)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (monitor_id) WHERE resolved_at IS NULL DO NOTHING
		RETURNING ` + incidentColumns
	incident, err := scanIncident(r.db.QueryRow(ctx, query, monitorID, cause, cause, statusCodeOrNil(statusCode)))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Incident{}, false, nil
	}
	if err != nil {
		return model.Incident{}, false, err
	}
	return incident, true, nil
}

// Touch perbarui error terakhir pada incident yang masih terbuka.
func (r *Incident) Touch(ctx context.Context, monitorID int64, lastError string, statusCode int) error {
	const query = `
		UPDATE incidents
		SET last_error = $2, last_status_code = $3
		WHERE monitor_id = $1 AND resolved_at IS NULL`
	_, err := r.db.Exec(ctx, query, monitorID, lastError, statusCodeOrNil(statusCode))
	return err
}

// Resolve tutup incident terbuka. false = memang tidak ada yang terbuka.
func (r *Incident) Resolve(ctx context.Context, monitorID int64) (model.Incident, bool, error) {
	const query = `
		UPDATE incidents
		SET resolved_at = now()
		WHERE monitor_id = $1 AND resolved_at IS NULL
		RETURNING ` + incidentColumns
	incident, err := scanIncident(r.db.QueryRow(ctx, query, monitorID))
	if errors.Is(err, pgx.ErrNoRows) {
		return model.Incident{}, false, nil
	}
	if err != nil {
		return model.Incident{}, false, err
	}
	return incident, true, nil
}

func (r *Incident) ListRecent(ctx context.Context, limit int) ([]model.Incident, error) {
	const query = `SELECT i.id, i.monitor_id, m.name, i.cause, i.last_error, i.last_status_code, i.started_at, i.resolved_at
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		ORDER BY i.started_at DESC LIMIT $1`
	rows, err := r.db.Query(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	incidents := make([]model.Incident, 0)
	for rows.Next() {
		var in model.Incident
		if err := rows.Scan(&in.ID, &in.MonitorID, &in.MonitorName, &in.Cause, &in.LastError, &in.LastStatusCode, &in.StartedAt, &in.ResolvedAt); err != nil {
			return nil, err
		}
		incidents = append(incidents, in)
	}
	return incidents, rows.Err()
}

// statusCode 0 berarti tidak ada respons HTTP (mis. timeout/dial gagal): simpan NULL, bukan 0.
func statusCodeOrNil(code int) any {
	if code == 0 {
		return nil
	}
	return code
}

func scanIncident(row incidentScanner) (model.Incident, error) {
	var in model.Incident
	err := row.Scan(&in.ID, &in.MonitorID, &in.Cause, &in.LastError, &in.LastStatusCode, &in.StartedAt, &in.ResolvedAt)
	return in, err
}
