package main

import (
	"context"
	"log"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

func concernsAndReadPrefDemo(ctx context.Context, db *mongo.Database) {
	log.Println("Выбранные настройки для сценариев проекта trans-pulse:")
	log.Println("  1) Транзакции (закрытие инцидента + журнал):")
	log.Println("     - readConcern: snapshot       (согласованный снимок на момент начала tx)")
	log.Println("     - writeConcern: majority      (запись не потеряется при падении primary)")
	log.Println("     - readPreference: primary     (транзакции в MongoDB работают через primary)")
	log.Println("  2) Поток телеметрии (telemetry_buckets):")
	log.Println("     - writeConcern: w=1           (минимальная задержка для частых GPS-точек)")
	log.Println("  3) Аналитика и дашборды:")
	log.Println("     - readConcern: majority       (читаем только подтверждённые большинством данные)")
	log.Println("     - readPreference: secondaryPreferred (разгрузка primary, чтение работает при его отказе)")

	coll := db.Collection("incident_cases").Clone(
		options.Collection().
			SetWriteConcern(writeconcern.Majority()).
			SetReadConcern(readconcern.Majority()),
	)
	count, err := coll.CountDocuments(ctx, bson.D{{Key: "status", Value: "OPEN"}})
	if err != nil {
		log.Fatalf("проверка readConcern majority: %v", err)
	}
	log.Printf("  Проверка readConcern=majority: открытых инцидентов = %d", count)
}
