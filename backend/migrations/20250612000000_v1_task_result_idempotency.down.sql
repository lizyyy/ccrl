DROP INDEX IF EXISTS uq_v1_task_result_job_email;
ALTER TABLE v1_task_result DROP COLUMN IF EXISTS email;
