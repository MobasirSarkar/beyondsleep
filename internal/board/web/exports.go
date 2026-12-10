package web

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/report"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

type exportColumn[T any] struct {
	key, label string
	value      func(T) string
}

type badRequest struct{ reason string }

func (e *badRequest) Error() string { return e.reason }

func (s *Server) export(w http.ResponseWriter, r *http.Request) {
	entity, format, _ := strings.Cut(r.PathValue("file"), ".")
	if format != "csv" && format != "json" {
		s.notFound(w, r)
		return
	}
	table, filters, err := s.exportTable(entity, r.URL.Query())
	if err != nil {
		s.problem(w, r, entity, "Export", err)
		return
	}
	name := s.clock().Format(time.DateOnly) + "-" + entity
	var file report.File
	switch format {
	case "csv":
		file, err = report.CSV(name, table)
	case "json":
		file, err = report.JSON(name, entity, s.clock(), filters, table)
	}
	if err != nil {
		s.problem(w, r, entity, "Export", err)
		return
	}
	download(w, file)
}

func (s *Server) exportTable(entity string, values url.Values) (report.Table, string, error) {
	values = withoutPaging(values)
	switch entity {
	case "missions":
		return tableOf(board.Missions, s.feed.View().Snapshot.Missions, values, missionExport(s.clockOf(s.feed.View().Snapshot)))
	case "bugs":
		bugs, err := s.config.ReadBugs()
		if err != nil {
			return report.Table{}, "", err
		}
		return tableOf(board.Bugs, bugs.Rows, values, s.bugExport())
	case "library":
		docs, err := s.config.ReadLibrary()
		if err != nil {
			return report.Table{}, "", err
		}
		return tableOf(board.Docs, docs.Rows, values, docExport)
	case "reports":
		reports, err := s.config.ReadReports()
		if err != nil {
			return report.Table{}, "", err
		}
		return tableOf(board.Reports, reports.Rows, values, reportExport)
	}
	return report.Table{}, "", &badRequest{reason: fmt.Sprintf("there is no %q list to export", entity)}
}

func tableOf[T any](entity query.Entity[T], rows []T, values url.Values, columns []exportColumn[T]) (report.Table, string, error) {
	q, err := query.Parse(entity, values)
	if err != nil {
		return report.Table{}, "", err
	}
	table := report.Table{}
	for _, column := range columns {
		table.Columns = append(table.Columns, report.Column{Key: column.key, Label: column.label})
	}
	for _, row := range query.Matching(entity, rows, q) {
		cells := make([]string, len(columns))
		for index, column := range columns {
			cells[index] = column.value(row)
		}
		table.Rows = append(table.Rows, cells)
	}
	return table, q.Encode().Encode(), nil
}

func withoutPaging(values url.Values) url.Values {
	kept := url.Values{}
	for key, list := range values {
		if key != "page" && key != "size" {
			kept[key] = list
		}
	}
	return kept
}

func missionExport(c clockView) []exportColumn[status.Mission] {
	return []exportColumn[status.Mission]{
		{"id", "ID", func(m status.Mission) string { return m.ID }},
		{"slug", "Slug", func(m status.Mission) string { return m.Slug }},
		{"title", "Title", func(m status.Mission) string { return m.Title }},
		{"repo", "Repo", func(m status.Mission) string { return m.Repo }},
		{"state", "State", func(m status.Mission) string { return stateTag(m.State).Text }},
		{"lives_left", "Lives left", func(m status.Mission) string { return strconv.FormatInt(m.LivesLeft, 10) }},
		{"lives_start", "Lives at start", func(m status.Mission) string { return strconv.FormatInt(m.LivesStart, 10) }},
		{"deadline", "Deadline", func(m status.Mission) string { return c.full(m.Deadline) }},
		{"pr_url", "PR", func(m status.Mission) string { return m.State.PRURL }},
		{"player", "Player", func(m status.Mission) string { return board.PlayerName(m.Run) }},
	}
}

