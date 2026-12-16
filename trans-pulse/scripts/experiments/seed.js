// Скрипт предназначен для отдельного Compose-стенда ЛР7.
assert.equal(db.getName(), "trans_pulse_lab7");
assert.equal(db.hello().msg, "isdbgrid");

const admin = db.getSiblingDB("admin");
const shards = admin.runCommand({listShards: 1}).shards;
for (const [name, host] of [["shardA", "shard-a"], ["shardB", "shard-b"]]) {
    if (!shards.some(shard => shard._id === name)) {
        admin.runCommand({addShard: name + "/" + host + ":27017"});
    }
}

// Перезапуск демонстрации заменяет только её тестовые данные.
db.dropDatabase();
admin.runCommand({enableSharding: db.getName(), primaryShard: "shardA"});

const telemetry = db.telemetry_buckets;
const namespace = telemetry.getFullName();
const shardKey = {vehicle_id: 1, hour: 1};
telemetry.createIndex(shardKey, {unique: true});
telemetry.createIndex({hour: 1});
admin.runCommand({shardCollection: namespace, key: shardKey, unique: true});
sh.disableBalancing(namespace);

// Половина парка на каждом шарде. Разделяем пустую коллекцию до загрузки.
const boundary = {vehicle_id: NumberLong("101"), hour: new MinKey()};
admin.runCommand({split: namespace, middle: boundary});
admin.runCommand({moveChunk: namespace, find: boundary, to: "shardB"});

const start = ISODate("2026-10-01T00:00:00Z");
for (let hourIndex = 0; hourIndex < 150; hourIndex++) {
    const hour = new Date(start.getTime() + hourIndex * 3600000);
    const buckets = [];
    for (let vehicleId = 1; vehicleId <= 200; vehicleId++) {
        const points = [0, 5, 10].map((offset, index) => ({
            ts: new Date(hour.getTime() + offset * 1000),
            lat: 55.0 + vehicleId / 10000,
            lon: 82.9,
            speed: (vehicleId + hourIndex + index * 7) % 70
        }));
        buckets.push({
            vehicle_id: NumberLong(String(vehicleId)),
            hour,
            points,
            count: NumberInt(points.length),
            schema_version: NumberInt(1)
        });
    }
    telemetry.insertMany(buckets);
}

const stops = [
    ["Вокзал", [1]],
    ["Площадь", [1, 2]],
    ["Парк", [1, 2]],
    ["Депо", [2]]
];
db.stop_points.insertMany(stops.map(([name, routeIds], index) => ({
    _id: NumberLong(String(index + 1)),
    name,
    route_ids: routeIds.map(id => NumberLong(String(id))),
    location: {type: "Point", coordinates: [82.9 + index / 100, 55.0]},
    updated_at: start,
    schema_version: NumberInt(1)
})));

db.route_profiles.insertMany([[1, 2, 3], [4, 3, 2]].map((stopIds, index) => ({
    _id: NumberLong(String(index + 1)),
    stops: stopIds.map((id, seq) => ({stop_id: NumberLong(String(id)), seq: NumberInt(seq + 1)})),
    updated_at: start,
    schema_version: NumberInt(1)
})));

const cases = [
    [1, "OPEN", ["delay", "traffic"], 0],
    [1, "CLOSED", ["delay"], 1],
    [1, "CLOSED", ["breakdown"], 24],
    [2, "OPEN", ["delay"], 0],
    [2, "CLOSED", ["traffic"], 25],
    [2, "OPEN", ["weather", "traffic"], 26]
];
db.incident_cases.insertMany(cases.map(([routeId, status, tags, offset], index) => {
    const createdAt = new Date(start.getTime() + offset * 3600000);
    const closedAt = new Date(createdAt.getTime() + 1800000);
    return {
        _id: NumberLong(String(index + 1)),
        route_id: NumberLong(String(routeId)),
        vehicle_id: NumberLong(String(index + 1)),
        trip_id: NumberLong(String(index + 1)),
        title: "Тестовый инцидент " + (index + 1),
        status,
        tags,
        comments: [],
        created_by: NumberLong("1"),
        created_at: createdAt,
        updated_at: status === "CLOSED" ? closedAt : createdAt,
        ...(status === "CLOSED" ? {closed_at: closedAt, closed_by: NumberLong("1")} : {}),
        schema_version: NumberInt(1)
    };
}));

print("telemetry_buckets: " + telemetry.countDocuments({}));
