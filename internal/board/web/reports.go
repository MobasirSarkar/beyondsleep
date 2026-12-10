package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/report"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

func (s *Server) reports(w http.ResponseWriter, r *http.Request) {
	result, err := s.config.ReadReports()
	if err != nil {
		s.problem(w, r, "reports", "Reports", err)
		return
	}
	spec := list[source.Report]{
		entity: board.Reports, path: "/reports", search: "Search reports",
		href:  func(report source.Report) string { return "/reports/view/" + reportID(report) },
		empty: ui.EmptyState{Icon: ui.IconFileText, Title: "No reports match", Text: "Beyond reports and exports with front matter in the watched folders show here.", Action: ui.WithLink{Link: ui.Link{Label: "Clear filters", Href: "/reports"}}},
	}
	built, err := spec.build(result.Rows, r.URL.Query())
	if err != nil {
		s.problem(w, r, "reports", "Reports", err)
		return
	}
	docs := ui.DocList{Empty: spec.empty}
	for _, report := range built.Page.Rows {
		id := reportID(report)
		docs.Docs = append(docs.Docs, ui.DocCard{
			Title: report.Title, Path: path.Base(report.Path), Href: "/reports/view/" + id, Format: docFormat(report.Format),
			Date: report.Date.Format("2 Jan 2006"), Size: sizeText(report.Size), Tags: reportTags(report),
			End: []ui.Component{ui.LinkButton{Link: ui.Link{Label: "Download", Href: "/reports/raw/" + id + "?download=1", Icon: ui.IconDownloadSimple}, Style: ui.Ghost{}}},
		})
	}
	s.page(w, r, frame{key: "reports", title: "Reports", tools: []ui.Component{s.exportMenu("reports", r)}, subtitle: "Beyond reports and external exports, newest first. Read in place, never copied.", body: []ui.Component{
		built.Filter, ui.Region{ID: "reports", Body: []ui.Component{ui.Card{Flush: ui.Edge{}, Body: []ui.Component{docs, built.Table.Pager}}}}, unreadableNote("reports", len(result.Unreadable)),
	}})
}

func (s *Server) findReport(r *http.Request) (source.Report, bool, error) {
	result, err := s.config.ReadReports()
	if err != nil {
		return source.Report{}, false, err
	}
	index := slices.IndexFunc(result.Rows, func(report source.Report) bool { return reportID(report) == r.PathValue("id") })
	if index < 0 {
		return source.Report{}, false, nil
	}
	return result.Rows[index], true, nil
}

func (s *Server) report(w http.ResponseWriter, r *http.Request) {
	report, found, err := s.findReport(r)
	if err != nil {
		s.problem(w, r, "reports", "Reports", err)
		return
	}
	if !found {
		s.notFound(w, r)
		return
	}
	text, err := board.ReportText(report)
	if err != nil {
		s.problem(w, r, "reports", report.Title, err)
		return
	}
	id := reportID(report)
	tools := []ui.Component{
		ui.LinkButton{Link: ui.Link{Label: "Download", Href: "/reports/raw/" + id + "?download=1", Icon: ui.IconDownloadSimple}, Style: ui.Secondary{}},
		ui.HandToAgent{Label: "Hand to agent", Prompt: readPrompt(filepath.Join(report.Folder, filepath.FromSlash(report.Path)), board.OriginName(report.Origin)+" report")},
	}
	s.page(w, r, frame{key: "reports", title: report.Title, subtitle: report.Date.Format("2 Jan 2006 15:04"), tools: tools, body: []ui.Component{
		ui.Card{Body: []ui.Component{ui.Cluster{Items: reportTags(report)}}},
		viewer(report.Title, path.Base(report.Path), report.Format, text, "/reports/raw/"+id, outline(report.Headings)),
	}})
}

func (s *Server) reportRaw(w http.ResponseWriter, r *http.Request) {
	report, found, err := s.findReport(r)
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	text, err := board.ReportText(report)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	raw(w, r, report.Path, text)
}

func reportID(report source.Report) string {
	sum := sha256.Sum256([]byte(report.Folder + "\x00" + report.Path))
	return hex.EncodeToString(sum[:8])
}

func reportTags(report source.Report) []ui.Component {
	tags := []ui.Component{}
	switch origin := report.Origin.(type) {
	case source.Beyond:
		tags = append(tags, ui.Tag{Text: "Beyond · " + origin.Kind, Tone: ui.Violet{}})
	case source.External:
		tags = append(tags, ui.Tag{Text: "External · " + origin.Host, Tone: ui.Amber{}})
		if origin.Confidential != "" {
			tags = append(tags, ui.Tag{Text: "Confidential", Tone: ui.Red{}})
		}
	}
	if _, older := report.Version.(source.OlderExport); older {
		tags = append(tags, ui.Tag{Text: "Older export", Tone: ui.Neutral{}})
	}
	return tags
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