func (s *Server) bugExport() []exportColumn[source.Bug] {
	return []exportColumn[source.Bug]{
		{"id", "ID", func(b source.Bug) string { return b.Key }},
		{"title", "Title", func(b source.Bug) string { return b.Title }},
		{"status", "Status", func(b source.Bug) string { return board.StatusName(b.Status) }},
		{"severity", "Severity", func(b source.Bug) string { return board.SeverityName(b.Severity) }},
		{"domain", "Domain", func(b source.Bug) string { return b.Domain }},
		{"repo", "Repo", func(b source.Bug) string { return b.Repo }},
		{"found", "Found", func(b source.Bug) string { return isoDate(b.Found) }},
		{"verified", "Verified", func(b source.Bug) string { return b.Verified }},
		{"fix_prs", "Fix PRs", func(b source.Bug) string { return strings.Join(b.PullLinks, " ") }},
		{"path", "Path", func(b source.Bug) string { return s.bugPath(b) }},
	}
}

var docExport = []exportColumn[source.Doc]{
	{"path", "Path", func(d source.Doc) string { return d.Path }},
	{"title", "Title", func(d source.Doc) string { return d.Title }},
	{"pinned_folder", "Pinned folder", func(d source.Doc) string { return d.Pin }},
	{"format", "Format", func(d source.Doc) string { return board.FormatName(d.Format) }},
	{"date", "Date", func(d source.Doc) string { return isoDate(d.Date) }},
	{"size_bytes", "Size (bytes)", func(d source.Doc) string { return strconv.FormatInt(d.Size, 10) }},
}

var reportExport = []exportColumn[source.Report]{
	{"id", "ID", reportID},
	{"title", "Title", func(r source.Report) string { return r.Title }},
	{"origin", "Origin", func(r source.Report) string { return board.OriginName(r.Origin) }},
	{"kind", "Kind", func(r source.Report) string { return board.ReportKind(r.Origin) }},
	{"source_host", "Source", func(r source.Report) string { return board.ReportHost(r.Origin) }},
	{"format", "Format", func(r source.Report) string { return board.FormatName(r.Format) }},
	{"confidential", "Confidential", func(r source.Report) string { return board.Confidential(r.Origin) }},
	{"version", "Version", func(r source.Report) string { return board.VersionName(r.Version) }},
	{"date", "Date", func(r source.Report) string { return r.Date.UTC().Format(time.RFC3339) }},
	{"file", "File", func(r source.Report) string { return path.Base(r.Path) }},
}

func (s *Server) bugPath(bug source.Bug) string {
	if at, isAt := s.config.Bugs.(board.At); isAt {
		if folder, err := filepath.Rel(s.config.Workspace, at.Path); err == nil && !strings.HasPrefix(folder, "..") {
			return filepath.ToSlash(filepath.Join(folder, bug.Path))
		}
	}
	return bug.Path
}

func (s *Server) makeReport(w http.ResponseWriter, r *http.Request) {
	kind, format, _ := strings.Cut(r.PathValue("file"), ".")
	if format != "md" && format != "html" {
		s.notFound(w, r)
		return
	}
	doc, err := s.document(kind, r.URL.Query())
	if err != nil {
		s.problem(w, r, "reports", "Report", err)
		return
	}
	file, err := render(doc, format)
	if err != nil {
		s.problem(w, r, "reports", "Report", err)
		return
	}
	download(w, file)
}

func render(doc report.Document, format string) (report.File, error) {
	if format == "html" {
		return report.HTML(doc)
	}
	return report.Markdown(doc)
}

