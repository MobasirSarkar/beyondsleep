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
