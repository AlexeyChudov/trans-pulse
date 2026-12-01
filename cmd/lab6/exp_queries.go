package main

import (
	"context"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func queryOptimization(ctx context.Context, db *mongo.Database) {
	cases := db.Collection("incident_cases")
	telem := db.Collection("telemetry_buckets")

	q1Filter := bson.D{
		{Key: "vehicle_id", Value: int64(42)},
		{Key: "status", Value: "OPEN"},
	}
	log.Println("\n--- Запрос 1: Открытые карточки инцидентов автобуса №42 ---")
	log.Println("Фильтр: {vehicle_id: 42, status: \"OPEN\"}")

	_ = cases.Indexes().DropAll(ctx)
	log.Println("\n[ДО оптимизации — без индекса]")
	q1Before := benchmarkQuery(ctx, cases, q1Filter, benchRuns)

	log.Println("\nСоздаём составной индекс {vehicle_id: 1, status: 1}:")
	log.Println("  Обоснование: оба поля участвуют в точном сравнении (equality);")
	log.Println("  vehicle_id имеет ~200 уникальных значений, status — только 2 (OPEN/CLOSED),")
	log.Println("  поэтому более селективный vehicle_id идёт первым.")
	if _, err := cases.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "vehicle_id", Value: 1}, {Key: "status", Value: 1}},
	}); err != nil {
		log.Fatal("create index q1:", err)
	}

	log.Println("\n[ПОСЛЕ оптимизации — с индексом {vehicle_id: 1, status: 1}]")
	q1After := benchmarkQuery(ctx, cases, q1Filter, benchRuns)
	printComparison("Запрос 1 (incident_cases)", q1Before, q1After)

	q2Filter := bson.D{
		{Key: "vehicle_id", Value: int64(10)},
		{Key: "hour", Value: bson.D{
			{Key: "$gte", Value: time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC)},
			{Key: "$lt", Value: time.Date(2026, 10, 4, 0, 0, 0, 0, time.UTC)},
		}},
	}
	log.Println("\n--- Запрос 2: Корзины телеметрии автобуса №10 за 48 часов ---")
	log.Println("Фильтр: {vehicle_id: 10, hour: {$gte: 2026-10-02T00:00Z, $lt: 2026-10-04T00:00Z}}")

	_ = telem.Indexes().DropAll(ctx)
	log.Println("\n[ДО оптимизации — без индекса]")
	q2Before := benchmarkQuery(ctx, telem, q2Filter, benchRuns)

	log.Println("\nСоздаём уникальный составной индекс {vehicle_id: 1, hour: 1}:")
	log.Println("  Обоснование (правило ESR): vehicle_id проверяется на равенство (Equality) и")
	log.Println("  идёт первым, hour — диапазон (Range) и идёт вторым; уникальность также")
	log.Println("  гарантирует ровно один документ-корзину на автобус в час.")
	if _, err := telem.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    bson.D{{Key: "vehicle_id", Value: 1}, {Key: "hour", Value: 1}},
		Options: options.Index().SetUnique(true),
	}); err != nil {
		log.Fatal("create index q2:", err)
	}

	log.Println("\n[ПОСЛЕ оптимизации — с индексом {vehicle_id: 1, hour: 1} unique]")
	q2After := benchmarkQuery(ctx, telem, q2Filter, benchRuns)
	printComparison("Запрос 2 (telemetry_buckets)", q2Before, q2After)

	ensureBaseIndexes(ctx, db)
}

type queryStats struct {
	plan              string
	indexName         string
	medianExecMillis  int64
	medianClientMs    float64
	totalDocsExamined int64
	totalKeysExamined int64
	nReturned         int64
}

type explainStage struct {
	Stage      string        `bson:"stage"`
	IndexName  string        `bson:"indexName"`
	InputStage *explainStage `bson:"inputStage"`
}

type explainResponse struct {
	QueryPlanner struct {
		WinningPlan explainStage `bson:"winningPlan"`
	} `bson:"queryPlanner"`
	ExecutionStats struct {
		ExecutionTimeMillis int64 `bson:"executionTimeMillis"`
		TotalDocsExamined   int64 `bson:"totalDocsExamined"`
		TotalKeysExamined   int64 `bson:"totalKeysExamined"`
		NReturned           int64 `bson:"nReturned"`
	} `bson:"executionStats"`
}

