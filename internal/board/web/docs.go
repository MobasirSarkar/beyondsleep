package web

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

const rawPolicy = "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; frame-ancestors 'self'"

func (s *Server) bugs(w http.ResponseWriter, r *http.Request) {
	result, err := s.config.ReadBugs()
	if err != nil {
		s.problem(w, r, "bugs", "Bugs", err)
		return
	}
	spec := list[source.Bug]{
		entity: board.Bugs, path: "/bugs", search: "Search bugs",
		href:  func(b source.Bug) string { return "/bugs/view/" + b.Path },
		empty: ui.EmptyState{Icon: ui.IconBug, Title: "No bugs match", Text: "Clear a filter to see more.", Action: ui.WithLink{Link: ui.Link{Label: "Clear filters", Href: "/bugs"}}},
		columns: []column[source.Bug]{
			{label: "ID", sort: "key", align: ui.Left{}, mobile: ui.WideOnly{}, cell: func(b source.Bug) ui.Component { return ui.Mono{Text: b.Key} }},
			{label: "Bug", sort: "title", align: ui.Left{}, mobile: ui.Always{}, cell: func(b source.Bug) ui.Component { return ui.Text{Strong: b.Title, Sub: b.Path} }},
			{label: "Status", sort: "status", align: ui.Left{}, mobile: ui.Always{}, cell: func(b source.Bug) ui.Component { return statusTag(b.Status) }},
			{label: "Severity", sort: "severity", align: ui.Left{}, mobile: ui.WideOnly{}, cell: func(b source.Bug) ui.Component { return severityTag(b.Severity) }},
			{label: "Found", sort: "found", align: ui.Right{}, mobile: ui.WideOnly{}, cell: func(b source.Bug) ui.Component { return ui.Mono{Text: dateText(b.Found)} }},
		},
	}
	built, err := spec.build(result.Rows, r.URL.Query())
	if err != nil {
		s.problem(w, r, "bugs", "Bugs", err)
		return
	}
	tools := append([]ui.Component{ui.LinkButton{Link: ui.Link{Label: "New bug", Href: "/bugs/new", Icon: ui.IconPlus}, Style: ui.Primary{}}, s.exportMenu("bugs", r)}, s.reportTools("Bug digest", "bugs", withoutPaging(r.URL.Query()))...)
	s.page(w, r, frame{key: "bugs", title: "Bugs", tools: tools, subtitle: fmt.Sprintf("%d bug files, newest first.", len(result.Rows)), body: []ui.Component{
		built.Filter, ui.Region{ID: "bugs", Body: []ui.Component{ui.Card{Flush: ui.Edge{}, Body: []ui.Component{built.Table}}}}, unreadableNote("bugs", len(result.Unreadable)),
	}})
}

func (s *Server) bug(w http.ResponseWriter, r *http.Request) {
	result, err := s.config.ReadBugs()
	if err != nil {
		s.problem(w, r, "bugs", "Bugs", err)
		return
	}
	index := slices.IndexFunc(result.Rows, func(b source.Bug) bool { return b.Path == r.PathValue("path") })
	if index < 0 {
		s.notFound(w, r)
		return
	}
	bug := result.Rows[index]
	text, err := s.config.BugText(bug)
	if err != nil {
		s.problem(w, r, "bugs", bug.Title, err)
		return
	}
	tools := []ui.Component{}
	for _, pull := range bug.PullLinks {
		tools = append(tools, ui.LinkButton{Link: ui.Link{Label: "Fix PR", Href: pull, Icon: ui.IconGitPullRequest}, Style: ui.Secondary{}})
	}
	facts := ui.Cluster{Items: []ui.Component{ui.Pill{Text: bug.Key}, statusTag(bug.Status), severityTag(bug.Severity), ui.Pill{Text: bug.Folder}}}
	if bug.Repo != "" {
		facts.Items = append(facts.Items, ui.Pill{Text: bug.Repo})
	}
	tools = append(tools, ui.HandToAgent{Label: "Hand to agent", Prompt: s.bugPrompt(bug)})
	s.page(w, r, frame{key: "bugs", title: bug.Title, subtitle: "Found " + dateText(bug.Found), tools: tools, body: []ui.Component{
		ui.Card{Body: []ui.Component{facts}},
		viewer(bug.Title, bug.Path, source.Markdown{}, text, "", headingsOf(bug)),
		ui.Card{Title: "Draft a mission from this bug", Body: []ui.Component{s.draftForm(bug), ui.Notes{Text: "The draft is written to the missions folder on this laptop. Base lists it with its check result."}}},
	}})
}