func (s *Server) document(kind string, values url.Values) (report.Document, error) {
	view := s.feed.View()
	c := s.clockOf(view.Snapshot)
	switch kind {
	case "night":
		return nightReport(view.Snapshot, c, values.Get("night"))
	case "week":
		return weekReport(view.Snapshot, c), nil
	case "bugs":
		return s.bugDigest(c, values)
	case "mission":
		index := slices.IndexFunc(view.Snapshot.Missions, func(m status.Mission) bool { return m.ID == values.Get("id") })
		if index < 0 {
			return report.Document{}, &badRequest{reason: "no mission has that id on the Arena"}
		}
		return missionReport(view.Snapshot, view.Snapshot.Missions[index], c), nil
	}
	return report.Document{}, &badRequest{reason: fmt.Sprintf("there is no %q report; use night, week, bugs or mission", kind)}
}

func nightReport(snapshot status.Snapshot, c clockView, day string) (report.Document, error) {
	nights := snapshot.Series.Nights
	if len(nights) == 0 {
		return report.Document{}, &badRequest{reason: "the Arena has not sent any nights yet"}
	}
	index := len(nights) - 1
	if day != "" {
		index = slices.IndexFunc(nights, func(n status.Night) bool { return c.day(n.Starts) == day })
		if index < 0 {
			return report.Document{}, &badRequest{reason: "no night starts on " + day + " in the last two weeks"}
		}
	}
	night := nights[index]
	from, _ := time.Parse(time.RFC3339, night.Starts)
	until := c.now
	if index+1 < len(nights) {
		until, _ = time.Parse(time.RFC3339, nights[index+1].Starts)
	}
	slugs := missionSlugs(snapshot.Missions)
	inside := eventsBetween(snapshot.Events, from, until)
	wins := report.Table{Columns: columns("id:ID", "mission:Mission", "title:Title", "repo:Repo", "pr_url:PR")}
	lost := map[string]int64{}
	lastLives := map[string]int64{}
	timeline := report.Table{Columns: columns("time:Time", "mission:Mission", "from:From", "to:To", "what:What happened")}
	for _, event := range inside {
		timeline.Rows = append(timeline.Rows, []string{c.full(event.At), slugs[event.Mission].Slug, event.From, event.To.Name, causeText(event)})
		if event.LivesLeft != nil {
			if before, seen := lastLives[event.Mission]; seen && *event.LivesLeft < before {
				lost[event.Mission] += before - *event.LivesLeft
			}
			lastLives[event.Mission] = *event.LivesLeft
		}
		if event.To.Name == "won" {
			m := slugs[event.Mission]
			wins.Rows = append(wins.Rows, []string{event.Mission, m.Slug, m.Title, m.Repo, m.State.PRURL})
		}
	}
	livesTable := report.Table{Columns: columns("id:ID", "mission:Mission", "lives_lost:Lives lost", "lives_left:Lives left")}
	for _, id := range slices.Sorted(func(yield func(string) bool) {
		for id := range lost {
			if !yield(id) {
				return
			}
		}
	}) {
		livesTable.Rows = append(livesTable.Rows, []string{id, slugs[id].Slug, strconv.FormatInt(lost[id], 10), strconv.FormatInt(lastLives[id], 10)})
	}
	return report.Document{
		Kind: "night", Slug: "report", Title: "Night of " + c.day(night.Starts), Generated: c.now, Filters: "night=" + c.day(night.Starts),
		Sections: []report.Section{
			{Heading: "Summary", Table: report.Table{Columns: columns("metric:Metric", "value:Value"), Rows: [][]string{
				{"clears", strconv.Itoa(night.Clears)}, {"stuck", strconv.Itoa(night.Stuck)}, {"out_of_lives", strconv.Itoa(night.Failed)}, {"lives_lost", strconv.FormatInt(night.LivesLost, 10)},
			}}},
			{Heading: "Wins", Table: wins},
			{Heading: "Needs you", Table: needsTable(snapshot)},
			{Heading: "Lives lost", Table: livesTable},
			{Heading: "Timeline", Table: timeline},
		},
	}, nil
}

