package httpapi

import (
	"github.com/AlexeyChudov/trans-pulse/internal/domain"
	"net/http"
)

func (a *api) routeState(w http.ResponseWriter, r *http.Request) {
	id, e := pathID(r)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	if a.RouteState == nil {
		a.fail(w, r, domain.ErrUnavailable)
		return
	}
	v, e := a.RouteState(r.Context(), id)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (a *api) mongoReport(w http.ResponseWriter, r *http.Request) {
	if a.MongoReport == nil {
		a.fail(w, r, domain.ErrUnavailable)
		return
	}
	v, e := a.MongoReport(r.Context())
	if e != nil {
		a.fail(w, r, e)
		return
	}
	writeJSON(w, 200, v)
}
func (a *api) saveStop(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Name string   `json:"name"`
		Lat  *float64 `json:"latitude"`
		Lon  *float64 `json:"longitude"`
	}
	if e := decodeJSON(w, r, &b); e != nil {
		a.fail(w, r, e)
		return
	}
	if b.Name == "" || b.Lat == nil || b.Lon == nil || *b.Lat < -90 || *b.Lat > 90 || *b.Lon < -180 || *b.Lon > 180 {
		a.fail(w, r, domain.ErrInvalidInput)
		return
	}
	var id int64
	if r.Method == "PUT" {
		var e error
		id, e = pathID(r)
		if e != nil {
			a.fail(w, r, e)
			return
		}
	}
	if a.SaveStop == nil {
		a.fail(w, r, domain.ErrUnavailable)
		return
	}
	v, e := a.SaveStop(r.Context(), id, b.Name, *b.Lat, *b.Lon)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	status := 200
	if id == 0 {
		status = 201
	}
	writeJSON(w, status, v)
}
func (a *api) saveRouteStops(w http.ResponseWriter, r *http.Request) {
	id, e := pathID(r)
	if e != nil {
		a.fail(w, r, e)
		return
	}
	var b struct {
		IDs []int64 `json:"stop_ids"`
	}
	if e = decodeJSON(w, r, &b); e != nil {
		a.fail(w, r, e)
		return
	}
	if len(b.IDs) == 0 || len(b.IDs) > 1000 {
		a.fail(w, r, domain.ErrInvalidInput)
		return
	}
	if a.SaveRouteStops == nil {
		a.fail(w, r, domain.ErrUnavailable)
		return
	}
	if e = a.SaveRouteStops(r.Context(), id, b.IDs); e != nil {
		a.fail(w, r, e)
		return
	}
	w.WriteHeader(204)
}
