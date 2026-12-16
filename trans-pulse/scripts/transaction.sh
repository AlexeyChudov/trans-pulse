#!/usr/bin/env bash
source "$(dirname "$0")/common.sh"
# A failed multi-step transaction is rolled back; a successful one is committed.
pg <<'SQL'
BEGIN;
INSERT INTO routes(number,name) VALUES ('RGR-TX-'||txid_current(),'Transaction demo') RETURNING id \gset
INSERT INTO stops(name,latitude,longitude) VALUES ('Transaction stop',55,82) RETURNING id \gset stop_
INSERT INTO route_stops(route_id,stop_id,sequence_no) VALUES (:id,:stop_id,1);
SAVEPOINT before_invalid;
\set ON_ERROR_STOP off
INSERT INTO route_stops(route_id,stop_id,sequence_no) VALUES (:id,:stop_id,1);
\set ON_ERROR_STOP on
ROLLBACK TO before_invalid;
SELECT count(*) AS links_after_savepoint FROM route_stops WHERE route_id=:id;
ROLLBACK;
SELECT count(*) AS route_after_rollback FROM routes WHERE id=:id;
BEGIN;
INSERT INTO routes(number,name) VALUES ('RGR-TX-'||txid_current(),'Committed demo') RETURNING id \gset
INSERT INTO stops(name,latitude,longitude) VALUES ('Committed stop',55,82) RETURNING id \gset stop_
INSERT INTO route_stops(route_id,stop_id,sequence_no) VALUES (:id,:stop_id,1);
COMMIT;
SELECT count(*) AS links_after_commit FROM route_stops WHERE route_id=:id;
SQL
