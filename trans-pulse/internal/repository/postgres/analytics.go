package postgres

import (
	"context"

	"github.com/AlexeyChudov/trans-pulse/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AnalyticsRepository struct{ pool *pgxpool.Pool }

func NewAnalyticsRepository(pool *pgxpool.Pool) *AnalyticsRepository {
	return &AnalyticsRepository{pool: pool}
}
func (r *AnalyticsRepository) RouteDelays(ctx context.Context) ([]domain.RouteDelayStat, error) {
	rows, err := r.pool.Query(ctx, `SELECT r.id, r.number, count(*) FILTER (WHERE t.status = 'COMPLETED'), count(*) FILTER (WHERE t.status = 'COMPLETED' AND t.actual_end > t.planned_end) FROM routes r LEFT JOIN trips t ON t.route_id = r.id GROUP BY r.id, r.number ORDER BY 4 DESC, r.number LIMIT 50`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.RouteDelayStat, error) {
		var v domain.RouteDelayStat
		err := row.Scan(&v.RouteID, &v.RouteNumber, &v.Completed, &v.Delayed)
		if v.Completed > 0 {
			v.DelayedPct = float64(v.Delayed) * 100 / float64(v.Completed)
		}
		return v, err
	})
}
