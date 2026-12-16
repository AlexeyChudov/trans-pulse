package service

import (
	"context"
	"encoding/json"
	"time"

	"github.com/AlexeyChudov/trans-pulse/internal/domain"
)

const routeDelaysCacheKey = "cache:report:route-delays:v1"

type RouteDelaySource interface {
	RouteDelays(context.Context) ([]domain.RouteDelayStat, error)
}
type Cache interface {
	Get(context.Context, string) (string, error)
	Set(context.Context, string, string, time.Duration) error
	Delete(context.Context, string) error
}
type CachedAnalytics struct {
	source RouteDelaySource
	cache  Cache
}

func NewCachedAnalytics(source RouteDelaySource, cache Cache) *CachedAnalytics {
	return &CachedAnalytics{source, cache}
}
func (s *CachedAnalytics) RouteDelays(ctx context.Context) ([]domain.RouteDelayStat, string, error) {
	if s.cache != nil {
		if raw, err := s.cache.Get(ctx, routeDelaysCacheKey); err == nil {
			var rows []domain.RouteDelayStat
			if json.Unmarshal([]byte(raw), &rows) == nil {
				return rows, "cache", nil
			}
		}
	}
	rows, err := s.source.RouteDelays(ctx)
	if err != nil {
		return nil, "", err
	}
	if s.cache != nil {
		if raw, err := json.Marshal(rows); err == nil {
			_ = s.cache.Set(ctx, routeDelaysCacheKey, string(raw), time.Minute)
		}
	}
	return rows, "postgres", nil
}
func (s *CachedAnalytics) InvalidateRouteDelays(ctx context.Context) {
	if s.cache != nil {
		_ = s.cache.Delete(ctx, routeDelaysCacheKey)
	}
}
