// Команда api запускает REST API trans-pulse.
package main

import (
	"context"
	"errors"
	"github.com/AlexeyChudov/trans-pulse/internal/domain"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/AlexeyChudov/trans-pulse/internal/config"
	httpapi "github.com/AlexeyChudov/trans-pulse/internal/http"
	"github.com/AlexeyChudov/trans-pulse/internal/jwt"
	mongorepo "github.com/AlexeyChudov/trans-pulse/internal/repository/mongo"
	"github.com/AlexeyChudov/trans-pulse/internal/repository/postgres"
	redisrepo "github.com/AlexeyChudov/trans-pulse/internal/repository/redis"
	"github.com/AlexeyChudov/trans-pulse/internal/service"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("приложение остановлено с ошибкой", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := postgres.NewPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	redisClient, err := redisrepo.New(cfg.RedisURL)
	if err != nil {
		return err
	}
	defer func() { _ = redisClient.Close() }()

	mongoClient, err := mongorepo.Connect(ctx, cfg.MongoURI)
	if err != nil {
		return err
	}
	defer func() { _ = mongoClient.Disconnect(context.Background()) }()
	mongoDB := mongoClient.Database(cfg.MongoDB)
	// Схемы валидации и индексы применяются при каждом старте (операция идемпотентна).
	if err := mongorepo.EnsureSchema(ctx, mongoDB); err != nil {
		return err
	}

	tokens, err := jwt.NewManager(cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		return err
	}

	routes := postgres.NewRouteRepository(pool)
	vehicles := postgres.NewVehicleRepository(pool)
	trips := postgres.NewTripRepository(pool)
	incidents := postgres.NewIncidentRepository(pool)
	seconds := func(key string, fallback int) time.Duration {
		v, e := strconv.Atoi(os.Getenv(key))
		if e != nil || v <= 0 {
			v = fallback
		}
		return time.Duration(v) * time.Second
	}
	age := seconds("TELEMETRY_SECONDS", 30)
	monitor := postgres.NewMonitor(pool, seconds("DELAY_SECONDS", 300), age)
	telemetry := mongorepo.NewTelemetryRepository(mongoDB)
	go func() {
		ticker := time.NewTicker(5 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				c, cancel := context.WithTimeout(ctx, 4*time.Second)
				if e := monitor.Check(c); e != nil {
					log.Error("monitor", "error", e)
				}
				cancel()
			}
		}
	}()
	handler := httpapi.NewRouter(httpapi.Deps{
		MongoReport:     telemetry.Daily,
		ValidateVehicle: func(c context.Context, id int64) error { _, e := vehicles.Get(c, id); return e },
		SaveStop:        routes.SaveStop, SaveRouteStops: routes.SaveRouteStops,
		RouteState: func(c context.Context, id int64) (any, error) {
			route, e := routes.Get(c, id)
			if e != nil {
				return nil, e
			}
			out := []map[string]any{}
			for offset := 0; ; offset += 100 {
				batch, e := trips.List(c, domain.TripFilter{RouteID: id, Status: domain.TripInProgress, Limit: 100, Offset: offset})
				if e != nil {
					return nil, e
				}
				for _, t := range batch {
					pos, e := redisClient.Position(c, t.VehicleID)
					available := e == nil
					if pos != nil && time.Since(pos.UpdatedAt) > age {
						pos = nil
					}
					issues, e := incidents.List(c, domain.IncidentFilter{TripID: t.ID, Status: domain.IncidentOpen, Limit: 10})
					if e != nil {
						return nil, e
					}
					delayed := false
					for _, i := range issues {
						if i.Type == "DELAY" {
							delayed = true
						}
					}
					out = append(out, map[string]any{"trip_id": t.ID, "vehicle_id": t.VehicleID, "position": pos, "position_store_available": available, "delayed": delayed})
				}
				if len(batch) < 100 {
					break
				}
			}
			return map[string]any{"route_id": route.ID, "vehicles": out}, nil
		},
		Auth:      service.NewAuthService(postgres.NewUserRepository(pool), tokens),
		Routes:    service.NewRouteService(routes),
		Vehicles:  service.NewVehicleService(vehicles),
		Trips:     service.NewTripService(trips, routes, vehicles, nil),
		Incidents: service.NewIncidentService(incidents, nil),
		Telemetry: service.NewTelemetryService(telemetry, vehicles, nil).WithMonitoring(redisClient, monitor.Observe, age),
		Journals:  service.NewJournalService(mongorepo.NewJournalRepository(mongoDB), trips, nil),
		Cases:     service.NewCaseService(mongorepo.NewCaseRepository(mongoDB), incidents, trips, nil),
		Geo:       service.NewGeoService(mongorepo.NewStopPointRepository(mongoDB), mongorepo.NewRouteProfileRepository(mongoDB), routes),
		Analytics: service.NewCachedAnalytics(postgres.NewAnalyticsRepository(pool), redisClient),
		Live:      redisClient,
		Tokens:    tokens,
		Logger:    log,
	})

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serverErr := make(chan error, 1)
	go func() {
		log.Info("сервер запущен", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			serverErr <- err
		}
	}()

	select {
	case err := <-serverErr:
		return err
	case <-ctx.Done():
		log.Info("получен сигнал остановки, завершаем работу")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
