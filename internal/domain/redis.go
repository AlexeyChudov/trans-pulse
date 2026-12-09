package domain

import "time"

// VehiclePosition — последние координаты автобуса; Redis хранит их для быстрого геопоиска.
type VehiclePosition struct {
	VehicleID int64     `json:"vehicle_id"`
	Latitude  float64   `json:"latitude"`
	Longitude float64   `json:"longitude"`
	UpdatedAt time.Time `json:"updated_at"`
}

type NearbyVehicle struct {
	VehiclePosition
	DistanceM float64 `json:"distance_m"`
}
type RouteDelayStat struct {
	RouteID     int64   `json:"route_id"`
	RouteNumber string  `json:"route_number"`
	Completed   int64   `json:"completed"`
	Delayed     int64   `json:"delayed"`
	DelayedPct  float64 `json:"delayed_pct"`
}