func weekReport(snapshot status.Snapshot, c clockView) report.Document {
	nights := snapshot.Series.Nights[max(0, len(snapshot.Series.Nights)-7):]
	perNight := report.Table{Columns: columns("night:Night", "clears:Clears", "stuck:Stuck", "out_of_lives:Out of lives", "lives_lost:Lives lost")}
	for _, night := range nights {
		perNight.Rows = append(perNight.Rows, []string{c.day(night.Starts), strconv.Itoa(night.Clears), strconv.Itoa(night.Stuck), strconv.Itoa(night.Failed), strconv.FormatInt(night.LivesLost, 10)})
	}
	stages := report.Table{Columns: columns("stage:Stage", "lives_lost:Lives lost", "setbacks:Setbacks")}
	for _, entry := range toughestStages(snapshot.Events, nights) {
		stages.Rows = append(stages.Rows, []string{entry.stage, strconv.FormatInt(entry.lives, 10), strconv.Itoa(entry.failures)})
	}
	return report.Document{
		Kind: "week", Slug: "report", Title: "Week to " + c.now.In(c.zone).Format(time.DateOnly), Generated: c.now, Filters: "nights=7",
		Sections: []report.Section{{Heading: "Nights", Table: perNight}, {Heading: "Toughest stages", Table: stages}, {Heading: "Needs you", Table: needsTable(snapshot)}},
	}
}

func (s *Server) bugDigest(c clockView, values url.Values) (report.Document, error) {
	bugs, err := s.config.ReadBugs()
	if err != nil {
		return report.Document{}, err
	}
	table, filters, err := tableOf(board.Bugs, bugs.Rows, withoutPaging(values), s.bugExport())
	if err != nil {
		return report.Document{}, err
	}
	domainAt := slices.IndexFunc(table.Columns, func(c report.Column) bool { return c.Key == "domain" })
	severityAt := slices.IndexFunc(table.Columns, func(c report.Column) bool { return c.Key == "severity" })
	severities := []string{"high", "medium", "low", "unknown"}
	counts := map[string]map[string]int{}
	byDomain := map[string][][]string{}
	for _, row := range table.Rows {
		domain := row[domainAt]
		if domain == "" {
			domain = "no domain"
		}
		if counts[domain] == nil {
			counts[domain] = map[string]int{}
		}
		counts[domain][row[severityAt]]++
		byDomain[domain] = append(byDomain[domain], row)
	}
	domains := slices.Sorted(func(yield func(string) bool) {
		for domain := range byDomain {
			if !yield(domain) {
				return
			}
		}
	})
	summary := report.Table{Columns: columns("domain:Domain", "high:High", "medium:Medium", "low:Low", "unknown:Unknown", "total:Total")}
	var sections []report.Section
	for _, domain := range domains {
		row := []string{domain}
		for _, severity := range severities {
			row = append(row, strconv.Itoa(counts[domain][severity]))
		}
		summary.Rows = append(summary.Rows, append(row, strconv.Itoa(len(byDomain[domain]))))
		rows := byDomain[domain]
		slices.SortStableFunc(rows, func(a, b []string) int {
			return slices.Index(severities, a[severityAt]) - slices.Index(severities, b[severityAt])
		})
		sections = append(sections, report.Section{Heading: domain, Table: report.Table{Columns: table.Columns, Rows: rows}})
	}
	sections = append([]report.Section{{Heading: "By domain and severity", Table: summary}}, sections...)
	return report.Document{Kind: "bugs", Slug: "digest", Title: fmt.Sprintf("Bug digest: %d bugs", len(table.Rows)), Generated: c.now, Filters: filters, Sections: sections}, nil
}

