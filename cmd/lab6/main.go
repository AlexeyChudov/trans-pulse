// Лабораторная работа 6: анализ запросов, bulk-операции, транзакции и Replica Set в MongoDB.
// Запуск: go run ./cmd/lab6 -seed && go run ./cmd/lab6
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
)

const (
	dbName    = "trans_pulse"
	benchRuns = 7
)

var defaultRSHosts = []string{
	"127.0.0.1:27017",
	"127.0.0.1:27018",
	"127.0.0.1:27019",
}

func main() {
	log.SetFlags(0)

	uri := flag.String("uri", os.Getenv("LAB6_MONGO_URI"), "MongoDB URI (если пусто — автопоиск primary на localhost:27017..27019)")
	doSeed := flag.Bool("seed", false, "сгенерировать тестовые данные и выйти")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	client, activeHost, err := connectMongo(ctx, *uri)
	if err != nil {
		log.Fatal("подключение к MongoDB:", err)
	}
	defer client.Disconnect(ctx)

	log.Printf("Подключено к MongoDB (узел: %s)", activeHost)
	db := client.Database(dbName)

	if *doSeed {
		seedData(ctx, db)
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
	indexWriteAndStorageImpact(ctx, db)

	log.Println("\n========== ВСЕ ЗАДАНИЯ ВЫПОЛНЕНЫ ==========")
}

// connectMongo подключается по явному URI или находит текущий primary среди локальных узлов Replica Set.
// Прямое подключение к найденному primary позволяет запускать программу с хоста без правки /etc/hosts.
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
		return client, explicitURI, nil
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
