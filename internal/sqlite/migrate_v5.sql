CREATE TABLE missions_v5 (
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
  state       TEXT NOT NULL CHECK (state IN ('queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck', 'resting', 'closed')),
  state_data  TEXT NOT NULL,
  version     INTEGER NOT NULL CHECK (version >= 1),
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;
INSERT INTO missions_v5 (id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses, lives_start, lives_left, state, state_data, version, created_at, updated_at)
  SELECT id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses, lives_start, lives_left, state, state_data, version, created_at, updated_at FROM missions;
DROP TABLE missions;
ALTER TABLE missions_v5 RENAME TO missions;
CREATE INDEX missions_by_state ON missions (state);
CREATE INDEX missions_by_update ON missions (updated_at, id);
CREATE TABLE events_v5 (
  id          TEXT PRIMARY KEY,
  mission_id  TEXT NOT NULL REFERENCES missions (id),
  at          TEXT NOT NULL,
  from_state  TEXT NOT NULL CHECK (from_state IN ('new', 'queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck', 'resting', 'closed')),
  to_state    TEXT NOT NULL CHECK (to_state IN ('queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck', 'resting', 'closed')),
  lives_left  INTEGER CHECK (lives_left IS NULL OR lives_left BETWEEN 0 AND 9),
  state_data  TEXT NOT NULL DEFAULT '{}',
  cause       TEXT NOT NULL DEFAULT 'unknown' CHECK (cause IN ('unknown', 'queued', 'slot_open', 'slots_full', 'player_active', 'player_exited', 'player_lost', 'ci_pending', 'ci_red', 'ci_green', 'checkpoint_active', 'checkpoint_passed', 'checkpoint_failed', 'checkpoint_lost', 'resume_asked', 'done_asked', 'close_asked', 'rest_over', 'still_resting')),
  cause_data  TEXT NOT NULL DEFAULT '{}'
) STRICT;
INSERT INTO events_v5 (id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data)
  SELECT id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data FROM events;
DROP TABLE events;
ALTER TABLE events_v5 RENAME TO events;
CREATE INDEX events_by_mission ON events (mission_id, id);
CREATE INDEX events_by_time ON events (at, id);
CREATE TABLE account_rests (
  account     TEXT PRIMARY KEY,
  until       TEXT NOT NULL
) STRICT;
