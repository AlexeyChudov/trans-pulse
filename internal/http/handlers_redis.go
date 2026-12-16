package httpapi

import (
	"fmt"
	"net/http"
	"time"

	"github.com/AlexeyChudov/trans-pulse/internal/domain"
)

func (a *api) routeDelays(w http.ResponseWriter, r *http.Request) {
	if a.Analytics == nil {
		a.fail(w, r, domain.ErrUnavailable)
		return
	}
	rows, source, err := a.Analytics.RouteDelays(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("X-Cache-Source", source)
	writeJSON(w, http.StatusOK, rows)
}

func (a *api) saveVehiclePosition(w http.ResponseWriter, r *http.Request) {
	if a.Live == nil {
		a.fail(w, r, domain.ErrUnavailable)
		return
	}
	id, err := pathID(r)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if a.ValidateVehicle != nil {
		if e := a.ValidateVehicle(r.Context(), id); e != nil {
			a.fail(w, r, e)
			return
		}
	}
	var req vehiclePositionRequest
	if err := decodeJSON(w, r, &req); err != nil {
		a.fail(w, r, err)
		return
	}
	if req.Latitude == nil || req.Longitude == nil {
		a.fail(w, r, domain.ErrInvalidInput)
		return
	}
	if *req.Latitude < -85.05112878 || *req.Latitude > 85.05112878 || *req.Longitude < -180 || *req.Longitude > 180 {
		a.fail(w, r, invalidInput("координаты вне допустимого диапазона"))
		return
	}
	if req.Timestamp.IsZero() {
		req.Timestamp = time.Now().UTC()
	}
	if req.Timestamp.After(time.Now().Add(time.Minute)) || req.Timestamp.Before(time.Now().Add(-30*time.Second)) {
		a.fail(w, r, invalidInput("неактуальная позиция"))
		return
	}
	p := domain.VehiclePosition{VehicleID: id, Latitude: *req.Latitude, Longitude: *req.Longitude, UpdatedAt: req.Timestamp}
	if err := a.Live.SavePosition(r.Context(), p); err != nil {
		a.fail(w, r, fmt.Errorf("%w: redis", domain.ErrUnavailable))
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (a *api) nearbyVehicles(w http.ResponseWriter, r *http.Request) {
	if a.Live == nil {
		a.fail(w, r, domain.ErrUnavailable)
		return
	}
	lat, err := queryFloatRequired(r, "lat")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	lon, err := queryFloatRequired(r, "lon")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	radius, err := queryFloatRequired(r, "radius_m")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if lat < -85.05112878 || lat > 85.05112878 || lon < -180 || lon > 180 {
		a.fail(w, r, invalidInput("координаты GEO вне диапазона"))
		return
	}
	if radius <= 0 || radius > 50000 {
		a.fail(w, r, invalidInput("radius_m должен быть от 1 до 50000"))
		return
	}
	limit, err := queryInt(r, "limit")
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		a.fail(w, r, invalidInput("limit должен быть от 1 до 100"))
		return
	}
	rows, err := a.Live.Nearby(r.Context(), lat, lon, radius, limit)
	if err != nil {
		a.fail(w, r, fmt.Errorf("%w: redis", domain.ErrUnavailable))
		return
	}
	writeJSON(w, http.StatusOK, rows)
}
