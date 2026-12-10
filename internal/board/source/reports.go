package source

import (
	"fmt"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/frontmatter"
	"github.com/MobasirSarkar/beyondsleep/internal/yamlnode"
)

type Report struct {
	Folder   string
	Path     string
	Title    string
	Format   Format
	Origin   Origin
	Version  Version
	Date     time.Time
	Size     int64
	Headings []string
}

//sumtype:decl
type Origin interface{ isOrigin() }

type Beyond struct{ Kind string }

type External struct {
	Source       string
	Host         string
	ExportID     string
	Confidential string
}

func (Beyond) isOrigin()   {}
func (External) isOrigin() {}

//sumtype:decl
type Version interface{ isVersion() }

type Latest struct{}

type OlderExport struct{ Newer string }

func (Latest) isVersion()      {}
func (OlderExport) isVersion() {}

var (
	beyondKeys   = []string{"source", "kind", "generated", "title", "filters", "rows"}
	externalKeys = []string{"confidential", "exported_at", "export_id", "source", "title"}
)

func ReadReports(beyondFolder string, watched []string) (Result[Report], error) {
	var result Result[Report]
	tree, err := readDir(beyondFolder, isDoc, docFileLimit)
	if err != nil && !os.IsNotExist(err) {
		return Result[Report]{}, err
	}
	result.Unreadable = append(result.Unreadable, inFolder(beyondFolder, tree.unreadable)...)
	for _, found := range tree.files {
		report, err := beyondReport(beyondFolder, found)
		if err != nil {
			result.Unreadable = append(result.Unreadable, Unreadable{Path: path.Join(beyondFolder, found.path), Reason: err.Error()})
			continue
		}
		result.Rows = append(result.Rows, report)
	}
	var external []Report
	for _, folder := range watched {
		found, unreadable, err := readExternal(folder)
		if err != nil {
			result.Unreadable = append(result.Unreadable, Unreadable{Path: folder, Reason: err.Error()})
			continue
		}
		external = append(external, found...)
		result.Unreadable = append(result.Unreadable, unreadable...)
	}
	result.Rows = append(result.Rows, markOlderExports(external)...)
	slices.SortStableFunc(result.Rows, func(a, b Report) int { return b.Date.Compare(a.Date) })
	return result, nil
}

func beyondReport(folder string, found file) (Report, error) {
	report := Report{Folder: folder, Path: found.path, Format: formatOf(found.path), Version: Latest{}, Date: found.modified, Size: found.size}
	outlined := outlineOf(report.Format, found.text)
	report.Title, report.Headings = outlined.title, outlined.headings
	kind := "report"
	if _, isMarkdown := report.Format.(Markdown); isMarkdown {
		head, err := frontMatterFields(found.text, beyondKeys)
		if err != nil {
			return Report{}, err
		}
		if head["source"] != "" && head["source"] != "beyond" {
			return Report{}, fmt.Errorf("source is %q, want beyond", head["source"])
		}
		if head["kind"] != "" {
			kind = head["kind"]
		}
		if head["title"] != "" {
			report.Title = head["title"]
		}
		if generated, err := time.Parse(time.RFC3339, head["generated"]); err == nil {
			report.Date = generated
		}
	}
	if report.Title == "" {
		report.Title = fallbackTitle(found.path)
	}
	report.Origin = Beyond{Kind: kind}
	return report, nil
}

func readExternal(folder string) ([]Report, []Unreadable, error) {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = root.Close() }()
	entries, err := os.ReadDir(folder)
	if err != nil {
		return nil, nil, err
	}
	var reports []Report
	var unreadable []Unreadable
	for _, entry := range entries {
		if !entry.Type().IsRegular() || !hasExtension(entry.Name(), ".md") {
			continue
		}
		found, err := readOne(root, entry.Name(), docFileLimit)
		if err != nil {
			unreadable = append(unreadable, Unreadable{Path: path.Join(folder, entry.Name()), Reason: err.Error()})
			continue
		}
		report, isExport, err := externalReport(folder, found)
		if err != nil {
			unreadable = append(unreadable, Unreadable{Path: path.Join(folder, entry.Name()), Reason: err.Error()})
			continue
		}
		if isExport {
			reports = append(reports, report)
		}
	}
	return reports, unreadable, nil
}