func benchmarkQuery(ctx context.Context, coll *mongo.Collection, filter bson.D, runs int) queryStats {
	clientTimes := make([]float64, runs)
	execMillis := make([]int64, runs)
	var stats queryStats

	explainCmd := bson.D{
		{Key: "explain", Value: bson.D{
			{Key: "find", Value: coll.Name()},
			{Key: "filter", Value: filter},
		}},
		{Key: "verbosity", Value: "executionStats"},
	}

	for i := 0; i < runs; i++ {
		start := time.Now()
		cur, err := coll.Find(ctx, filter)
		if err != nil {
			log.Fatal("find:", err)
		}
		var results []bson.M
		if err := cur.All(ctx, &results); err != nil {
			log.Fatal("cursor:", err)
		}
		clientTimes[i] = float64(time.Since(start).Microseconds()) / 1000.0

		var exp explainResponse
		if err := coll.Database().RunCommand(ctx, explainCmd).Decode(&exp); err != nil {
			log.Fatal("explain:", err)
		}
		execMillis[i] = exp.ExecutionStats.ExecutionTimeMillis
		stats.totalDocsExamined = exp.ExecutionStats.TotalDocsExamined
		stats.totalKeysExamined = exp.ExecutionStats.TotalKeysExamined
		stats.nReturned = exp.ExecutionStats.NReturned
		if i == 0 {
			stats.plan, stats.indexName = describePlan(&exp.QueryPlanner.WinningPlan)
		}
	}

	sort.Float64s(clientTimes)
	sort.Slice(execMillis, func(i, j int) bool { return execMillis[i] < execMillis[j] })
	stats.medianClientMs = clientTimes[runs/2]
	stats.medianExecMillis = execMillis[runs/2]

	idxInfo := ""
	if stats.indexName != "" {
		idxInfo = fmt.Sprintf(" (index: %s)", stats.indexName)
	}
	log.Printf("  План: %s%s", stats.plan, idxInfo)
	log.Printf("  Запусков: %d | Медиана executionTimeMillis: %d мс | Медиана клиента: %.2f мс",
		runs, stats.medianExecMillis, stats.medianClientMs)
	log.Printf("  totalDocsExamined: %d | totalKeysExamined: %d | nReturned: %d",
		stats.totalDocsExamined, stats.totalKeysExamined, stats.nReturned)
	return stats
}

func describePlan(wp *explainStage) (stage string, indexName string) {
	var stages []string
	for cur := wp; cur != nil; cur = cur.InputStage {
		if cur.Stage != "" {
			stages = append(stages, cur.Stage)
		}
		if cur.IndexName != "" {
			indexName = cur.IndexName
		}
	}
	if len(stages) == 0 {
		return "UNKNOWN", indexName
	}
	return strings.Join(stages, " -> "), indexName
}

func printComparison(name string, before, after queryStats) {
	log.Printf("\n  === Сравнение: %s (медиана по %d запускам) ===", name, benchRuns)
	log.Printf("  %-26s %15s %15s", "Метрика", "ДО", "ПОСЛЕ")
	log.Printf("  %-26s %15s %15s", "План", before.plan, after.plan)
	log.Printf("  %-26s %15d %15d", "executionTimeMillis (мс)", before.medianExecMillis, after.medianExecMillis)
	log.Printf("  %-26s %15.2f %15.2f", "Время клиента (мс)", before.medianClientMs, after.medianClientMs)
	log.Printf("  %-26s %15d %15d", "totalDocsExamined", before.totalDocsExamined, after.totalDocsExamined)
	log.Printf("  %-26s %15d %15d", "totalKeysExamined", before.totalKeysExamined, after.totalKeysExamined)
	log.Printf("  %-26s %15d %15d", "nReturned", before.nReturned, after.nReturned)
	if after.medianClientMs > 0 {
		log.Printf("  Ускорение (по клиенту): %.1fx", before.medianClientMs/after.medianClientMs)
	}
}
