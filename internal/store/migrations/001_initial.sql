CREATE TABLE IF NOT EXISTS workflows (
 id UUID PRIMARY KEY,
 goal TEXT NOT NULL,
 status TEXT NOT NULL CHECK (status IN ('pending','running','completed','failed','cancelled')),
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 started_at TIMESTAMPTZ,
 completed_at TIMESTAMPTZ,
 error TEXT NOT NULL DEFAULT ''
);
ALTER TABLE workflows ADD COLUMN IF NOT EXISTS error TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS steps (
 id UUID PRIMARY KEY,
 workflow_id UUID NOT NULL REFERENCES workflows(id) ON DELETE CASCADE,
 step_order INTEGER NOT NULL CHECK (step_order > 0),
 action TEXT NOT NULL,
 input JSONB NOT NULL,
 status TEXT NOT NULL DEFAULT 'pending',
 retry_count INTEGER NOT NULL DEFAULT 0,
 max_retries INTEGER NOT NULL DEFAULT 3,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 output JSONB,
 error TEXT NOT NULL DEFAULT '',
 UNIQUE (workflow_id, step_order)
);
ALTER TABLE steps ADD COLUMN IF NOT EXISTS output JSONB;
ALTER TABLE steps ADD COLUMN IF NOT EXISTS error TEXT NOT NULL DEFAULT '';
CREATE TABLE IF NOT EXISTS step_executions (
 id UUID PRIMARY KEY,
 step_id UUID NOT NULL REFERENCES steps(id) ON DELETE CASCADE,
 status TEXT NOT NULL,
 started_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 completed_at TIMESTAMPTZ,
 error TEXT NOT NULL DEFAULT '',
 duration_ms BIGINT,
 output JSONB
);
ALTER TABLE step_executions ADD COLUMN IF NOT EXISTS output JSONB;
CREATE INDEX IF NOT EXISTS idx_steps_workflow ON steps(workflow_id, step_order);
CREATE INDEX IF NOT EXISTS idx_attempts_step ON step_executions(step_id, started_at);
