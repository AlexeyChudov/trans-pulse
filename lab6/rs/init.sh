#!/usr/bin/env bash
# Инициализация Replica Set rs0 (три узла).
# Запускать ПОСЛЕ docker compose -f lab6/docker-compose.rs.yml up -d
set -e

echo "=== Инициализация Replica Set rs0 ==="

# Ждём, пока mongod на mongo1 начнёт отвечать
for i in $(seq 1 30); do
  if docker exec tp_mongo1 mongosh --quiet --eval 'db.adminCommand({ping: 1}).ok' 2>/dev/null | grep -q 1; then
    break
  fi
  sleep 1
done

ALREADY_INIT=$(docker exec tp_mongo1 mongosh --quiet --eval 'try { rs.status().ok } catch (e) { 0 }' 2>/dev/null || echo 0)
if [ "$ALREADY_INIT" = "1" ]; then
  echo "Replica Set rs0 уже инициализирован."
else
  docker exec tp_mongo1 mongosh --quiet --eval '
  rs.initiate({
    _id: "rs0",
    members: [
      { _id: 0, host: "mongo1:27017" },
      { _id: 1, host: "mongo2:27017" },
      { _id: 2, host: "mongo3:27017" }
    ]
  })
  '
fi

echo "Ждём выбора primary (до 30 секунд)..."
for i in $(seq 1 30); do
  PRIMARY=$(docker exec tp_mongo1 mongosh --quiet --eval '
    try {
      var p = rs.status().members.find(m => m.stateStr === "PRIMARY");
      if (p) print(p.name);
    } catch (e) {}
  ' 2>/dev/null || true)
  if [ -n "$PRIMARY" ]; then
    echo "Primary выбран: $PRIMARY"
    break
  fi
  sleep 1
done

echo ""
echo "=== Статус Replica Set ==="
docker exec tp_mongo1 mongosh --quiet --eval 'rs.status().members.forEach(m => print(m.name, "→", m.stateStr))'
