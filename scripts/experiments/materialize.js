// Запускать в базе проекта с существующей incident_cases. Один процесс обновления на базу.
assert.equal(db.getCollectionInfos({name: "incident_cases", type: "collection"}).length, 1);

const report = "daily_route_incidents";
const staging = report + "_tmp_" + new ObjectId().toHexString();
const rebuiltAt = new Date();
db.createCollection(staging);

try {
    db.incident_cases.aggregate([
        {$group: {
            _id: {
                day: {$dateTrunc: {date: "$created_at", unit: "day", timezone: "UTC"}},
                route_id: "$route_id"
            },
            total: {$sum: 1},
            open: {$sum: {$cond: [{$eq: ["$status", "OPEN"]}, 1, 0]}},
            closed: {$sum: {$cond: [{$eq: ["$status", "CLOSED"]}, 1, 0]}}
        }},
        {$set: {rebuilt_at: rebuiltAt}},
        {$merge: {into: staging, on: "_id", whenMatched: "replace", whenNotMatched: "insert"}}
    ]).toArray();

    db.getSiblingDB("admin").runCommand({
        renameCollection: db.getName() + "." + staging,
        to: db.getName() + "." + report,
        dropTarget: true
    });
} catch (error) {
    db.getCollection(staging).drop();
    throw error;
}

print("Материализованный отчёт daily_route_incidents — $merge");
db.getCollection(report).find().sort({"_id.day": 1, "_id.route_id": 1}).forEach(row => print(EJSON.stringify(row)));
