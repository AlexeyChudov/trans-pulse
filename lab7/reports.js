const routeStops = [
    {$unwind: "$stops"},
    {$lookup: {
        from: "stop_points",
        localField: "stops.stop_id",
        foreignField: "_id",
        as: "stop"
    }},
    {$unwind: {path: "$stop", preserveNullAndEmptyArrays: true}},
    {$sort: {_id: 1, "stops.seq": 1}},
    {$project: {
        _id: 0,
        route_id: "$_id",
        seq: "$stops.seq",
        stop_id: "$stops.stop_id",
        stop_name: {$ifNull: ["$stop.name", null]}
    }}
];

const incidentSummary = [
    {$facet: {
        by_status: [
            {$group: {_id: "$status", incidents: {$sum: 1}}},
            {$sort: {_id: 1}}
        ],
        by_route: [
            {$group: {_id: "$route_id", incidents: {$sum: 1}}},
            {$sort: {incidents: -1, _id: 1}},
            {$limit: 10}
        ],
        top_tags: [
            {$unwind: "$tags"},
            {$group: {_id: "$tags", incidents: {$sum: 1}}},
            {$sort: {incidents: -1, _id: 1}},
            {$limit: 5}
        ]
    }}
];

const dailyTelemetry = [
    {$group: {
        _id: {day: {$dateTrunc: {date: "$hour", unit: "day", timezone: "UTC"}}, vehicle_id: "$vehicle_id"},
        points: {$sum: "$count"}
    }},
    {$group: {
        _id: "$_id.day",
        vehicles: {$sum: 1},
        points: {$sum: "$points"}
    }},
    {$sort: {_id: 1}},
    {$project: {_id: 0, day: "$_id", vehicles: 1, points: 1}}
];

function printReport(title, collection, pipeline) {
    print(title);
    collection.aggregate(pipeline).forEach(row => print(EJSON.stringify(row)));
}

printReport("Остановки маршрутов — $lookup + $unwind", db.route_profiles, routeStops);
printReport("Сводка по инцидентам — $facet", db.incident_cases, incidentSummary);
printReport("GPS-точки и активные автобусы по дням UTC", db.telemetry_buckets, dailyTelemetry);
