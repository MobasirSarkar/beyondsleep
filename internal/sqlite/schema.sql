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
  after_missions TEXT NOT NULL DEFAULT '[]',
  state       TEXT NOT NULL CHECK (state IN ('queued', 'playing', 'waiting', 'waiting_ci', 'won', 'stuck', 'resting', 'closed')),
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
  started_at  TEXT NOT NULL,
  slot        INTEGER CHECK (slot IS NULL OR slot BETWEEN 1 AND 64)
) STRICT;

CREATE TABLE finished_runs (
  run_id      TEXT PRIMARY KEY,
  mission_id  TEXT NOT NULL REFERENCES missions (id),
  session_id  TEXT NOT NULL,
  kind        TEXT NOT NULL CHECK (kind IN ('play', 'checkpoint')),
  started_at  TEXT NOT NULL,
  ended_at    TEXT NOT NULL,
  exit        TEXT NOT NULL CHECK (exit IN ('finished', 'crashed', 'budget_spent', 'stopped')),
  cost        TEXT NOT NULL,
  slot        INTEGER CHECK (slot IS NULL OR slot BETWEEN 1 AND 64)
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
  from_state  TEXT NOT NULL CHECK (from_state IN ('new', 'queued', 'playing', 'waiting', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck', 'resting', 'closed')),
  to_state    TEXT NOT NULL CHECK (to_state IN ('queued', 'playing', 'waiting', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck', 'resting', 'closed')),
  lives_left  INTEGER CHECK (lives_left IS NULL OR lives_left BETWEEN 0 AND 9),
  state_data  TEXT NOT NULL DEFAULT '{}',
  cause       TEXT NOT NULL DEFAULT 'unknown' CHECK (cause IN ('unknown', 'queued', 'slot_open', 'slots_full', 'player_active', 'player_waiting', 'player_exited', 'player_lost', 'ci_pending', 'ci_red', 'ci_green', 'checkpoint_active', 'checkpoint_passed', 'checkpoint_failed', 'checkpoint_lost', 'resume_asked', 'done_asked', 'close_asked', 'rest_over', 'still_resting', 'parent_open', 'parent_merged')),
  cause_data  TEXT NOT NULL DEFAULT '{}'
) STRICT;

CREATE INDEX events_by_mission ON events (mission_id, id);
CREATE INDEX missions_by_state ON missions (state);
CREATE INDEX missions_by_update ON missions (updated_at, id);
CREATE INDEX events_by_time ON events (at, id);
CREATE INDEX finished_runs_by_end ON finished_runs (ended_at, run_id);
CREATE INDEX bug_reports_by_time ON bug_reports (at, id);

CREATE TABLE account_rests (
  account     TEXT PRIMARY KEY,
  until       TEXT NOT NULL
) STRICT;

CREATE TABLE branch_moves (
  id          TEXT PRIMARY KEY,
  repo        TEXT NOT NULL,
  branch      TEXT NOT NULL,
  at          TEXT NOT NULL,
  cause       TEXT NOT NULL CHECK (cause IN ('found', 'push', 'merge')),
  from_commit TEXT NOT NULL CHECK ((cause = 'found') = (from_commit = '')),
  to_commit   TEXT NOT NULL CHECK (length(to_commit) = 40 AND to_commit <> from_commit),
  pr          INTEGER NOT NULL CHECK ((cause = 'merge') = (pr > 0))
) STRICT;
CREATE INDEX branch_moves_by_branch ON branch_moves (repo, branch, id);
