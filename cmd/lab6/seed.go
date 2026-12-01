package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func seedData(ctx context.Context, db *mongo.Database) {
	log.Println("Генерация тестовых данных...")
	r := rand.New(rand.NewSource(42))

	cases := db.Collection("incident_cases")
	_ = cases.Drop(ctx)
	const totalCases = 25000
	const batchSize = 5000
	baseTime := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)

	for start := 0; start < totalCases; start += batchSize {
		docs := make([]any, 0, batchSize)
		for i := start; i < start+batchSize && i < totalCases; i++ {
			doc := bson.M{
				"_id":            int64(i + 1),
				"trip_id":        int64(r.Intn(5000) + 1),
				"vehicle_id":     int64(r.Intn(200) + 1),
				"route_id":       int64(r.Intn(20) + 1),
				"title":          fmt.Sprintf("Инцидент №%d: задержка на маршруте", i+1),
				"tags":           randomTags(r),
				"status":         "OPEN",
				"comments":       bson.A{},
				"created_by":     int64(r.Intn(10) + 1),
				"created_at":     baseTime.Add(-time.Duration(r.Intn(720)) * time.Hour),
				"updated_at":     baseTime.Add(-time.Duration(r.Intn(24)) * time.Hour),
				"schema_version": int32(1),
			}
			if r.Float64() < 0.6 {
				doc["status"] = "CLOSED"
				doc["closed_at"] = baseTime.Add(-time.Duration(r.Intn(360)) * time.Hour)
				doc["closed_by"] = int64(r.Intn(10) + 1)
			}
			docs = append(docs, doc)
		}
		if _, err := cases.InsertMany(ctx, docs); err != nil {
			log.Fatal("seed incident_cases:", err)
		}
	}
	log.Printf("  incident_cases: %d документов", totalCases)

	telem := db.Collection("telemetry_buckets")
	_ = telem.Drop(ctx)
	const totalBuckets = 30000
	startHour := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

	for start := 0; start < totalBuckets; start += batchSize {
		telDocs := make([]any, 0, batchSize)
		for i := start; i < start+batchSize && i < totalBuckets; i++ {
			vehicleID := int64(i%200 + 1)
			hour := startHour.Add(time.Duration(i/200) * time.Hour)
			nPoints := 5 + r.Intn(12)
			points := make(bson.A, 0, nPoints)
			for j := 0; j < nPoints; j++ {
				points = append(points, bson.M{
					"ts":    hour.Add(time.Duration(j*5) * time.Second),
					"lat":   55.0 + r.Float64()*0.2,
					"lon":   82.9 + r.Float64()*0.2,
					"speed": r.Float64() * 60,
				})
			}
			telDocs = append(telDocs, bson.M{
				"_id":            bson.NewObjectID(),
				"vehicle_id":     vehicleID,
				"hour":           hour,
				"count":          int32(nPoints),
				"points":         points,
				"schema_version": int32(1),
			})
		}
		if _, err := telem.InsertMany(ctx, telDocs); err != nil {
			log.Fatal("seed telemetry_buckets:", err)
		}
	}
	log.Printf("  telemetry_buckets: %d документов", totalBuckets)

	journals := db.Collection("trip_journals")
	_ = journals.Drop(ctx)
	const totalJournals = 2000
	jDocs := make([]any, totalJournals)
	for i := range jDocs {
		t := baseTime.Add(-time.Duration(r.Intn(720)) * time.Hour)
		nEvents := 2 + r.Intn(6)
		events := make(bson.A, 0, nEvents)
		for j := 0; j < nEvents; j++ {
			t = t.Add(time.Duration(5+r.Intn(30)) * time.Minute)
			evt := bson.M{"at": t, "type": "NOTE", "note": fmt.Sprintf("Событие %d", j+1)}
			switch {
			case j == 0:
				evt = bson.M{"at": t, "type": "DEPARTED"}
			case r.Float64() < 0.3:
				evt = bson.M{"at": t, "type": "DELAY_DETECTED", "delay_seconds": r.Intn(600)}
			case r.Float64() < 0.5:
				evt = bson.M{"at": t, "type": "ARRIVED_AT_STOP", "stop_id": int64(r.Intn(300) + 1)}
			}
			events = append(events, evt)
		}
		jDocs[i] = bson.M{
			"_id":            int64(i + 1),
			"events":         events,
			"last_event_at":  t,
			"created_at":     baseTime.Add(-time.Duration(r.Intn(720)) * time.Hour),
			"updated_at":     baseTime,
			"schema_version": int32(1),
		}
	}
	if _, err := journals.InsertMany(ctx, jDocs); err != nil {
		log.Fatal("seed trip_journals:", err)
	}
	log.Printf("  trip_journals: %d документов", totalJournals)

	ensureBaseIndexes(ctx, db)
	log.Println("Тестовые данные и базовые индексы созданы.")
}

func ensureBaseIndexes(ctx context.Context, db *mongo.Database) {
	if _, err := db.Collection("incident_cases").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "trip_id", Value: 1}}},
		{Keys: bson.D{{Key: "vehicle_id", Value: 1}, {Key: "status", Value: 1}}},
	}); err != nil {
		log.Fatal("индексы incident_cases:", err)
	}
	if _, err := db.Collection("telemetry_buckets").Indexes().CreateMany(ctx, []mongo.IndexModel{
		{Keys: bson.D{{Key: "vehicle_id", Value: 1}, {Key: "hour", Value: 1}}, Options: options.Index().SetUnique(true)},
	}); err != nil {
		log.Fatal("индексы telemetry_buckets:", err)
	}
}

func randomTags(r *rand.Rand) bson.A {
	all := []string{"delay", "traffic", "breakdown", "weather", "resolved", "critical", "minor"}
	n := 1 + r.Intn(3)
	tags := bson.A{}
	used := map[int]bool{}
	for i := 0; i < n; i++ {
		idx := r.Intn(len(all))
		if !used[idx] {
			tags = append(tags, all[idx])
			used[idx] = true
		}
	}
	return tags
}
