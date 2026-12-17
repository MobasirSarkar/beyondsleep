package web

import (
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
		empty: ui.EmptyState{Icon: ui.IconBooks, Title: "No docs match", Text: "Clear a filter, or pin another folder.", Action: ui.WithLink{Link: ui.Link{Label: "Clear filters", Href: "/library"}}},
	}
	built, err := spec.build(result.Rows, values)
	if err != nil {
		s.problem(w, r, "library", "Library", err)
		return
	}
	docs := ui.DocList{Empty: spec.empty}
	for _, doc := range built.Page.Rows {
		card := ui.DocCard{Title: doc.Title, Path: doc.Path, Href: "/library/view/" + doc.Path, Format: docFormat(doc.Format), Date: dateText(doc.Date), Size: sizeText(doc.Size), Tags: []ui.Component{ui.Pill{Text: doc.Pin}}}
		if !doc.Always {
			card.End = []ui.Component{ui.PinButton{Path: doc.Pin, Action: pin.Action, Token: s.token, State: ui.Pinned{}}}
		}
		docs.Docs = append(docs.Docs, card)
	}
	s.page(w, r, frame{key: "library", title: "Library", code: code, tools: []ui.Component{s.exportMenu("library", r)}, subtitle: fmt.Sprintf("%d docs, read in place. Everything in research/ is included.", len(result.Rows)), body: []ui.Component{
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
