-- name: CountPings :one
SELECT count(*)::bigint FROM ping_log;
