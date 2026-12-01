#!/usr/bin/env bash
# Демонстрация отказа текущего primary и выбора нового primary.
set -e

container_for_member() {
  case "$1" in
    mongo1:*) echo "tp_mongo1" ;;
    mongo2:*) echo "tp_mongo2" ;;
    mongo3:*) echo "tp_mongo3" ;;
    *) echo "" ;;
  esac
}

find_running_container() {
  for c in tp_mongo1 tp_mongo2 tp_mongo3; do
    if docker exec "$c" mongosh --quiet --eval 'db.adminCommand({ping:1}).ok' 2>/dev/null | grep -q 1; then
      echo "$c"
      return 0
    fi
  done
  return 1
}

QUERY_NODE=$(find_running_container)

echo "=== 1. Текущий статус Replica Set ==="
docker exec "$QUERY_NODE" mongosh --quiet --eval '
  rs.status().members.forEach(m => print(m.name, "→", m.stateStr))
'

OLD_PRIMARY=$(docker exec "$QUERY_NODE" mongosh --quiet --eval '
  var p = rs.status().members.find(m => m.stateStr === "PRIMARY");
  if (p) print(p.name);
')
OLD_CONTAINER=$(container_for_member "$OLD_PRIMARY")
if [ -z "$OLD_CONTAINER" ]; then
  echo "Не найден текущий PRIMARY!"
  exit 1
fi

# Выбираем один из оставшихся узлов для опроса статуса
SURVIVOR=""
for c in tp_mongo1 tp_mongo2 tp_mongo3; do
  if [ "$c" != "$OLD_CONTAINER" ]; then
    SURVIVOR="$c"
    break
  fi
done

echo ""
echo "=== 2. Останавливаем текущий primary ($OLD_PRIMARY / $OLD_CONTAINER) ==="
docker stop "$OLD_CONTAINER" >/dev/null
echo "$OLD_CONTAINER остановлен."

echo ""
echo "=== 3. Ждём выбора нового primary (до 30 секунд)... ==="
NEW_PRIMARY=""
for i in $(seq 1 30); do
  NEW_PRIMARY=$(docker exec "$SURVIVOR" mongosh --quiet --eval '
    try {
      var p = rs.status().members.find(m => m.stateStr === "PRIMARY");
      if (p) print(p.name);
    } catch (e) {}
  ' 2>/dev/null || true)
  if [ -n "$NEW_PRIMARY" ] && [ "$NEW_PRIMARY" != "$OLD_PRIMARY" ]; then
    echo "Новый primary выбран за ${i}с: $NEW_PRIMARY"
    break
  fi
  sleep 1
done

NEW_CONTAINER=$(container_for_member "$NEW_PRIMARY")
if [ -z "$NEW_CONTAINER" ]; then
  echo "Новый primary не выбран!"
  docker start "$OLD_CONTAINER" >/dev/null || true
  exit 1
fi

echo ""
echo "=== 4. Статус Replica Set после отказа ==="
docker exec "$NEW_CONTAINER" mongosh --quiet --eval '
  rs.status().members.forEach(m => print(m.name, "→", m.stateStr))
'

echo ""
echo "=== 5. Проверяем запись на новом primary ($NEW_CONTAINER) ==="
docker exec "$NEW_CONTAINER" mongosh --quiet --eval '
  db = db.getSiblingDB("trans_pulse");
  db.failover_test.insertOne({ test: "after_failover", ts: new Date() }, { writeConcern: { w: "majority" } });
  print("Запись с writeConcern: majority успешна на новом primary!");
  print("Документ:", JSON.stringify(db.failover_test.findOne({ test: "after_failover" })));
  db.failover_test.drop();
'

echo ""
echo "=== 6. Возвращаем остановленный узел ($OLD_CONTAINER) ==="
docker start "$OLD_CONTAINER" >/dev/null
echo "$OLD_CONTAINER запущен. Ждём возвращения в строй (до 30 сек)..."
for i in $(seq 1 30); do
  ALL_OK=$(docker exec "$NEW_CONTAINER" mongosh --quiet --eval '
    try {
      var ok = rs.status().members.every(m => m.health === 1 && (m.stateStr === "PRIMARY" || m.stateStr === "SECONDARY"));
      print(ok ? "YES" : "NO");
    } catch (e) { print("NO"); }
  ' 2>/dev/null || echo "NO")
  if [ "$ALL_OK" = "YES" ]; then
    echo "Все 3 узла в строю (через ${i}с)."
    break
  fi
  sleep 1
done

echo ""
echo "=== 7. Финальный статус Replica Set ==="
docker exec "$NEW_CONTAINER" mongosh --quiet --eval '
  rs.status().members.forEach(m => print(m.name, "→", m.stateStr))
'

echo ""
echo "=== Демонстрация отказоустойчивости завершена ==="