func externalReport(folder string, found file) (Report, bool, error) {
	document, err := frontmatter.Split(found.text)
	if err != nil {
		return Report{}, false, nil
	}
	with, hasHead := document.(frontmatter.WithFrontMatter)
	if !hasHead || !strings.Contains(with.Head, "export_id:") {
		return Report{}, false, nil
	}
	head, err := openFieldsOf(with.Head, externalKeys)
	if err != nil {
		return Report{}, true, err
	}
	exported, err := time.Parse(time.RFC3339, head["exported_at"])
	if err != nil {
		return Report{}, true, fmt.Errorf("exported_at: %w", err)
	}
	link, err := url.Parse(head["source"])
	if err != nil || link.Scheme != "https" || link.Host == "" {
		return Report{}, true, fmt.Errorf("source must be an https link, got %q", head["source"])
	}
	if head["export_id"] == "" {
		return Report{}, true, fmt.Errorf("export_id is empty")
	}
	outlined := markdownOutline(with.Body)
	title := head["title"]
	if title == "" {
		title = outlined.title
	}
	if title == "" {
		title = fallbackTitle(found.path)
	}
	return Report{
		Folder: folder, Path: found.path, Title: title, Format: Markdown{}, Version: Latest{}, Date: exported, Size: found.size, Headings: outlined.headings,
		Origin: External{Source: link.String(), Host: link.Host, ExportID: head["export_id"], Confidential: head["confidential"]},
	}, true, nil
}

func markOlderExports(reports []Report) []Report {
	newest := map[string]int{}
	for index, report := range reports {
		source := sourceOf(report)
		if current, seen := newest[source]; !seen || report.Date.After(reports[current].Date) {
			newest[source] = index
		}
	}
	for index, report := range reports {
		latest := newest[sourceOf(report)]
		if latest != index {
			reports[index].Version = OlderExport{Newer: exportIDOf(reports[latest])}
		}
	}
	return reports
}

func sourceOf(report Report) string {
	if external, isExternal := report.Origin.(External); isExternal {
		return external.Source
	}
	return ""
}

func exportIDOf(report Report) string {
	if external, isExternal := report.Origin.(External); isExternal {
		return external.ExportID
	}
	return ""
}

func frontMatterFields(text string, allowed []string) (map[string]string, error) {
	document, err := frontmatter.Split(text)
	if err != nil {
		return nil, err
	}
	with, hasHead := document.(frontmatter.WithFrontMatter)
	if !hasHead {
		return map[string]string{}, nil
	}
	return fieldsOf(with.Head, allowed)
}

func fieldsOf(head string, allowed []string) (map[string]string, error) {
	fields, err := yamlnode.ParseDocument(head, allowed)
	if err != nil {
		return nil, err
	}
	return textValues(fields, allowed), nil
}

func openFieldsOf(head string, wanted []string) (map[string]string, error) {
	fields, err := yamlnode.ParseOpenDocument(head)
	if err != nil {
		return nil, err
	}
	return textValues(fields, wanted), nil
}

func textValues(fields yamlnode.Map, allowed []string) map[string]string {
	values := map[string]string{}
	for _, key := range allowed {
		present, isPresent := fields.Field(key).(yamlnode.Present)
		if !isPresent {
			continue
		}
		text, err := present.Node.Text()
		if err != nil {
			continue
		}
		values[key] = text
	}
	return values
}

func inFolder(folder string, unreadable []Unreadable) []Unreadable {
	placed := make([]Unreadable, 0, len(unreadable))
	for _, item := range unreadable {
		placed = append(placed, Unreadable{Path: path.Join(folder, item.Path), Reason: item.Reason})
	}
	return placed
}