func (s *Server) library(w http.ResponseWriter, r *http.Request) {
	s.libraryPage(w, r, r.URL.Query(), ui.PinForm{}, http.StatusOK)
}

func (s *Server) libraryPage(w http.ResponseWriter, r *http.Request, values url.Values, pin ui.PinForm, code int) {
	pin.Action, pin.Token = "/library/pins", s.token
	result, err := s.config.ReadLibrary()
	if err != nil {
		s.problem(w, r, "library", "Library", err)
		return
	}
	spec := list[source.Doc]{
		entity: board.Docs, path: "/library", search: "Search titles and headings",
		href:  func(d source.Doc) string { return "/library/view/" + d.Path },
		empty: ui.EmptyState{Icon: ui.IconBooks, Title: "No pinned docs match", Text: "Clear a filter, or pin a folder in the pins file.", Action: ui.WithLink{Link: ui.Link{Label: "Clear filters", Href: "/library"}}},
	}
	built, err := spec.build(result.Rows, values)
	if err != nil {
		s.problem(w, r, "library", "Library", err)
		return
	}
	docs := ui.DocList{Empty: spec.empty}
	for _, doc := range built.Page.Rows {
		docs.Docs = append(docs.Docs, ui.DocCard{Title: doc.Title, Path: doc.Path, Href: "/library/view/" + doc.Path, Format: docFormat(doc.Format), Date: dateText(doc.Date), Size: sizeText(doc.Size), Tags: []ui.Component{ui.Pill{Text: doc.Pin}}, End: []ui.Component{ui.PinButton{Path: doc.Pin, Action: pin.Action, Token: s.token, State: ui.Pinned{}}}})
	}
	s.page(w, r, frame{key: "library", title: "Library", code: code, tools: []ui.Component{s.exportMenu("library", r)}, subtitle: fmt.Sprintf("%d pinned docs, read in place.", len(result.Rows)), body: []ui.Component{
		ui.Card{Title: "Pin a folder or file", Body: []ui.Component{pin}},
		built.Filter, ui.Region{ID: "library", Body: []ui.Component{ui.Card{Flush: ui.Edge{}, Body: []ui.Component{docs, built.Table.Pager}}}}, unreadableNote("library", len(result.Unreadable)),
	}})
}

func (s *Server) findDoc(r *http.Request) (source.Doc, bool, error) {
	result, err := s.config.ReadLibrary()
	if err != nil {
		return source.Doc{}, false, err
	}
	index := slices.IndexFunc(result.Rows, func(d source.Doc) bool { return d.Path == r.PathValue("path") })
	if index < 0 {
		return source.Doc{}, false, nil
	}
	return result.Rows[index], true, nil
}

func (s *Server) doc(w http.ResponseWriter, r *http.Request) {
	doc, found, err := s.findDoc(r)
	if err != nil {
		s.problem(w, r, "library", "Library", err)
		return
	}
	if !found {
		s.notFound(w, r)
		return
	}
	text, err := s.config.DocText(doc)
	if err != nil {
		s.problem(w, r, "library", doc.Title, err)
		return
	}
	s.page(w, r, frame{key: "library", title: doc.Title, subtitle: doc.Path, tools: []ui.Component{ui.HandToAgent{Label: "Hand to agent", Prompt: readPrompt(filepath.Join(s.config.Workspace, filepath.FromSlash(doc.Path)), "a pinned doc")}}, body: []ui.Component{viewer(doc.Title, doc.Path, doc.Format, text, "/library/raw/"+doc.Path, outline(doc.Headings))}})
}

func (s *Server) docRaw(w http.ResponseWriter, r *http.Request) {
	doc, found, err := s.findDoc(r)
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	text, err := s.config.DocText(doc)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	raw(w, r, doc.Path, text)
}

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

