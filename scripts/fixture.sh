#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
# Idempotent small demo fixture; existing data is not truncated.
pg <<'SQL'
INSERT INTO routes(number,name) VALUES ('RGR-1','Demo north'),('RGR-2','Demo south') ON CONFLICT(number) DO NOTHING;
INSERT INTO stops(name,latitude,longitude) SELECT 'RGR stop '||n,55.03+n*0.0001,82.92+n*0.0001 FROM generate_series(1,4)n WHERE NOT EXISTS(SELECT 1 FROM stops WHERE name='RGR stop '||n);
INSERT INTO route_stops(route_id,stop_id,sequence_no) SELECT r.id,s.id, row_number() over(partition by r.id order by s.id) FROM routes r CROSS JOIN stops s WHERE r.number IN ('RGR-1','RGR-2') AND s.name LIKE 'RGR stop %' ON CONFLICT DO NOTHING;
INSERT INTO vehicles(fleet_number,model,status) SELECT 'RGR-'||n,'Virtual','IN_SERVICE' FROM generate_series(1,4)n ON CONFLICT(fleet_number) DO NOTHING;
INSERT INTO trips(route_id,vehicle_id,planned_start,planned_end,actual_start,status) SELECT r.id,v.id,now()-interval '10 minutes',now()+interval '20 minutes',now(),'IN_PROGRESS' FROM vehicles v JOIN routes r ON r.number=CASE WHEN v.fleet_number IN ('RGR-1','RGR-2') THEN 'RGR-1' ELSE 'RGR-2' END WHERE v.fleet_number IN ('RGR-1','RGR-2','RGR-3','RGR-4') AND NOT EXISTS(SELECT 1 FROM trips t WHERE t.vehicle_id=v.id AND t.status='IN_PROGRESS');
SQL