func missionReport(snapshot status.Snapshot, m status.Mission, c clockView) report.Document {
	events := eventsOf(snapshot.Events, m.ID)
	facts := report.Table{Columns: columns("field:Field", "value:Value"), Rows: [][]string{
		{"id", m.ID}, {"slug", m.Slug}, {"title", m.Title}, {"repo", m.Repo}, {"state", stateTag(m.State).Text},
		{"lives", fmt.Sprintf("%d of %d", m.LivesLeft, m.LivesStart)}, {"deadline", c.full(m.Deadline)}, {"pr_url", m.State.PRURL},
		{"player", board.PlayerName(m.Run)}, {"boss_levels", strings.Join(m.Bosses, ", ")},
	}}
	verdicts := map[string]status.Goal{}
	for _, event := range events {
		for _, goal := range event.Cause.Goals {
			verdicts[goal.Goal] = goal
		}
	}
	goalsTable := report.Table{Columns: columns("goal:Goal", "result:Result", "evidence:Evidence")}
	for _, line := range m.DoneWhen {
		verdict, checked := verdicts[line]
		result := "not checked"
		if checked {
			result = verdict.Result
		}
		goalsTable.Rows = append(goalsTable.Rows, []string{line, result, verdict.Evidence})
	}
	timeline := report.Table{Columns: columns("time:Time", "from:From", "to:To", "what:What happened")}
	for _, event := range events {
		timeline.Rows = append(timeline.Rows, []string{c.full(event.At), event.From, event.To.Name, causeText(event)})
	}
	return report.Document{
		Kind: "mission", Slug: m.Slug, Title: "Mission " + m.Slug + ": " + m.Title, Generated: c.now, Filters: "id=" + m.ID,
		Sections: []report.Section{{Heading: "Mission", Table: facts}, {Heading: "Goals", Table: goalsTable}, {Heading: "Timeline", Table: timeline}},
	}
}

func needsTable(snapshot status.Snapshot) report.Table {
	table := report.Table{Columns: columns("id:ID", "mission:Mission", "kind:Kind", "detail:Detail")}
	for _, need := range board.Needs(snapshot.Missions, snapshot.Events) {
		detail := ""
		switch kind := need.Kind.(type) {
		case board.BugReport:
			detail = kind.Request
		case board.OutOfLives:
			detail = "unmet: " + strings.Join(kind.Unmet, "; ")
		case board.Stuck:
			detail = board.StuckReason(kind.Reason)
		}
		table.Rows = append(table.Rows, []string{need.Mission.ID, need.Mission.Slug, board.NeedName(need.Kind), detail})
	}
	return table
}

func eventsBetween(events []status.Event, from, until time.Time) []status.Event {
	var inside []status.Event
	for _, event := range events {
		at, err := time.Parse(time.RFC3339, event.At)
		if err == nil && !at.Before(from) && at.Before(until) {
			inside = append(inside, event)
		}
	}
	slices.SortFunc(inside, func(a, b status.Event) int { return strings.Compare(a.ID, b.ID) })
	return inside
}

func missionSlugs(missions []status.Mission) map[string]status.Mission {
	byID := map[string]status.Mission{}
	for _, m := range missions {
		byID[m.ID] = m
	}
	return byID
}

func columns(specs ...string) []report.Column {
	out := make([]report.Column, 0, len(specs))
	for _, spec := range specs {
		key, label, _ := strings.Cut(spec, ":")
		out = append(out, report.Column{Key: key, Label: label})
	}
	return out
}

func (c clockView) day(raw string) string {
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return at.In(c.zone).Format(time.DateOnly)
}

func (c clockView) full(raw string) string {
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return ""
	}
	return at.In(c.zone).Format(time.RFC3339)
}

func isoDate(date source.Date) string {
	if known, isKnown := date.(source.KnownDate); isKnown {
		return known.Day.Format(time.DateOnly)
	}
	return ""
}

func download(w http.ResponseWriter, file report.File) {
	header := w.Header()
	header.Set("Content-Type", file.ContentType)
	header.Set("Content-Disposition", `attachment; filename="`+file.Name+`"`)
	header.Set("Cache-Control", "no-store")
	header.Set("Content-Security-Policy", rawPolicy)
	_, _ = w.Write(file.Body)
}
