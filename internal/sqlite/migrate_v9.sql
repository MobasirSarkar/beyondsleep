CREATE TABLE missions_v9 (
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
INSERT INTO missions_v9 (id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses, after_missions, state, state_data, version, created_at, updated_at)
  SELECT id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses, after_missions, state, state_data, version, created_at, updated_at FROM missions;
DROP TABLE missions;
ALTER TABLE missions_v9 RENAME TO missions;
CREATE INDEX missions_by_state ON missions (state);
CREATE INDEX missions_by_update ON missions (updated_at, id);
CREATE TABLE events_v9 (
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
INSERT INTO events_v9 (id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data)
  SELECT id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data FROM events;
DROP TABLE events;
ALTER TABLE events_v9 RENAME TO events;
CREATE INDEX events_by_mission ON events (mission_id, id);
CREATE INDEX events_by_time ON events (at, id);
