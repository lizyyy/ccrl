-- Add email column for idempotency unique constraint
ALTER TABLE v1_task_result ADD COLUMN email TEXT;

-- Backfill email from existing payload JSONB
UPDATE v1_task_result SET email = payload->'input'->>'to_email' WHERE email IS NULL;

-- Unique constraint for bulk tasks only (job_id IS NOT NULL).
-- Prevents duplicate results when a message is redelivered after the worker
-- already stored the result but crashed before ack-ing.
CREATE UNIQUE INDEX uq_v1_task_result_job_email
    ON v1_task_result (job_id, email)
    WHERE job_id IS NOT NULL;
