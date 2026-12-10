package web

import (
	"crypto/subtle"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/board/report"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

const (
	formLimit     = 16 << 10
	nameAttempts  = 50
	reportMode    = 0o600
	reportDirMode = 0o700
)

func (s *Server) saveReport(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, formLimit)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "the form could not be read", http.StatusBadRequest)
		return
	}
	if !s.trusted(r) {
		http.Error(w, "this form did not come from the board; reload the page and try again", http.StatusForbidden)
		return
	}
	params, err := url.ParseQuery(r.PostForm.Get("params"))
	if err != nil {
		s.problem(w, r, "reports", "Save report", &badRequest{reason: "the report filters could not be read"})
		return
	}
	doc, err := s.document(r.PostForm.Get("kind"), params)
	if err != nil {
		s.problem(w, r, "reports", "Save report", err)
		return
	}
	folder, err := s.config.ReportsFolder()
	if err != nil {
		s.problem(w, r, "reports", "Save report", err)
		return
	}
	saved, err := saveDocument(folder, doc)
	if err != nil {
		s.problem(w, r, "reports", "Save report", err)
		return
	}
	http.Redirect(w, r, "/reports/view/"+reportID(source.Report{Folder: folder, Path: saved}), http.StatusSeeOther)
}

func (s *Server) trusted(r *http.Request) bool {
	if subtle.ConstantTimeCompare([]byte(r.PostForm.Get("token")), []byte(s.token)) != 1 {
		return false
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return false
	}
	origin := r.Header.Get("Origin")
	return origin == "" || origin == "http://"+r.Host
}

func saveDocument(folder string, doc report.Document) (string, error) {
	markdown, err := report.Markdown(doc)
	if err != nil {
		return "", err
	}
	page, err := report.HTML(doc)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, reportDirMode); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(folder)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }()
	stem := strings.TrimSuffix(markdown.Name, filepath.Ext(markdown.Name))
	for attempt := 1; attempt <= nameAttempts; attempt++ {
		name := stem
		if attempt > 1 {
			name = fmt.Sprintf("%s-%d", stem, attempt)
		}
		if taken(root, name+".md") || taken(root, name+".html") {
			continue
		}
		if err := writeNew(root, name+".md", markdown.Body); err != nil {
			return "", err
		}
		if err := writeNew(root, name+".html", page.Body); err != nil {
			return "", err
		}
		return name + ".md", nil
	}
	return "", fmt.Errorf("%s already has %d reports named %s", folder, nameAttempts, stem)
}

func taken(root *os.Root, name string) bool {
	_, err := root.Lstat(name)
	return !errors.Is(err, fs.ErrNotExist)
}

func writeNew(root *os.Root, name string, body []byte) error {
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, reportMode)
	if err != nil {
		return err
	}
	if _, err := file.Write(body); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func (s *Server) exportMenu(entity string, r *http.Request) ui.DownloadMenu {
	query := withoutPaging(r.URL.Query()).Encode()
	suffix := ""
	if query != "" {
		suffix = "?" + query
	}
	return ui.DownloadMenu{Label: "Export", Links: []ui.Link{
		{Label: "CSV", Href: "/export/" + entity + ".csv" + suffix, Icon: ui.IconFileCsv},
		{Label: "JSON", Href: "/export/" + entity + ".json" + suffix, Icon: ui.IconBracketsCurly},
	}}
}

func (s *Server) reportTools(label, kind string, params url.Values) []ui.Component {
	query := params.Encode()
	suffix := ""
	if query != "" {
		suffix = "?" + query
	}
	return []ui.Component{
		ui.DownloadMenu{Label: label, Links: []ui.Link{
			{Label: "Markdown, for agents", Href: "/make/" + kind + ".md" + suffix, Icon: ui.IconFileMd},
			{Label: "HTML, for people", Href: "/make/" + kind + ".html" + suffix, Icon: ui.IconFileHtml},
		}},
		ui.SaveButton{Label: "Save to reports", Action: "/make/save", Token: s.token, Fields: []ui.Hidden{{Name: "kind", Value: kind}, {Name: "params", Value: query}}},
	}
}