func raw(w http.ResponseWriter, r *http.Request, name, text string) {
	header := w.Header()
	header.Set("Content-Security-Policy", rawPolicy)
	header.Set("Content-Type", contentType(name))
	header.Set("Cache-Control", "no-store")
	disposition := "inline"
	if r.URL.Query().Get("download") == "1" {
		disposition = "attachment"
	}
	header.Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": path.Base(name)}))
	_, _ = w.Write([]byte(text))
}

func contentType(name string) string {
	if strings.EqualFold(path.Ext(name), ".html") {
		return "text/html; charset=utf-8"
	}
	return "text/markdown; charset=utf-8"
}

func viewer(title, shownPath string, format source.Format, text, rawHref string, headings ui.DocOutline) ui.Component {
	doc := ui.DocViewer{Title: title, Path: shownPath, Outline: headings}
	if rawHref != "" {
		doc.Tools = []ui.Component{ui.LinkButton{Link: ui.Link{Label: "Raw file", Href: rawHref, Icon: ui.IconFileText}, Style: ui.Ghost{}}}
	}
	switch format.(type) {
	case source.Markdown:
		rendered, err := ui.RenderMarkdown(text)
		if err != nil {
			doc.Body = ui.Unviewable{Reason: err.Error()}
			break
		}
		doc.Body = rendered
	case source.HTML:
		doc.Body = ui.FramedHTML{Src: rawHref}
	}
	return ui.Region{ID: "doc", Body: []ui.Component{doc}}
}

func outline(headings []string) ui.DocOutline {
	out := ui.DocOutline{}
	for _, heading := range headings {
		out.Headings = append(out.Headings, ui.Link{Label: heading, Href: "#" + anchor(heading)})
	}
	return out
}

func headingsOf(bug source.Bug) ui.DocOutline {
	var names []string
	for _, section := range bug.Sections {
		names = append(names, section.Heading)
	}
	return outline(names)
}

func anchor(heading string) string {
	var b strings.Builder
	for _, char := range strings.ToLower(heading) {
		switch {
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9', char == '_' || char == '-':
			b.WriteRune(char)
		case char == ' ':
			b.WriteRune('-')
		}
	}
	return b.String()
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

func statusTag(status source.Status) ui.Tag {
	name := board.StatusName(status)
	switch status.(type) {
	case source.StatusOpen:
		return ui.Tag{Text: name, Tone: ui.Red{}}
	case source.StatusInProgress:
		return ui.Tag{Text: name, Tone: ui.Amber{}}
	case source.StatusFixed:
		return ui.Tag{Text: name, Tone: ui.Violet{}}
	case source.StatusDeployed:
		return ui.Tag{Text: name, Tone: ui.Green{}}
	case source.StatusNotABug, source.StatusUnknown:
		return ui.Tag{Text: name, Tone: ui.Neutral{}}
	}
	return ui.Tag{Text: name, Tone: ui.Neutral{}}
}

func severityTag(severity source.Severity) ui.Tag {
	name := board.SeverityName(severity)
	switch severity.(type) {
	case source.SeverityHigh:
		return ui.Tag{Text: name, Tone: ui.Red{}}
	case source.SeverityMedium:
		return ui.Tag{Text: name, Tone: ui.Amber{}}
	case source.SeverityLow, source.SeverityUnknown:
		return ui.Tag{Text: name, Tone: ui.Neutral{}}
	}
	return ui.Tag{Text: name, Tone: ui.Neutral{}}
}

func docFormat(format source.Format) ui.DocFormat {
	if _, isHTML := format.(source.HTML); isHTML {
		return ui.HTMLDoc{}
	}
	return ui.MarkdownDoc{}
}

func dateText(date source.Date) string {
	if known, isKnown := date.(source.KnownDate); isKnown {
		return known.Day.Format("2 Jan 2006")
	}
	return "—"
}

func sizeText(size int64) string {
	if size < 1024 {
		return fmt.Sprintf("%d B", size)
	}
	return fmt.Sprintf("%d KB", (size+512)/1024)
}

func unreadableNote(source string, count int) ui.Component {
	if count == 0 {
		return ui.Cluster{}
	}
	return ui.Card{Title: "Data quality", Action: ui.WithLink{Link: ui.Link{Label: "Open", Href: "/quality"}}, Body: []ui.Component{
		ui.Notes{Icon: ui.IconWarning, Text: fmt.Sprintf("%d %s files could not be read.", count, source)},
	}}
}
