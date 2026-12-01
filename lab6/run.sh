#!/usr/bin/env bash
# Полный запуск лабораторной работы 6.
# Использование: bash lab6/run.sh
set -e
cd "$(dirname "$0")/.."

mkdir -p lab6/results

echo "========================================"
echo "  Лабораторная работа 6: MongoDB"
echo "========================================"

echo ""
echo "=== Шаг 1: Поднимаем Replica Set ==="
docker compose -f lab6/docker-compose.rs.yml up -d
sleep 3

echo ""
echo "=== Шаг 2: Инициализируем Replica Set ==="
bash lab6/rs/init.sh

echo ""
echo "=== Шаг 3: Генерируем тестовые данные ==="
go run ./cmd/lab6 -seed

echo ""
echo "=== Шаг 4: Запускаем основную программу ==="
go run ./cmd/lab6 2>&1 | tee lab6/results/output.txt

echo ""
echo "=== Шаг 5: Демонстрация отказоустойчивости ==="
bash lab6/rs/failover.sh 2>&1 | tee lab6/results/failover.txt

echo ""
echo "=== Шаг 6: Проверка Read Preference ==="
bash lab6/rs/read_preference_test.sh 2>&1 | tee lab6/results/read_preference.txt

echo ""
echo "========================================"
echo "  Результаты сохранены в lab6/results/"
echo "========================================"
