package postgres

import (
	"context"
	"github.com/AlexeyChudov/trans-pulse/internal/domain"
	"github.com/jackc/pgx/v5/pgxpool"
	"time"
)

type Monitor struct {
	pool       *pgxpool.Pool
	delay, age time.Duration
}

func NewMonitor(p *pgxpool.Pool, delay, age time.Duration) *Monitor { return &Monitor{p, delay, age} }
func (m *Monitor) Observe(ctx context.Context, p domain.TelemetryPoint) error {
	if p.Timestamp.Before(time.Now().Add(-m.age)) {
		return nil
	}
	_, e := m.pool.Exec(ctx, `INSERT INTO trip_last_gps(trip_id,measured_at) SELECT id,$2 FROM trips WHERE vehicle_id=$1 AND status='IN_PROGRESS' AND ($3=0 OR id=$3) ON CONFLICT(trip_id) DO UPDATE SET measured_at=greatest(trip_last_gps.measured_at,excluded.measured_at)`, p.VehicleID, p.Timestamp, p.TripID)
	return e
}
func (m *Monitor) Check(ctx context.Context) error {
	tx, e := m.pool.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	// The technical actor is seeded by migration; RLS uses the same transaction-local identity as manual resolution.
	var actor int64
	if e = tx.QueryRow(ctx, `SELECT id FROM users WHERE login='system-monitor'`).Scan(&actor); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, `SELECT set_config('app.user_id',$1::bigint::text,true)`, actor); e != nil {
		return e
	}
	for _, rule := range []struct{ kind, condition string }{{"NO_TELEMETRY", `coalesce(g.measured_at,t.actual_start) < now()-make_interval(secs=>$2)`}, {"DELAY", `g.measured_at >= now()-make_interval(secs=>$2) AND (t.actual_start > t.planned_start+make_interval(secs=>$3) OR now()>t.planned_end+make_interval(secs=>$3))`}} {
		// Both parameters are explicitly typed even when a rule does not use delay.
		cond := rule.condition + ` AND $3::double precision>=0`
		keep := cond
		if rule.kind == "DELAY" {
			keep = "(" + cond + " OR g.measured_at IS NULL OR g.measured_at < now()-make_interval(secs=>$2))"
		}
		if _, e = tx.Exec(ctx, `INSERT INTO incidents(trip_id,type,status,description) SELECT t.id,$1,'OPEN','automatic monitor' FROM trips t LEFT JOIN trip_last_gps g ON g.trip_id=t.id WHERE t.status='IN_PROGRESS' AND (`+cond+`) ON CONFLICT(trip_id,type) WHERE status='OPEN' DO NOTHING`, rule.kind, m.age.Seconds(), m.delay.Seconds()); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE incidents i SET status='RESOLVED',resolved_at=now(),resolved_by_user_id=$4 WHERE i.type=$1 AND i.status='OPEN' AND NOT EXISTS(SELECT 1 FROM trips t LEFT JOIN trip_last_gps g ON g.trip_id=t.id WHERE t.id=i.trip_id AND t.status='IN_PROGRESS' AND (`+keep+`))`, rule.kind, m.age.Seconds(), m.delay.Seconds(), actor); e != nil {
			return e
		}
	}
	return tx.Commit(ctx)
}
