package source

import (
	"path"
	"regexp"
	"strings"
	"time"
)

type Bug struct {
	Key        string
	Path       string
	Folder     string
	Title      string
	Summary    string
	Found      Date
	Domain     string
	Severity   Severity
	Status     Status
	StatusText string
	Repo       string
	Verified   string
	Source     string
	PullLinks  []string
	Sections   []Section
	Modified   time.Time
}

type Section struct {
	Heading string
	Body    string
}

//sumtype:decl
type Severity interface{ isSeverity() }

type SeverityHigh struct{}

type SeverityMedium struct{}

type SeverityLow struct{}

type SeverityUnknown struct{ Raw string }

func (SeverityHigh) isSeverity()    {}
func (SeverityMedium) isSeverity()  {}
func (SeverityLow) isSeverity()     {}
func (SeverityUnknown) isSeverity() {}

//sumtype:decl
type Status interface{ isStatus() }

type StatusOpen struct{}

type StatusInProgress struct{}

type StatusFixed struct{}

type StatusDeployed struct{}

type StatusNotABug struct{}

type StatusUnknown struct{ Raw string }

func (StatusOpen) isStatus()       {}
func (StatusInProgress) isStatus() {}
func (StatusFixed) isStatus()      {}
func (StatusDeployed) isStatus()   {}
func (StatusNotABug) isStatus()    {}
func (StatusUnknown) isStatus()    {}

const bugFileLimit = 256 << 10

func ReadBugs(dir string) (Result[Bug], error) {
	tree, err := readDir(dir, isBugFile, bugFileLimit)
	if err != nil {
		return Result[Bug]{}, err
	}
	result := Result[Bug]{Unreadable: tree.unreadable}
	for _, found := range tree.files {
		bug, notes := parseBug(found)
		result.Rows = append(result.Rows, bug)
		result.Notes = append(result.Notes, notes...)
	}
	return result, nil
}

func isBugFile(name string) bool {
	return hasExtension(name, ".md") && !strings.EqualFold(path.Base(name), "README.md")
}

func parseBug(found file) (Bug, []Note) {
	lines := strings.Split(strings.ReplaceAll(found.text, "\r\n", "\n"), "\n")
	bug := Bug{Path: found.path, Folder: folderOf(found.path), Modified: found.modified}
	fields := map[string]string{}
	var current *Section
	for _, line := range lines {
		switch {
		case bug.Title == "" && strings.HasPrefix(line, "# "):
			bug.Title = strings.TrimSpace(strings.TrimPrefix(line, "# "))
		case strings.HasPrefix(line, "## "):
			bug.Sections = append(bug.Sections, Section{Heading: strings.TrimSpace(strings.TrimPrefix(line, "## "))})
			current = &bug.Sections[len(bug.Sections)-1]
		case current != nil:
			current.Body += line + "\n"
		case strings.HasPrefix(line, "|"):
			if key, value, isField := tableField(line); isField {
				fields[key] = value
			}
		case bug.Title != "":
			bug.Summary += line + "\n"
		}
	}
	bug.Summary = strings.TrimSpace(bug.Summary)
	for index := range bug.Sections {
		bug.Sections[index].Body = strings.TrimSpace(bug.Sections[index].Body)
	}
	var notes []Note
	note := func(field, value string) { notes = append(notes, Note{Path: found.path, Field: field, Value: value}) }
	if bug.Title == "" {
		bug.Title = strings.TrimSuffix(path.Base(found.path), ".md")
		note("title", "no # heading")
	}
	bug.Key = bugKey(bug.Title, found.path)
	bug.Domain, bug.Repo, bug.Verified, bug.Source = fields["Domain"], fields["Repo"], fields["Verified"], fields["Source"]
	bug.StatusText = fields["Status"]
	bug.Status = parseStatus(bug.StatusText)
	if unknown, isUnknown := bug.Status.(StatusUnknown); isUnknown {
		note("status", unknown.Raw)
	}
	bug.Severity = parseSeverity(fields["Severity"])
	if unknown, isUnknown := bug.Severity.(SeverityUnknown); isUnknown {
		note("severity", unknown.Raw)
	}
	bug.Found = foundDate(fields["Found"], found)
	if _, isUnknown := bug.Found.(UnknownDate); isUnknown {
		note("found", fields["Found"])
	}
	bug.PullLinks = pullLinks.FindAllString(bug.StatusText, -1)
	return bug, notes
}

func tableField(line string) (string, string, bool) {
	inner := strings.TrimSuffix(strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "|")), "|")
	key, value, split := strings.Cut(inner, "|")
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	if !split || key == "" || key == "Field" || strings.Trim(key, "-: ") == "" {
		return "", "", false
	}
	return key, value, true
}

var (
	titleKey  = regexp.MustCompile(`^([A-Z]+-\d+):`)
	fileKey   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}-([a-z]+-\d+)-`)
	foundText = regexp.MustCompile(`(?m)^Found (\d{4}-\d{2}-\d{2})`)
	pullLinks = regexp.MustCompile(`https://github\.com/[\w.-]+/[\w.-]+/pull/\d+`)
)

func bugKey(title, name string) string {
	if match := titleKey.FindStringSubmatch(title); match != nil {
		return match[1]
	}
	base := path.Base(name)
	if match := fileKey.FindStringSubmatch(base); match != nil {
		return strings.ToUpper(match[1])
	}
	return strings.TrimSuffix(base, path.Ext(base))
}

func foundDate(field string, found file) Date {
	if len(field) >= len(time.DateOnly) {
		if day, err := time.Parse(time.DateOnly, field[:len(time.DateOnly)]); err == nil {
			return KnownDate{Day: day}
		}
	}
	if match := foundText.FindStringSubmatch(found.text); match != nil {
		if day, err := time.Parse(time.DateOnly, match[1]); err == nil {
			return KnownDate{Day: day}
		}
	}
	return leadingDate(found.path)
}

func parseStatus(raw string) Status {
	text := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case strings.HasPrefix(text, "fixed on branch"), strings.HasPrefix(text, "in progress"):
		return StatusInProgress{}
	case strings.HasPrefix(text, "fixed"), strings.HasPrefix(text, "server fixed"):
		return StatusFixed{}
	case strings.HasPrefix(text, "deployed"):
		return StatusDeployed{}
	case strings.HasPrefix(text, "open"):
		return StatusOpen{}
	case strings.HasPrefix(text, "not a bug"), strings.HasPrefix(text, "not reproducible"):
		return StatusNotABug{}
	}
	return StatusUnknown{Raw: raw}
}

func parseSeverity(raw string) Severity {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "high", "critical":
		return SeverityHigh{}
	case "medium":
		return SeverityMedium{}
	case "low":
		return SeverityLow{}
	}
	return SeverityUnknown{Raw: raw}
}

func folderOf(name string) string {
	folder, _, nested := strings.Cut(name, "/")
	if !nested {
		return ""
	}
	return folder
}
