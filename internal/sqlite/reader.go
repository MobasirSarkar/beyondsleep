package sqlite

import (
	"context"
	"database/sql"
	"errors"

	"github.com/MobasirSarkar/beyondsleep/internal/account"
	"github.com/MobasirSarkar/beyondsleep/internal/engine"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/pkg/id"
	"github.com/MobasirSarkar/beyondsleep/pkg/money"
)

func (r *Reader) ActiveMissions(ctx context.Context) (MissionList, error) {
	return r.listMissions(ctx, "list active missions", activeMissionsSQL)
}

// EndedMissions are won or closed: their worktrees are kept only until cleanup.
func (r *Reader) EndedMissions(ctx context.Context) (MissionList, error) {
	return r.listMissions(ctx, "list ended missions", endedMissionsSQL)
}

// AccountRests lists accounts at their usage limit. Times are compared as
// written, in one layout, so a lifted rest stays harmless until it is read.
func (r *Reader) AccountRests(ctx context.Context) (rests account.Rests, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT account, until FROM account_rests")
	if err != nil {
		return nil, &StoreError{Operation: "read account rests", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	rests = account.Rests{}
	for rows.Next() {
		var rawID, rawUntil string
		if err := rows.Scan(&rawID, &rawUntil); err != nil {
			return nil, &StoreError{Operation: "read account rests", Err: err}
		}
		parsed, err := account.ParseID(rawID)
		if err != nil {
			return nil, &CorruptRowError{Table: "account_rests", Row: rawID, Err: err}
		}
		until, err := parseTime(rawUntil)
		if err != nil {
			return nil, &CorruptRowError{Table: "account_rests", Row: rawID, Err: err}
		}
		rests[parsed] = until
	}
	if err := rows.Err(); err != nil {
		return nil, &StoreError{Operation: "read account rests", Err: err}
	}
	return rests, nil
}

func (r *Reader) RecentMissions(ctx context.Context, limit RecentLimit) (MissionList, error) {
	return r.listMissions(ctx, "list recent missions", recentMissionsSQL, limit.count)
}

func (r *Reader) MissionBySlug(ctx context.Context, slug mission.Slug) (Mission, error) {
	row := r.db.QueryRowContext(ctx, "SELECT "+missionColumnsSQL+missionFromSQL+" WHERE m.slug = ?", slug.String())
	found, err := scanMission(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Mission{}, &NotFoundError{What: "mission " + slug.String()}
	}
	return found, err
}

func (r *Reader) MissionSlugs(ctx context.Context) (set SlugSet, err error) {
	rows, err := r.db.QueryContext(ctx, missionSlugsSQL)
	if err != nil {
		return SlugSet{}, &StoreError{Operation: "list mission names", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	set = SlugSet{slugs: map[mission.Slug]struct{}{}}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return SlugSet{}, &StoreError{Operation: "list mission names", Err: err}
		}
		slug, err := mission.ParseSlug(raw)
		if err != nil {
			return SlugSet{}, &CorruptRowError{Table: "missions", Row: raw, Err: err}
		}
		set.slugs[slug] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return SlugSet{}, &StoreError{Operation: "list mission names", Err: err}
	}
	return set, nil
}

func (s SlugSet) Has(slug mission.Slug) bool {
	_, present := s.slugs[slug]
	return present
}

func ParseRecentLimit(count int) (RecentLimit, error) {
	if count < 1 || count > maxRecent {
		return RecentLimit{}, &StoreError{Operation: "recent limit", Err: errors.New("must be 1 to 500")}
	}
	return RecentLimit{count: count}, nil
}

func (r *Reader) listMissions(ctx context.Context, operation, query string, args ...any) (list MissionList, err error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return MissionList{}, &StoreError{Operation: operation, Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		found, err := scanMission(rows)
		if corrupt, isCorrupt := errors.AsType[*CorruptRowError](err); isCorrupt {
			list.Corrupt = append(list.Corrupt, corrupt)
			continue
		}
		if err != nil {
			return MissionList{}, err
		}
		list.Missions = append(list.Missions, found)
	}
	if err := rows.Err(); err != nil {
		return MissionList{}, &StoreError{Operation: operation, Err: err}
	}
	return list, nil
}

func scanMission(source scanner) (Mission, error) {
	var row missionRow
	c := &row.columns
	err := source.Scan(&row.id, &c.slug, &c.repo, &c.base, &c.title, &c.why, &c.doneWhen, &c.context, &c.extra,
		&c.deadline, &c.budget, &c.pace, &c.bosses, &c.after, &row.stateTag, &row.stateData, &row.version,
		&row.runID, &row.sessionID, &row.runKind, &row.runStartedAt, &row.runSlot)
	if errors.Is(err, sql.ErrNoRows) {
		return Mission{}, err
	}
	if err != nil {
		return Mission{}, &StoreError{Operation: "read mission", Err: err}
	}
	found, err := decodeMissionRow(row)
	if err != nil {
		return Mission{}, &CorruptRowError{Table: "missions", Row: row.id, Err: err}
	}
	return found, nil
}

func decodeMissionRow(row missionRow) (Mission, error) {
	missionID, err := id.Parse[id.Mission](row.id)
	if err != nil {
		return Mission{}, err
	}
	file, err := decodeMission(row.columns)
	if err != nil {
		return Mission{}, err
	}
	state, err := decodeState(row.stateTag, row.stateData)
	if err != nil {
		return Mission{}, err
	}
	run, err := decodeOpenRun(row)
	if err != nil {
		return Mission{}, err
	}
	return Mission{ID: missionID, File: file, State: state, Version: Version{number: row.version}, Run: run}, nil
}

func decodeOpenRun(row missionRow) (Run, error) {
	if row.runID == "" {
		return NoOpenRun{}, nil
	}
	run, err := id.Parse[id.Run](row.runID)
	if err != nil {
		return nil, err
	}
	session, err := id.Parse[id.Session](row.sessionID)
	if err != nil {
		return nil, err
	}
	kind, err := decodeRunKind(row.runKind)
	if err != nil {
		return nil, err
	}
	started, err := parseTime(row.runStartedAt)
	if err != nil {
		return nil, err
	}
	slot, err := decodeSlot(row.runSlot)
	if err != nil {
		return nil, err
	}
	return OpenRun{Run: run, Session: session, Kind: kind, Slot: slot, Started: started}, nil
}

func (BugReportFound) isBugReportLookup() {}
func (NoBugReport) isBugReportLookup()    {}

func (r *Reader) BugReportForRun(ctx context.Context, run id.Run) (BugReportLookup, error) {
	var raw string
	err := r.db.QueryRowContext(ctx, "SELECT id FROM bug_reports WHERE run_id = ? ORDER BY id LIMIT 1", run.String()).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return NoBugReport{}, nil
	}
	if err != nil {
		return nil, &StoreError{Operation: "read bug report", Err: err}
	}
	request, err := id.Parse[id.Request](raw)
	if err != nil {
		return nil, &CorruptRowError{Table: "bug_reports", Row: raw, Err: err}
	}
	return BugReportFound{ID: request}, nil
}

func (SessionFound) isSessionLookup() {}
func (NoSession) isSessionLookup()    {}

func (r *Reader) LastPlaySession(ctx context.Context, missionID id.Mission) (SessionLookup, error) {
	var raw string
	err := r.db.QueryRowContext(ctx, "SELECT session_id FROM finished_runs WHERE mission_id = ? AND kind = 'play' ORDER BY ended_at DESC, run_id DESC LIMIT 1", missionID.String()).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return NoSession{}, nil
	}
	if err != nil {
		return nil, &StoreError{Operation: "read last session", Err: err}
	}
	session, err := id.Parse[id.Session](raw)
	if err != nil {
		return nil, &CorruptRowError{Table: "finished_runs", Row: raw, Err: err}
	}
	return SessionFound{Session: session}, nil
}

