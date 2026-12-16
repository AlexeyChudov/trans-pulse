const telemetry = db.telemetry_buckets;
const config = db.getSiblingDB("config");
const entry = config.collections.findOne({_id: telemetry.getFullName()});

print("Версия MongoDB: " + db.version());
print("Shard key: " + EJSON.stringify(entry.key));
print("Диапазоны чанков:");
config.chunks.find({uuid: entry.uuid}, {_id: 0, shard: 1, min: 1, max: 1})
    .sort({min: 1}).forEach(chunk => print(EJSON.stringify(chunk)));

print("Документы по шардам:");
telemetry.aggregate([
    {$collStats: {storageStats: {}}},
    {$project: {_id: 0, shard: 1, documents: "$storageStats.count"}},
    {$sort: {shard: 1}}
]).forEach(row => print(EJSON.stringify(row)));

function showExplain(label, filter) {
    const explain = telemetry.find(filter).explain("executionStats");
    const plan = explain.queryPlanner.winningPlan;
    const stats = explain.executionStats;
    print(EJSON.stringify({
        query: label,
        filter,
        stage: plan.stage,
        shards: plan.shards.map(shard => shard.shardName).sort(),
        returned: stats.nReturned,
        keys_examined: stats.totalKeysExamined,
        documents_examined: stats.totalDocsExamined
    }));
}

const hour = ISODate("2026-10-02T12:00:00Z");
showExplain("targeted", {vehicle_id: NumberLong("42"), hour});
showExplain("scatter-gather", {hour});
