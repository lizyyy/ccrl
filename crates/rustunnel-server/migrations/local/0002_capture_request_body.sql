-- Make captured request bodies binary-safe.
--
-- The body is stored in the existing `request_body` TEXT column, but its bytes
-- are encoded so arbitrary (non-UTF-8) uploads survive the TEXT round-trip:
--   request_body_encoding = NULL   -> legacy row (pre-0002): `request_body` is
--                                     raw text exactly as it was stored before.
--   request_body_encoding = 'utf8' -> `request_body` holds the body verbatim
--                                     (the body was valid UTF-8 with no NUL).
--   request_body_encoding = 'hex'  -> `request_body` holds the lowercase-hex
--                                     encoding of the raw bytes (binary body).
--
-- `request_body_truncated` = 1 means only a prefix of the body was captured
-- (the original was larger than the capture cap); the full original size is
-- already available in the `request_bytes` column.

ALTER TABLE captured_requests ADD COLUMN request_body_encoding TEXT;
ALTER TABLE captured_requests ADD COLUMN request_body_truncated INTEGER NOT NULL DEFAULT 0;
