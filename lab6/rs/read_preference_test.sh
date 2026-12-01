#!/usr/bin/env bash
# Тест read preference при недоступности primary.
# Демонстрирует разницу между primary и secondaryPreferred.
set -e

container_for_member() {
  case "$1" in
    mongo1:*) echo "tp_mongo1" ;;
    mongo2:*) echo "tp_mongo2" ;;
    mongo3:*) echo "tp_mongo3" ;;
    *) echo "" ;;
  esac
}

PRIMARY_NAME=$(docker exec tp_mongo1 mongosh --quiet --eval '
  var p = rs.status().members.find(m => m.stateStr === "PRIMARY");
  if (p) print(p.name);
' 2>/dev/null || docker exec tp_mongo2 mongosh --quiet --eval '
  var p = rs.status().members.find(m => m.stateStr === "PRIMARY");
  if (p) print(p.name);
')
PRIMARY_C=$(container_for_member "$PRIMARY_NAME")

SECONDARY_NAME=$(docker exec "$PRIMARY_C" mongosh --quiet --eval '
  var s = rs.status().members.find(m => m.stateStr === "SECONDARY");
  if (s) print(s.name);
')
SECONDARY_C=$(container_for_member "$SECONDARY_NAME")

echo "=== Тест Read Preference ==="
echo "Текущий primary: $PRIMARY_NAME ($PRIMARY_C), secondary: $SECONDARY_NAME ($SECONDARY_C)"

echo ""
echo "--- 1. Чтение с readPreference=primary (readConcern=majority) ---"
docker exec "$PRIMARY_C" mongosh --quiet --eval '
  db = db.getSiblingDB("trans_pulse");
  db.getMongo().setReadPref("primary");
  var count = db.incident_cases.countDocuments({}, { readConcern: { level: "majority" } });
  print("primary + majority: документов:", count);
'

echo ""
echo "--- 2. Чтение с readPreference=secondaryPreferred (readConcern=majority) ---"
docker exec "$SECONDARY_C" mongosh --quiet --eval '
  db = db.getSiblingDB("trans_pulse");
  db.getMongo().setReadPref("secondaryPreferred");
  var count = db.incident_cases.countDocuments({}, { readConcern: { level: "majority" } });
  print("secondaryPreferred + majority: документов:", count);
'

echo ""
echo "--- 3. Временно останавливаем primary ($PRIMARY_C) ---"
docker stop "$PRIMARY_C" >/dev/null
sleep 2

echo ""
echo "--- 4. Чтение с secondaryPreferred (работает даже при потере primary!) ---"
docker exec "$SECONDARY_C" mongosh --quiet --eval '
  db = db.getSiblingDB("trans_pulse");
  db.getMongo().setReadPref("secondaryPreferred");
  var count = db.incident_cases.countDocuments({});
  print("secondaryPreferred без primary: прочитано документов:", count);
'

echo ""
echo "--- 5. Возвращаем $PRIMARY_C ---"
docker start "$PRIMARY_C" >/dev/null
for i in $(seq 1 30); do
  HAS_PRIMARY=$(docker exec "$SECONDARY_C" mongosh --quiet --eval '
    try {
      var s = rs.status();
      var ok = s.members.every(m => m.health === 1) && s.members.some(m => m.stateStr === "PRIMARY");
      print(ok ? "YES" : "NO");
    } catch (e) { print("NO"); }
  ' 2>/dev/null || echo "NO")
  if [ "$HAS_PRIMARY" = "YES" ]; then
    break
  fi
  sleep 1
done

echo ""
echo "=== Тест Read Preference завершён ==="
