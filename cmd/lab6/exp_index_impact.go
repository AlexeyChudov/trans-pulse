package main

import (
	"context"
	"fmt"
	"log"
	"math/rand"
	"sort"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

type storageStatsDoc struct {
	StorageStats struct {
		Size           float64            `bson:"size"`
		Count          int64              `bson:"count"`
		StorageSize    float64            `bson:"storageSize"`
		NIndexes       int64              `bson:"nindexes"`
		TotalIndexSize float64            `bson:"totalIndexSize"`
		TotalSize      float64            `bson:"totalSize"`
		IndexSizes     map[string]float64 `bson:"indexSizes"`
	} `bson:"storageStats"`
}

func indexWriteAndStorageImpact(ctx context.Context, db *mongo.Database, adminClient *mongo.Client) {
	coll := db.Collection("index_impact_test")
	_ = coll.Drop(ctx)

	const totalDocs = 20000
	const batchSize = 2000
	const runs = 5

	r := rand.New(rand.NewSource(123))
	baseTime := time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	batches := make([][]any, 0, totalDocs/batchSize)
	for start := 0; start < totalDocs; start += batchSize {
		batch := make([]any, 0, batchSize)
		for i := start; i < start+batchSize; i++ {
			status := "OPEN"
			if r.Float64() < 0.6 {
				status = "CLOSED"
			}
			batch = append(batch, bson.M{
				"_id":            int64(i + 1),
				"trip_id":        int64(r.Intn(5000) + 1),
				"vehicle_id":     int64(r.Intn(200) + 1),
				"route_id":       int64(r.Intn(20) + 1),
				"title":          fmt.Sprintf("Инцидент №%d: проверка влияния индексов", i+1),
				"tags":           randomTags(r),
				"status":         status,
				"comments":       bson.A{},
				"created_by":     int64(r.Intn(10) + 1),
				"created_at":     baseTime.Add(-time.Duration(r.Intn(720)) * time.Hour),
				"updated_at":     baseTime,
				"schema_version": int32(1),
			})
		}
		batches = append(batches, batch)
	}

	secondaryIndexes := []mongo.IndexModel{
		{Keys: bson.D{{Key: "vehicle_id", Value: 1}, {Key: "status", Value: 1}}},
		{Keys: bson.D{{Key: "trip_id", Value: 1}}},
		{Keys: bson.D{{Key: "route_id", Value: 1}, {Key: "created_at", Value: -1}}},
		{Keys: bson.D{{Key: "tags", Value: 1}}},
	}

	measureInsert := func(withIndexes bool) (medianMs float64, stats storageStatsDoc) {
		times := make([]float64, runs)
		for run := 0; run < runs; run++ {
			_ = coll.Drop(ctx)
			if withIndexes {
				if _, err := coll.Indexes().CreateMany(ctx, secondaryIndexes); err != nil {
					log.Fatal("create secondary indexes:", err)
				}
			}
			start := time.Now()
			for _, batch := range batches {
				if _, err := coll.InsertMany(ctx, batch); err != nil {
					log.Fatal("insert batch:", err)
				}
			}
			times[run] = float64(time.Since(start).Microseconds()) / 1000.0
		}
		sort.Float64s(times)

		// Сбрасываем страницы WiredTiger на диск, чтобы $collStats показал реальный размер хранения
		fsyncClient := db.Client()
		if adminClient != nil {
			fsyncClient = adminClient
		}
		if err := fsyncClient.Database("admin").RunCommand(ctx, bson.D{{Key: "fsync", Value: 1}}).Err(); err != nil {
			log.Printf("  предупреждение: fsync пропущен (%v)", err)
		}

		cur, err := coll.Aggregate(ctx, mongo.Pipeline{
			{{Key: "$collStats", Value: bson.D{{Key: "storageStats", Value: bson.D{{Key: "scale", Value: 1024}}}}}},
		})
		if err != nil {
			log.Fatal("collStats:", err)
		}
		var out []storageStatsDoc
		if err := cur.All(ctx, &out); err != nil || len(out) == 0 {
			log.Fatal("collStats decode:", err)
		}
		return times[runs/2], out[0]
	}

	noIdxMs, noIdxStats := measureInsert(false)
	withIdxMs, withIdxStats := measureInsert(true)

	s0 := noIdxStats.StorageStats
	s1 := withIdxStats.StorageStats

	log.Printf("Вставка %d документов (медиана из %d прогонов):", totalDocs, runs)
	log.Printf("  %-34s %14s %14s", "Метрика", "Без доп.инд.(1)", "С индексами(5)")
	log.Printf("  %-34s %14.2f %14.2f", "Время вставки (мс)", noIdxMs, withIdxMs)
	log.Printf("  %-34s %14.0f %14.0f", "Скорость (док/сек)", float64(totalDocs)/(noIdxMs/1000.0), float64(totalDocs)/(withIdxMs/1000.0))
	log.Printf("  %-34s %14.0f %14.0f", "Данные без сжатия, size (КБ)", s0.Size, s1.Size)
	log.Printf("  %-34s %14.0f %14.0f", "Данные на диске, storageSize (КБ)", s0.StorageSize, s1.StorageSize)
	log.Printf("  %-34s %14.0f %14.0f", "Индексы, totalIndexSize (КБ)", s0.TotalIndexSize, s1.TotalIndexSize)
	log.Printf("  %-34s %14.0f %14.0f", "Всего на диске, totalSize (КБ)", s0.TotalSize, s1.TotalSize)

	slowdown := withIdxMs / noIdxMs
	idxShare := 100.0 * s1.TotalIndexSize / s1.TotalSize
	log.Printf("\n  Замедление вставки с 4 вторичными индексами: %.2fx (+%.0f%% к времени записи)",
		slowdown, (slowdown-1)*100)
	log.Printf("  Размер индексов вырос в %.1fx (с %.0f КБ до %.0f КБ, %.1f%% от всего места на диске).",
		s1.TotalIndexSize/s0.TotalIndexSize, s0.TotalIndexSize, s1.TotalIndexSize, idxShare)

	log.Println("  Размеры отдельных индексов (КБ):")
	idxNames := make([]string, 0, len(s1.IndexSizes))
	for k := range s1.IndexSizes {
		idxNames = append(idxNames, k)
	}
	sort.Strings(idxNames)
	for _, name := range idxNames {
		log.Printf("    %-25s %.0f КБ", name, s1.IndexSizes[name])
	}

	_ = coll.Drop(ctx)
}