// LastRed reads the newest red CI the mission's player was resumed for.
func (r *Reader) LastRed(ctx context.Context, missionID id.Mission) (engine.LastRed, error) {
	var event, raw string
	err := r.db.QueryRowContext(ctx, "SELECT id, json_extract(cause_data, '$.head') FROM events WHERE mission_id = ? AND cause = 'ci_red' AND to_state = 'playing' ORDER BY id DESC LIMIT 1", missionID.String()).Scan(&event, &raw)
	if errors.Is(err, sql.ErrNoRows) {
		return engine.NeverRed{}, nil
	}
	if err != nil {
		return nil, &StoreError{Operation: "read last red CI", Err: err}
	}
	head, err := repo.ParseCommitSHA(raw)
	if err != nil {
		return nil, &CorruptRowError{Table: "events", Row: event, Err: err}
	}
	return engine.RedAt{Head: head}, nil
}

// MissionSpend counts runs whose cost Claude did not report as nothing.
func (r *Reader) MissionSpend(ctx context.Context, missionID id.Mission) (spent money.USD, err error) {
	rows, err := r.db.QueryContext(ctx, "SELECT run_id, cost FROM finished_runs WHERE mission_id = ? AND cost != ?", missionID.String(), unknownCost)
	if err != nil {
		return money.USD{}, &StoreError{Operation: "read spend", Err: err}
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var run, raw string
		if err := rows.Scan(&run, &raw); err != nil {
			return money.USD{}, &StoreError{Operation: "read spend", Err: err}
		}
		cost, err := money.ParseCost(raw)
		if err != nil {
			return money.USD{}, &CorruptRowError{Table: "finished_runs", Row: run, Err: err}
		}
		spent = spent.Plus(cost)
	}
	if err := rows.Err(); err != nil {
		return money.USD{}, &StoreError{Operation: "read spend", Err: err}
	}
	return spent, nil
}

func (r *Reader) BugReportBody(ctx context.Context, request id.Request) (mission.Text, error) {
	var raw string
	err := r.db.QueryRowContext(ctx, "SELECT body FROM bug_reports WHERE id = ?", request.String()).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return mission.Text{}, &NotFoundError{What: "bug report " + request.String()}
	}
	if err != nil {
		return mission.Text{}, &StoreError{Operation: "read bug report", Err: err}
	}
	body, err := mission.ParseText(raw)
	if err != nil {
		return mission.Text{}, &CorruptRowError{Table: "bug_reports", Row: raw, Err: err}
	}
	return body, nil
}
