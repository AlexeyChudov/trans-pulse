package main

import (
	"context"
	"errors"
	"log"
	"sort"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func bulkOperations(ctx context.Context, db *mongo.Database) {
	cases := db.Collection("incident_cases")

	_, _ = cases.DeleteMany(ctx, bson.D{{Key: "_id", Value: bson.D{{Key: "$gte", Value: int64(100001)}}}})
	_, _ = cases.UpdateMany(ctx,
		bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: bson.A{int64(1), int64(2), int64(3)}}}}},
		bson.D{{Key: "$pull", Value: bson.D{{Key: "tags", Value: "bulk-updated"}}}},
	)

	log.Println("Сценарий: пакетная загрузка новых карточек инцидентов и добавление тега существующим.")
	log.Println("Типы операций: InsertOneModel + UpdateOneModel.")
	log.Println("Режим: UNORDERED (ordered=false).")
	log.Println("Обоснование: операции над разными карточками независимы; при ordered=false MongoDB")
	log.Println("может выполнять их параллельно и при ошибке в одном документе не прерывает остальные.")

	now := time.Now().UTC()
	models := []mongo.WriteModel{
		mongo.NewInsertOneModel().SetDocument(bson.M{
			"_id": int64(100001), "trip_id": int64(500), "vehicle_id": int64(100),
			"route_id": int64(5), "title": "Bulk: новый инцидент 1",
			"tags": bson.A{"bulk", "new"}, "status": "OPEN", "comments": bson.A{},
			"created_by": int64(1), "created_at": now, "updated_at": now, "schema_version": int32(1),
		}),
		mongo.NewInsertOneModel().SetDocument(bson.M{
			"_id": int64(100002), "trip_id": int64(501), "vehicle_id": int64(101),
			"route_id": int64(6), "title": "Bulk: новый инцидент 2",
			"tags": bson.A{"bulk", "new"}, "status": "OPEN", "comments": bson.A{},
			"created_by": int64(2), "created_at": now, "updated_at": now, "schema_version": int32(1),
		}),
		// Намеренный дубликат _id для демонстрации частичной ошибки
		mongo.NewInsertOneModel().SetDocument(bson.M{
			"_id": int64(100001), "trip_id": int64(999), "vehicle_id": int64(199),
			"route_id": int64(1), "title": "Bulk: дубликат _id",
			"tags": bson.A{"error"}, "status": "OPEN", "comments": bson.A{},
			"created_by": int64(1), "created_at": now, "updated_at": now, "schema_version": int32(1),
		}),
		mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "_id", Value: int64(1)}}).
			SetUpdate(bson.D{{Key: "$addToSet", Value: bson.D{{Key: "tags", Value: "bulk-updated"}}}}),
		mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "_id", Value: int64(2)}}).
			SetUpdate(bson.D{{Key: "$addToSet", Value: bson.D{{Key: "tags", Value: "bulk-updated"}}}}),
		mongo.NewUpdateOneModel().
			SetFilter(bson.D{{Key: "_id", Value: int64(3)}}).
			SetUpdate(bson.D{{Key: "$addToSet", Value: bson.D{{Key: "tags", Value: "bulk-updated"}}}}),
	}

	result, err := cases.BulkWrite(ctx, models, options.BulkWrite().SetOrdered(false))
	if err != nil {
		var bwe mongo.BulkWriteException
		if errors.As(err, &bwe) {
			log.Println("Обработка частичных ошибок (ожидаемый дубликат _id=100001):")
			for _, we := range bwe.WriteErrors {
				log.Printf("  Операция #%d: код %d — %s", we.Index, we.Code, we.Message)
			}
		} else {
			log.Fatal("bulk write:", err)
		}
	}

	if result != nil {
		log.Printf("Итог пакетной операции (часть успешна): inserted=%d, matched=%d, modified=%d",
			result.InsertedCount, result.MatchedCount, result.ModifiedCount)
	}

	_, _ = cases.DeleteMany(ctx, bson.D{{Key: "_id", Value: bson.D{{Key: "$gte", Value: int64(100001)}}}})
	_, _ = cases.UpdateMany(ctx,
		bson.D{{Key: "_id", Value: bson.D{{Key: "$in", Value: bson.A{int64(1), int64(2), int64(3)}}}}},
		bson.D{{Key: "$pull", Value: bson.D{{Key: "tags", Value: "bulk-updated"}}}},
	)
	log.Println("Тестовые данные bulk очищены.")
}

