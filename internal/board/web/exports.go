package web

import (
	"fmt"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/report"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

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

func (s *Server) bugPath(bug source.Bug) string {
	if at, isAt := s.config.Bugs.(board.At); isAt {
		if folder, err := filepath.Rel(s.config.Workspace, at.Path); err == nil && !strings.HasPrefix(folder, "..") {
			return filepath.ToSlash(filepath.Join(folder, bug.Path))
		}
	}
	return bug.Path
}

func columns(specs ...string) []report.Column {
	out := make([]report.Column, 0, len(specs))
	for _, spec := range specs {
		key, label, _ := strings.Cut(spec, ":")
		out = append(out, report.Column{Key: key, Label: label})
	}
	return out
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
