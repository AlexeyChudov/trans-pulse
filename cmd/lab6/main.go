// Лабораторная работа 6: анализ запросов, bulk-операции, транзакции и Replica Set в MongoDB.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

const benchRuns = 7

var defaultRSHosts = []string{
	"127.0.0.1:27017",
	"127.0.0.1:27018",
	"127.0.0.1:27019",
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	log.SetFlags(0)

	uri := flag.String("uri", os.Getenv("LAB6_MONGO_URI"), "MongoDB URI (seed list Replica Set)")
	adminURI := flag.String("admin-uri", os.Getenv("LAB6_ADMIN_URI"), "Опциональный root URI для fsync при замере размера индексов")
	dbName := flag.String("db", envOr("MONGO_APP_DATABASE", "course_app"), "Имя базы данных")
	doSeed := flag.Bool("seed", false, "сгенерировать тестовые данные и выйти")
	doProbe := flag.Bool("probe", false, "серия контрольных записей (для проверки failover в реальном времени)")
	probeDuration := flag.Duration("probe-duration", 25*time.Second, "длительность серии -probe")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	client, activeHost, err := connectMongo(ctx, *uri)
	if err != nil {
		log.Fatal("подключение к MongoDB:", err)
	}
	defer client.Disconnect(ctx)

	var adminClient *mongo.Client
	if *adminURI != "" {
		if ac, _, err := connectMongo(ctx, *adminURI); err == nil {
			adminClient = ac
			defer adminClient.Disconnect(ctx)
		}
	}

	log.Printf("Подключено к MongoDB (цель: %s, БД: %s)", activeHost, *dbName)
	db := client.Database(*dbName)

	if *doSeed {
		seedData(ctx, db)
		return
	}
	if *doProbe {
		runProbeLoop(ctx, db, *probeDuration)
		return
	}

	log.Println("\n========== ЧАСТЬ 1: АНАЛИЗ И ОПТИМИЗАЦИЯ ЗАПРОСОВ ==========")
	queryOptimization(ctx, db)

	log.Println("\n========== ЧАСТЬ 2: BULK-ОПЕРАЦИИ ==========")
	bulkOperations(ctx, db)

	log.Println("\n========== ЧАСТЬ 3: ТРАНЗАКЦИИ ==========")
	transactions(ctx, client, db)

	log.Println("\n========== ЧАСТЬ 4: READ/WRITE CONCERN И READ PREFERENCE ==========")
	concernsAndReadPrefDemo(ctx, db)

	log.Println("\n========== ЧАСТЬ 5: СРАВНЕНИЕ ORDERED И UNORDERED BULK ==========")
	compareBulkModes(ctx, db)

	log.Println("\n========== ЧАСТЬ 6: ВЛИЯНИЕ ИНДЕКСОВ НА ЗАПИСЬ И РАЗМЕР ХРАНЕНИЯ ==========")
	indexWriteAndStorageImpact(ctx, db, adminClient)

	log.Println("\n========== ВСЕ ЗАДАНИЯ ВЫПОЛНЕНЫ ==========")
}

func connectMongo(ctx context.Context, explicitURI string) (*mongo.Client, string, error) {
	if explicitURI != "" {
		client, err := mongo.Connect(options.Client().ApplyURI(explicitURI))
		if err != nil {
			return nil, "", err
		}
		if err := client.Ping(ctx, nil); err != nil {
			_ = client.Disconnect(ctx)
			return nil, "", err
		}
		return client, "replica-set-uri", nil
	}

	var lastErr error
	for _, host := range defaultRSHosts {
		tryCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		opts := options.Client().
			ApplyURI("mongodb://" + host + "/?directConnection=true").
			SetServerSelectionTimeout(2 * time.Second)
		client, err := mongo.Connect(opts)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}
		var hello bson.M
		err = client.Database("admin").RunCommand(tryCtx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello)
		cancel()
		if err != nil {
			_ = client.Disconnect(ctx)
			lastErr = err
			continue
		}
		if isPrimary, _ := hello["isWritablePrimary"].(bool); isPrimary {
			return client, host, nil
		}
		_ = client.Disconnect(ctx)
	}

	if lastErr != nil {
		return nil, "", fmt.Errorf("primary в Replica Set не найден (%v)", lastErr)
	}
	return nil, "", errors.New("primary в Replica Set не найден на портах 27017..27019")
}

// runProbeLoop пишет по 1 контрольному документу в секунду в replication_probe
// с writeConcern=majority, фиксируя время ошибки/переключения при падении primary.
func runProbeLoop(ctx context.Context, db *mongo.Database, duration time.Duration) {
	coll := db.Collection("replication_probe").Clone(
		options.Collection().SetWriteConcern(writeconcern.Majority()),
	)
	end := time.Now().Add(duration)
	seq := 0
	for time.Now().Before(end) {
		seq++
		ts := time.Now().UTC()
		marker := fmt.Sprintf("go-probe-%s-%d", ts.Format("150405.000"), seq)
		opCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		start := time.Now()
		_, err := coll.InsertOne(opCtx, bson.M{
			"marker":    marker,
			"createdAt": ts,
			"writer":    "go-app",
		})
		cancel()
		elapsed := time.Since(start).Round(time.Millisecond)
		if err != nil {
			log.Printf("[%s] #%02d FAIL (%s): %v", ts.Format("15:04:05"), seq, elapsed, err)
		} else {
			var hello struct {
				Primary string `bson:"primary"`
			}
			_ = db.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello)
			log.Printf("[%s] #%02d OK   (%s) primary=%s marker=%s", ts.Format("15:04:05"), seq, elapsed, hello.Primary, marker)
		}
		time.Sleep(1 * time.Second)
	}
}
