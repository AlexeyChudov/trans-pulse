package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AlexeyChudov/trans-pulse/internal/domain"
)

type analyticsSourceFake struct {
	calls int
	rows  []domain.RouteDelayStat
	err   error
}

func (f *analyticsSourceFake) RouteDelays(context.Context) ([]domain.RouteDelayStat, error) {
	f.calls++
	return f.rows, f.err
}

type analyticsCacheFake struct {
	value   string
	getErr  error
	setErr  error
	deleted string
}

func (f *analyticsCacheFake) Get(context.Context, string) (string, error) { return f.value, f.getErr }
func (f *analyticsCacheFake) Set(_ context.Context, _, value string, _ time.Duration) error {
	f.value = value
	return f.setErr
}
func (f *analyticsCacheFake) Delete(_ context.Context, key string) error { f.deleted = key; return nil }

func TestCachedAnalyticsUsesCacheAndFallsBackToPostgres(t *testing.T) {
	ctx := context.Background()
	cache := &analyticsCacheFake{value: `[{"route_id":7,"route_number":"7"}]`}
	source := &analyticsSourceFake{rows: []domain.RouteDelayStat{{RouteID: 1, RouteNumber: "1"}}}
	svc := NewCachedAnalytics(source, cache)

	rows, where, err := svc.RouteDelays(ctx)
	if err != nil || where != "cache" || source.calls != 0 || rows[0].RouteID != 7 {
		t.Fatalf("cache hit: rows=%+v source=%q calls=%d err=%v", rows, where, source.calls, err)
	}

	cache.getErr = errors.New("redis unavailable")
	rows, where, err = svc.RouteDelays(ctx)
	if err != nil || where != "postgres" || source.calls != 1 || rows[0].RouteID != 1 || cache.value == "" {
		t.Fatalf("fallback: rows=%+v source=%q calls=%d err=%v", rows, where, source.calls, err)
	}

	svc.InvalidateRouteDelays(ctx)
	if cache.deleted != routeDelaysCacheKey {
		t.Fatalf("deleted key %q", cache.deleted)
	}
}
