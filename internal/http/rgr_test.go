package httpapi_test

import (
	"context"
	"github.com/AlexeyChudov/trans-pulse/internal/domain"
	httpapi "github.com/AlexeyChudov/trans-pulse/internal/http"
	"testing"
)

func TestRGRRouteStatePublic(t *testing.T) {
	h, _ := newAPI(t, func(d *httpapi.Deps) {
		d.RouteState = func(_ context.Context, id int64) (any, error) {
			return map[string]any{"route_id": id, "vehicles": []any{}}, nil
		}
	})
	r := do(t, h, "GET", "/api/v1/routes/3/state", "", nil)
	if r.Status != 200 {
		t.Fatalf("status %d: %s", r.Status, r.Raw)
	}
}
func TestRGRMongoReportRequiresAuth(t *testing.T) {
	h, tokens := newAPI(t, func(d *httpapi.Deps) { d.MongoReport = func(context.Context) (any, error) { return []any{}, nil } })
	if r := do(t, h, "GET", "/api/v1/analytics/telemetry-daily", "", nil); r.Status != 401 {
		t.Fatal(r.Status)
	}
	if r := do(t, h, "GET", "/api/v1/analytics/telemetry-daily", token(t, tokens, 1, domain.RoleDispatcher), nil); r.Status != 200 {
		t.Fatal(r.Status)
	}
}
