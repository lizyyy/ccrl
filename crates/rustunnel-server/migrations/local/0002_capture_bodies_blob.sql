-- Migrate body columns from TEXT to BLOB so binary content is stored
-- without loss.  Existing rows with NULL bodies survive unchanged.

CREATE TABLE captured_requests_new (
    id             TEXT PRIMARY KEY,
    tunnel_id      TEXT NOT NULL,
    conn_id        TEXT NOT NULL,
    method         TEXT NOT NULL,
    path           TEXT NOT NULL,
    status         INTEGER NOT NULL,
    request_bytes  INTEGER NOT NULL DEFAULT 0,
    response_bytes INTEGER NOT NULL DEFAULT 0,
    duration_ms    INTEGER NOT NULL DEFAULT 0,
    captured_at    TEXT NOT NULL,
    request_body   BLOB,
    response_body  BLOB
);

INSERT INTO captured_requests_new
    SELECT id, tunnel_id, conn_id, method, path, status,
           request_bytes, response_bytes, duration_ms, captured_at,
           request_body, response_body
    FROM   captured_requests;

DROP TABLE captured_requests;

ALTER TABLE captured_requests_new RENAME TO captured_requests;

CREATE INDEX IF NOT EXISTS idx_captured_tunnel
    ON captured_requests (tunnel_id, captured_at DESC);
