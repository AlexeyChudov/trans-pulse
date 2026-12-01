package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync/atomic"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func transactions(ctx context.Context, client *mongo.Client, db *mongo.Database) {
	log.Println("Сценарий: закрытие инцидента (incident_cases + trip_journals).")
	log.Println("  Шаг 1: перевести карточку в incident_cases из OPEN в CLOSED.")
	log.Println("  Шаг 2: добавить запись о закрытии в журнал рейса trip_journals.")
	log.Println("Обе коллекции должны измениться атомарно: частичное состояние недопустимо.")

	cases := db.Collection("incident_cases")
	journals := db.Collection("trip_journals")

	const testCaseID = int64(99001)
	const testTripID = int64(99001)
	now := time.Now().UTC()

	resetTestDocs := func(withJournal bool) {
		_, _ = cases.DeleteOne(ctx, bson.D{{Key: "_id", Value: testCaseID}})
		_, _ = journals.DeleteOne(ctx, bson.D{{Key: "_id", Value: testTripID}})
		_, err := cases.InsertOne(ctx, bson.M{
			"_id": testCaseID, "trip_id": testTripID, "vehicle_id": int64(50),
			"route_id": int64(3), "title": "Тест транзакции",
			"tags": bson.A{"test"}, "status": "OPEN", "comments": bson.A{},
			"created_by": int64(1), "created_at": now, "updated_at": now, "schema_version": int32(1),
		})
		if err != nil {
			log.Fatal("подготовка карточки:", err)
		}
		if withJournal {
			_, err = journals.InsertOne(ctx, bson.M{
				"_id": testTripID, "events": bson.A{bson.M{"at": now, "type": "DEPARTED"}},
				"last_event_at": now, "created_at": now, "updated_at": now, "schema_version": int32(1),
			})
			if err != nil {
				log.Fatal("подготовка журнала:", err)
			}
		}
	}

	closeIncidentStep := func(sc context.Context) error {
		closeTime := time.Now().UTC()
		res, err := cases.UpdateOne(sc,
			bson.D{{Key: "_id", Value: testCaseID}, {Key: "status", Value: "OPEN"}},
			bson.D{{Key: "$set", Value: bson.D{
				{Key: "status", Value: "CLOSED"},
				{Key: "closed_at", Value: closeTime},
				{Key: "closed_by", Value: int64(5)},
				{Key: "updated_at", Value: closeTime},
			}}},
		)
		if err != nil {
			return err
		}
		if res.ModifiedCount == 0 {
			return fmt.Errorf("карточка %d не найдена или уже закрыта", testCaseID)
		}

		res2, err := journals.UpdateOne(sc,
			bson.D{{Key: "_id", Value: testTripID}},
			bson.D{
				{Key: "$push", Value: bson.D{{Key: "events", Value: bson.M{
					"at": closeTime, "type": "NOTE", "note": "Инцидент закрыт",
				}}}},
				{Key: "$set", Value: bson.D{
					{Key: "last_event_at", Value: closeTime},
					{Key: "updated_at", Value: closeTime},
				}},
			},
		)
		if err != nil {
			return err
		}
		if res2.MatchedCount == 0 {
			return fmt.Errorf("журнал рейса %d не найден", testTripID)
		}
		return nil
	}

	log.Println("\n--- 3a) Успешное завершение транзакции ---")
	resetTestDocs(true)
	if err := runTransaction(ctx, client, closeIncidentStep); err != nil {
		log.Fatalf("неожиданная ошибка транзакции: %v", err)
	}
	var cDoc, jDoc bson.M
	_ = cases.FindOne(ctx, bson.D{{Key: "_id", Value: testCaseID}}).Decode(&cDoc)
	_ = journals.FindOne(ctx, bson.D{{Key: "_id", Value: testTripID}}).Decode(&jDoc)
	log.Printf("  Коммит успешен: incident_cases.status=%v, событий в trip_journals=%d",
		cDoc["status"], len(jDoc["events"].(bson.A)))

	log.Println("\n--- 3b) Откат транзакции (шаг 1 прошёл, шаг 2 упал) ---")
	resetTestDocs(false)
	err := runTransaction(ctx, client, closeIncidentStep)
	log.Printf("  Транзакция завершилась с ошибкой (ожидаемо): %v", err)

	var afterRollback bson.M
	_ = cases.FindOne(ctx, bson.D{{Key: "_id", Value: testCaseID}}).Decode(&afterRollback)
	log.Printf("  Проверка после отката: incident_cases.status=%v (ожидалось OPEN)", afterRollback["status"])
	if afterRollback["status"] != "OPEN" {
		log.Fatal("ошибка: шаг 1 не откатился!")
	}

	log.Println("\n--- 3c) Обработка временной ошибки (WriteConflict -> TransientTransactionError) ---")
	resetTestDocs(true)

	// Фоновая транзакция Tx1 держит блокировку на testCaseID, чтобы первая попытка Tx2 получила WriteConflict.
	tx1Locked := make(chan struct{})
	tx2HitConflict := make(chan struct{})
	tx1Done := make(chan error, 1)

	go func() {
		sess1, err := client.StartSession()
		if err != nil {
			tx1Done <- err
			return
		}
		defer sess1.EndSession(ctx)

		if err := sess1.StartTransaction(); err != nil {
			tx1Done <- err
			return
		}
		sc1 := mongo.NewSessionContext(ctx, sess1)
		_, err = cases.UpdateOne(sc1,
			bson.D{{Key: "_id", Value: testCaseID}},
			bson.D{{Key: "$addToSet", Value: bson.D{{Key: "tags", Value: "tx1-lock"}}}},
		)
		if err != nil {
			_ = sess1.AbortTransaction(ctx)
			tx1Done <- err
			return
		}
		close(tx1Locked)

		select {
		case <-tx2HitConflict:
		case <-time.After(2 * time.Second):
		}
		tx1Done <- sess1.CommitTransaction(ctx)
	}()

	<-tx1Locked
	var attempts atomic.Int32
	var conflictOnce atomic.Bool

	err = runTransaction(ctx, client, func(sc context.Context) error {
		n := attempts.Add(1)
		err := closeIncidentStep(sc)
		if err != nil {
			var ce mongo.CommandError
			isTransient := errors.As(err, &ce) && ce.HasErrorLabel("TransientTransactionError")
			log.Printf("  Попытка #%d не удалась (TransientTransactionError=%v): %v", n, isTransient, err)
			if conflictOnce.CompareAndSwap(false, true) {
				close(tx2HitConflict)
			}
			return err
		}
		log.Printf("  Попытка #%d завершилась успешно!", n)
		return nil
	})
	if tx1Err := <-tx1Done; tx1Err != nil {
		log.Fatalf("ошибка фоновой Tx1: %v", tx1Err)
	}
	if err != nil {
		log.Fatalf("повтор Tx2 не удался: %v", err)
	}

	var afterRetry bson.M
	_ = cases.FindOne(ctx, bson.D{{Key: "_id", Value: testCaseID}}).Decode(&afterRetry)
	log.Printf("  Итог после автоповтора (%d попытки): status=%v, tags=%v",
		attempts.Load(), afterRetry["status"], afterRetry["tags"])

	_, _ = cases.DeleteOne(ctx, bson.D{{Key: "_id", Value: testCaseID}})
	_, _ = journals.DeleteOne(ctx, bson.D{{Key: "_id", Value: testTripID}})
}

func runTransaction(ctx context.Context, client *mongo.Client, fn func(ctx context.Context) error) error {
	txOpts := options.Transaction().
		SetReadConcern(readconcern.Snapshot()).
		SetWriteConcern(writeconcern.Majority()).
		SetReadPreference(readpref.Primary())

	session, err := client.StartSession(options.Session().SetDefaultTransactionOptions(txOpts))
	if err != nil {
		return fmt.Errorf("start session: %w", err)
	}
	defer session.EndSession(ctx)

	_, err = session.WithTransaction(ctx, func(sc context.Context) (any, error) {
		return nil, fn(sc)
	})
	return err
}
