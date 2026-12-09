package redisrepo

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/AlexeyChudov/trans-pulse/internal/domain"
	redis "github.com/redis/go-redis/v9"
)

const positionsKey = "live:vehicles:geo"

type Client struct{ db *redis.Client }

func New(uri string) (*Client, error) {
	opts, err := redis.ParseURL(uri)
	if err != nil {
		return nil, fmt.Errorf("redis url: %w", err)
	}
	return &Client{db: redis.NewClient(opts)}, nil
}
func (c *Client) Close() error { return c.db.Close() }
func (c *Client) Get(ctx context.Context, key string) (string, error) {
	return c.db.Get(ctx, key).Result()
}
func (c *Client) Set(ctx context.Context, key, value string, ttl time.Duration) error {
	return c.db.Set(ctx, key, value, ttl).Err()
}
func (c *Client) Delete(ctx context.Context, key string) error { return c.db.Del(ctx, key).Err() }

var savePosition = redis.NewScript(`redis.call('HSET', KEYS[1], 'lat', ARGV[1], 'lon', ARGV[2], 'updated_at', ARGV[3]); redis.call('EXPIRE', KEYS[1], ARGV[4]); redis.call('GEOADD', KEYS[2], ARGV[2], ARGV[1], ARGV[5]); return 1`)

func (c *Client) SavePosition(ctx context.Context, p domain.VehiclePosition) error {
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now().UTC()
	}
	key := "live:vehicle:" + strconv.FormatInt(p.VehicleID, 10)
	_, err := savePosition.Run(ctx, c.db, []string{key, positionsKey}, p.Latitude, p.Longitude, p.UpdatedAt.Format(time.RFC3339Nano), 300, p.VehicleID).Result()
	return err
}
func (c *Client) Nearby(ctx context.Context, lat, lon, radiusM float64, limit int) ([]domain.NearbyVehicle, error) {
	rows, err := c.db.GeoSearchLocation(ctx, positionsKey, &redis.GeoSearchLocationQuery{GeoSearchQuery: redis.GeoSearchQuery{Latitude: lat, Longitude: lon, Radius: radiusM, RadiusUnit: "m", Sort: "ASC", Count: limit}, WithDist: true}).Result()
	if err != nil {
		return nil, err
	}
	out := make([]domain.NearbyVehicle, 0, len(rows))
	for _, row := range rows {
		id, e := strconv.ParseInt(row.Name, 10, 64)
		if e != nil {
			continue
		}
		vals, e := c.db.HGetAll(ctx, "live:vehicle:"+row.Name).Result()
		if e != nil || len(vals) == 0 {
			continue
		}
		plat, _ := strconv.ParseFloat(vals["lat"], 64)
		plon, _ := strconv.ParseFloat(vals["lon"], 64)
		at, _ := time.Parse(time.RFC3339Nano, vals["updated_at"])
		out = append(out, domain.NearbyVehicle{VehiclePosition: domain.VehiclePosition{VehicleID: id, Latitude: plat, Longitude: plon, UpdatedAt: at}, DistanceM: row.Dist})
	}
	return out, nil
}
