CREATE TABLE missions (
  id          TEXT PRIMARY KEY,
  slug        TEXT NOT NULL UNIQUE,
  repo        TEXT NOT NULL,
  base        TEXT NOT NULL,
  title       TEXT NOT NULL,
  why         TEXT NOT NULL,
  done_when   TEXT NOT NULL,
  context     TEXT NOT NULL,
  extra       TEXT NOT NULL,
  deadline    TEXT NOT NULL,
  budget      TEXT NOT NULL,
  pace        TEXT NOT NULL CHECK (pace IN ('use the time', 'finish fast')),
  bosses      TEXT NOT NULL,
  lives_start INTEGER NOT NULL CHECK (lives_start BETWEEN 0 AND 9),
  lives_left  INTEGER NOT NULL CHECK (lives_left BETWEEN 0 AND lives_start),
  state       TEXT NOT NULL CHECK (state IN ('queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck')),
  state_data  TEXT NOT NULL,
  version     INTEGER NOT NULL CHECK (version >= 1),
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;

CREATE TABLE open_runs (
  mission_id  TEXT PRIMARY KEY REFERENCES missions (id),
  run_id      TEXT NOT NULL UNIQUE,
  session_id  TEXT NOT NULL,
  kind        TEXT NOT NULL CHECK (kind IN ('play', 'checkpoint')),
  started_at  TEXT NOT NULL
) STRICT;

CREATE TABLE finished_runs (
  run_id      TEXT PRIMARY KEY,
  mission_id  TEXT NOT NULL REFERENCES missions (id),
  session_id  TEXT NOT NULL,
  kind        TEXT NOT NULL CHECK (kind IN ('play', 'checkpoint')),
  started_at  TEXT NOT NULL,
  ended_at    TEXT NOT NULL,
  exit        TEXT NOT NULL CHECK (exit IN ('finished', 'crashed', 'budget_spent', 'stopped')),
  cost        TEXT NOT NULL
) STRICT;

CREATE TABLE bug_reports (
  id          TEXT PRIMARY KEY,
  mission_id  TEXT NOT NULL REFERENCES missions (id),
  run_id      TEXT NOT NULL,
  body        TEXT NOT NULL,
  at          TEXT NOT NULL
) STRICT;

CREATE UNIQUE INDEX bug_reports_one_per_run ON bug_reports (run_id);

CREATE TABLE events (
  id          TEXT PRIMARY KEY,
  mission_id  TEXT NOT NULL REFERENCES missions (id),
  at          TEXT NOT NULL,
  from_state  TEXT NOT NULL CHECK (from_state IN ('new', 'queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck')),
  to_state    TEXT NOT NULL CHECK (to_state IN ('queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck'))
) STRICT;

CREATE INDEX events_by_mission ON events (mission_id, id);
CREATE INDEX missions_by_state ON missions (state);