func compareBulkModes(ctx context.Context, db *mongo.Database) {
	coll := db.Collection("bulk_compare_test")
	_ = coll.Drop(ctx)

	log.Println("--- 5a) Поведение при ошибке в середине пакета (100 операций, ошибка на #49) ---")
	buildWithError := func() []mongo.WriteModel {
		models := make([]mongo.WriteModel, 0, 100)
		for i := 1; i <= 49; i++ {
			models = append(models, mongo.NewInsertOneModel().SetDocument(bson.M{"_id": i, "seq": i}))
		}
		models = append(models, mongo.NewInsertOneModel().SetDocument(bson.M{"_id": 1, "seq": 50}))
		for i := 51; i <= 100; i++ {
			models = append(models, mongo.NewInsertOneModel().SetDocument(bson.M{"_id": i, "seq": i}))
		}
		return models
	}

	runWithError := func(ordered bool) (inserted int64, errCount int) {
		_ = coll.Drop(ctx)
		res, err := coll.BulkWrite(ctx, buildWithError(), options.BulkWrite().SetOrdered(ordered))
		if res != nil {
			inserted = res.InsertedCount
		}
		var bwe mongo.BulkWriteException
		if errors.As(err, &bwe) {
			errCount = len(bwe.WriteErrors)
		} else if err != nil {
			log.Fatal("bulk error test:", err)
		}
		return inserted, errCount
	}

	ordIns, ordErrs := runWithError(true)
	unordIns, unordErrs := runWithError(false)
	log.Printf("  ordered=true : inserted=%d, ошибок=%d (остановился на ошибке #49, остальные 50 не выполнены)", ordIns, ordErrs)
	log.Printf("  ordered=false: inserted=%d, ошибок=%d (пропустил ошибку и выполнил все 99 корректных)", unordIns, unordErrs)

	log.Println("\n--- 5b) Скорость смешанного пакета (400 чередующихся InsertOne/UpdateOne, медиана по 5 запускам) ---")
	const pairs = 200
	buildMixed := func() []mongo.WriteModel {
		models := make([]mongo.WriteModel, 0, pairs*2)
		for i := 1; i <= pairs; i++ {
			models = append(models, mongo.NewInsertOneModel().SetDocument(bson.M{"_id": i, "v": 1}))
			models = append(models, mongo.NewUpdateOneModel().
				SetFilter(bson.D{{Key: "_id", Value: i}}).
				SetUpdate(bson.D{{Key: "$set", Value: bson.D{{Key: "v", Value: 2}}}}))
		}
		return models
	}

	measureMixed := func(ordered bool) float64 {
		times := make([]float64, 5)
		for run := 0; run < 5; run++ {
			_ = coll.Drop(ctx)
			start := time.Now()
			if _, err := coll.BulkWrite(ctx, buildMixed(), options.BulkWrite().SetOrdered(ordered)); err != nil {
				log.Fatal("bulk mixed:", err)
			}
			times[run] = float64(time.Since(start).Microseconds()) / 1000.0
		}
		sort.Float64s(times)
		return times[2]
	}

	ordMs := measureMixed(true)
	unordMs := measureMixed(false)
	log.Printf("  ordered=true  (медиана): %.2f мс (вынужден слать команды по одной при смене типа операции)", ordMs)
	log.Printf("  ordered=false (медиана): %.2f мс (драйвер группирует операции по типу в минимум батчей)", unordMs)
	if unordMs > 0 {
		log.Printf("  Ускорение unordered: %.1fx", ordMs/unordMs)
	}

	_ = coll.Drop(ctx)
}
