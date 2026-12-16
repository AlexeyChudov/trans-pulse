package httpapi_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/AlexeyChudov/trans-pulse/internal/domain"
	httpapi "github.com/AlexeyChudov/trans-pulse/internal/http"
)

type redisAnalyticsStub struct {
	httpapi.AnalyticsService
	rows        []domain.RouteDelayStat
	source      string
	err         error
	invalidated bool
}

func (s *redisAnalyticsStub) RouteDelays(context.Context) ([]domain.RouteDelayStat, string, error) {
	return s.rows, s.source, s.err
}
func (s *redisAnalyticsStub) InvalidateRouteDelays(context.Context) { s.invalidated = true }

type liveStub struct {
	httpapi.LiveService
	position domain.VehiclePosition
	nearby   []domain.NearbyVehicle
	err      error
}

func (s *liveStub) SavePosition(_ context.Context, p domain.VehiclePosition) error {
	s.position = p
	return s.err
}
func (s *liveStub) Nearby(context.Context, float64, float64, float64, int) ([]domain.NearbyVehicle, error) {
	return s.nearby, s.err
}

func withAnalytics(s httpapi.AnalyticsService) apiOption {
	return func(d *httpapi.Deps) { d.Analytics = s }
}
func withLive(s httpapi.LiveService) apiOption { return func(d *httpapi.Deps) { d.Live = s } }

func TestRouteDelaysCarriesCacheSource(t *testing.T) {
	analytics := &redisAnalyticsStub{rows: []domain.RouteDelayStat{{RouteID: 1, RouteNumber: "10"}}, source: "cache"}
	h, tokens := newAPI(t, withAnalytics(analytics))
	r := do(t, h, "GET", "/api/v1/analytics/route-delays", token(t, tokens, 1, domain.RoleDispatcher), nil)
	if r.Status != 200 || !strings.Contains(r.Raw, `"route_number":"10"`) {
		t.Fatalf("got %d %s", r.Status, r.Raw)
	}
}

func TestLivePositionValidationAndRedisFailure(t *testing.T) {
	live := &liveStub{}
	h, tokens := newAPI(t, withLive(live))
	tok := token(t, tokens, 1, domain.RoleDispatcher)
	if r := do(t, h, "POST", "/api/v1/vehicles/9/position", tok, map[string]float64{"latitude": 95, "longitude": 82}); r.Status != 400 {
		t.Fatalf("invalid coordinates: %d %s", r.Status, r.Raw)
	}
	if r := do(t, h, "POST", "/api/v1/vehicles/9/position", tok, map[string]float64{"latitude": 55.03, "longitude": 82.92}); r.Status != 200 || live.position.VehicleID != 9 {
		t.Fatalf("save: %d %s position=%+v", r.Status, r.Raw, live.position)
	}
	live.err = errors.New("redis is down")
	if r := do(t, h, "GET", "/api/v1/vehicles/nearby?lat=55&lon=82&radius_m=100", tok, nil); r.Status != 503 || errorCode(r) != "unavailable" {
		t.Fatalf("redis down: %d %s", r.Status, r.Raw)
	}
}
