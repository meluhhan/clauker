-- The two tables as Wohlig One creates them (its backend/src/schema.sql). Kept here
-- only so the tests can run against a scratch database; Wohlig One owns the real ones.
CREATE TABLE IF NOT EXISTS claude_usage_daily (
  work_email TEXT NOT NULL,
  day        DATE NOT NULL,
  requests   BIGINT NOT NULL DEFAULT 0,
  cost_usd   NUMERIC(12,4) NOT NULL DEFAULT 0,
  totals     JSONB NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (work_email, day)
);
CREATE INDEX IF NOT EXISTS claude_usage_daily_day ON claude_usage_daily (day);
CREATE TABLE IF NOT EXISTS claude_usage_people (
  work_email  TEXT PRIMARY KEY,
  seat        TEXT,
  fit         TEXT,
  active_days INTEGER NOT NULL DEFAULT 0,
  last_active DATE,
  surfaces    JSONB NOT NULL DEFAULT '[]',
  key_kinds   JSONB NOT NULL DEFAULT '[]',
  tips        JSONB NOT NULL DEFAULT '[]',
  work        JSONB,
  updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);
