ALTER TABLE missions ADD COLUMN after_missions TEXT NOT NULL DEFAULT '[]';
CREATE TABLE events_v7 (
  id          TEXT PRIMARY KEY,
  mission_id  TEXT NOT NULL REFERENCES missions (id),
  at          TEXT NOT NULL,
  from_state  TEXT NOT NULL CHECK (from_state IN ('new', 'queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck', 'resting', 'closed')),
  to_state    TEXT NOT NULL CHECK (to_state IN ('queued', 'playing', 'waiting_ci', 'checkpoint', 'won', 'failed', 'stuck', 'resting', 'closed')),
  lives_left  INTEGER CHECK (lives_left IS NULL OR lives_left BETWEEN 0 AND 9),
  state_data  TEXT NOT NULL DEFAULT '{}',
  cause       TEXT NOT NULL DEFAULT 'unknown' CHECK (cause IN ('unknown', 'queued', 'slot_open', 'slots_full', 'player_active', 'player_exited', 'player_lost', 'ci_pending', 'ci_red', 'ci_green', 'checkpoint_active', 'checkpoint_passed', 'checkpoint_failed', 'checkpoint_lost', 'resume_asked', 'done_asked', 'close_asked', 'rest_over', 'still_resting', 'parent_open', 'parent_merged')),
  cause_data  TEXT NOT NULL DEFAULT '{}'
) STRICT;
INSERT INTO events_v7 (id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data)
  SELECT id, mission_id, at, from_state, to_state, lives_left, state_data, cause, cause_data FROM events;
DROP TABLE events;
ALTER TABLE events_v7 RENAME TO events;
CREATE INDEX events_by_mission ON events (mission_id, id);
CREATE INDEX events_by_time ON events (at, id);
