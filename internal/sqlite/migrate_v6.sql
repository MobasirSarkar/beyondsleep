CREATE TABLE missions_v6 (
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
  state       TEXT NOT NULL CHECK (state IN ('queued', 'playing', 'waiting_ci', 'won', 'stuck', 'resting', 'closed')),
  state_data  TEXT NOT NULL,
  version     INTEGER NOT NULL CHECK (version >= 1),
  created_at  TEXT NOT NULL,
  updated_at  TEXT NOT NULL
) STRICT;
INSERT INTO missions_v6 (id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses, state, state_data, version, created_at, updated_at)
  SELECT id, slug, repo, base, title, why, done_when, context, extra, deadline, budget, pace, bosses,
    CASE state WHEN 'checkpoint' THEN 'waiting_ci' WHEN 'failed' THEN 'closed' ELSE state END,
    CASE state WHEN 'failed' THEN json_object('note', 'Failed under the old checkpoint judge.') ELSE state_data END,
    version, created_at, updated_at FROM missions;
DROP TABLE missions;
ALTER TABLE missions_v6 RENAME TO missions;
CREATE INDEX missions_by_state ON missions (state);
CREATE INDEX missions_by_update ON missions (updated_at, id);
DELETE FROM open_runs WHERE kind = 'checkpoint';
