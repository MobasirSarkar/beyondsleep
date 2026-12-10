package board

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MobasirSarkar/beyondsleep/internal/board/secrets"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/config"
	"github.com/MobasirSarkar/beyondsleep/internal/mission"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

const (
	fileMode     = 0o600
	dirMode      = 0o700
	titleLimit   = 120
	sectionLimit = 8 << 10
	slugLimit    = 60
)

type Invalid struct{ Problems map[string]string }

func (e *Invalid) Error() string {
	keys := slices.Sorted(maps.Keys(e.Problems))
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, key+": "+e.Problems[key])
	}
	return "the form has problems: " + strings.Join(parts, "; ")
}

type Exists struct{ Name string }

func (e *Exists) Error() string { return e.Name + " already exists" }

func CreateFile(dir, name string, body []byte) error {
	if err := secrets.Check(string(body)); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if errors.Is(err, fs.ErrExist) {
		return &Exists{Name: name}
	}
	if err != nil {
		return err
	}
	if _, err := file.Write(body); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}

func Taken(dir, name string) bool {
	_, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(name)))
	return !errors.Is(err, fs.ErrNotExist)
}

func Slugify(text string) string {
	var out strings.Builder
	dash := false
	for _, char := range strings.ToLower(text) {
		if ('a' <= char && char <= 'z') || ('0' <= char && char <= '9') {
			out.WriteRune(char)
			dash = false
			continue
		}
		if !dash && out.Len() > 0 {
			out.WriteByte('-')
			dash = true
		}
	}
	slug := strings.TrimSuffix(out.String(), "-")
	for len(slug) > slugLimit {
		cut := strings.LastIndexByte(slug[:slugLimit], '-')
		if cut <= 0 {
			slug = slug[:slugLimit]
			break
		}
		slug = slug[:cut]
	}
	return slug
}

type BugInput struct {
	Title, Folder, Severity, Repo, Where, What, Check, Fix string
}

type BugFolder struct {
	Name   string
	Prefix string
	Domain string
	Next   int
}

var bugKeyParts = regexp.MustCompile(`^([A-Z]+)-(\d+)$`)

func BugFolders(bugs []source.Bug) []BugFolder {
	prefixes := map[string]map[string]int{}
	domains := map[string]map[string]int{}
	highest := map[string]int{}
	for _, bug := range bugs {
		match := bugKeyParts.FindStringSubmatch(bug.Key)
		if match == nil {
			continue
		}
		number, _ := strconv.Atoi(match[2])
		highest[match[1]] = max(highest[match[1]], number)
		folder, _, nested := strings.Cut(bug.Path, "/")
		if !nested {
			continue
		}
		count(prefixes, folder, match[1])
		if bug.Domain != "" {
			count(domains, folder, bug.Domain)
		}
	}
	folders := make([]BugFolder, 0, len(prefixes))
	for name, seen := range prefixes {
		prefix := mostCommon(seen)
		domain := mostCommon(domains[name])
		folders = append(folders, BugFolder{Name: name, Prefix: prefix, Domain: cmp.Or(domain, prefix), Next: highest[prefix] + 1})
	}
	slices.SortFunc(folders, func(a, b BugFolder) int { return strings.Compare(a.Name, b.Name) })
	return folders
}

func count(into map[string]map[string]int, key, value string) {
	if into[key] == nil {
		into[key] = map[string]int{}
	}
	into[key][value]++
}

func mostCommon(seen map[string]int) string {
	best := ""
	for value, times := range seen {
		if times > seen[best] || (times == seen[best] && value < best) {
			best = value
		}
	}
	return best
}

var severities = []string{"High", "Medium", "Low"}

func NewBug(folders []BugFolder, input BugInput, day time.Time) (string, []byte, error) {
	problems := map[string]string{}
	input.Title = oneLine(input.Title, "title", problems)
	input.Repo = oneLine(input.Repo, "repo", problems)
	if input.Repo != "" {
		if _, err := repo.ParseName(input.Repo); err != nil {
			problems["repo"] = "Use the repo's folder name, like api."
		}
	}
	for key, text := range map[string]*string{"where": &input.Where, "what": &input.What, "check": &input.Check} {
		*text = section(*text, key, true, problems)
	}
	input.Fix = section(input.Fix, "fix", false, problems)
	if !slices.Contains(severities, input.Severity) {
		problems["severity"] = "Pick High, Medium or Low."
	}
	index := slices.IndexFunc(folders, func(f BugFolder) bool { return f.Name == input.Folder })
	if index < 0 {
		problems["folder"] = "Pick one of the listed folders."
	}
	if len(problems) > 0 {
		return "", nil, &Invalid{Problems: problems}
	}
	folder := folders[index]
	key := fmt.Sprintf("%s-%03d", folder.Prefix, folder.Next)
	var body strings.Builder
	fmt.Fprintf(&body, "# %s: %s\n\n| Field | Value |\n|---|---|\n| Found | %s |\n| Domain | %s |\n| Severity | %s |\n| Status | Open |\n| Repo | %s |\n",
		key, input.Title, day.Format(time.DateOnly), folder.Domain, input.Severity, input.Repo)
	for _, part := range [][2]string{{"Where", input.Where}, {"What goes wrong", input.What}, {"How to check", input.Check}, {"Fix idea", input.Fix}} {
		if part[1] != "" {
			fmt.Fprintf(&body, "\n## %s\n%s\n", part[0], part[1])
		}
	}
	name := path.Join(folder.Name, day.Format(time.DateOnly)+"-"+strings.ToLower(key)+"-"+cmp.Or(Slugify(input.Title), "bug")+".md")
	return name, []byte(body.String()), nil
}

func oneLine(raw, key string, problems map[string]string) string {
	text := strings.TrimSpace(raw)
	switch {
	case text == "":
		problems[key] = "Required."
	case strings.ContainsAny(text, "\r\n|") || utf8.RuneCountInString(text) > titleLimit:
		problems[key] = fmt.Sprintf("One line, no |, at most %d characters.", titleLimit)
	}
	return text
}

func section(raw, key string, required bool, problems map[string]string) string {
	text := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	switch {
	case text == "" && required:
		problems[key] = "Required."
	case len(text) > sectionLimit:
		problems[key] = fmt.Sprintf("At most %d KB.", sectionLimit>>10)
	case slices.ContainsFunc(strings.Split(text, "\n"), func(line string) bool { return strings.HasPrefix(line, "#") }):
		problems[key] = "Lines cannot start with #; it would start a new section."
	}
	return text
}

type DraftInput struct {
	Title, Repo string
}

func BugSections(text string) map[string]string {
	sections := map[string]string{}
	current := ""
	var lines []string
	flush := func() {
		if current != "" {
			sections[current] = strings.TrimSpace(strings.Join(lines, "\n"))
		}
	}
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if heading, isHeading := strings.CutPrefix(line, "## "); isHeading {
			flush()
			current, lines = strings.TrimSpace(heading), nil
			continue
		}
		lines = append(lines, line)
	}
	flush()
	return sections
}

func NewDraft(bug source.Bug, ref, text string, input DraftInput, now time.Time, zone clock.Zone) (string, []byte, error) {
	problems := map[string]string{}
	input.Title = oneLine(input.Title, "title", problems)
	input.Repo = strings.TrimSpace(input.Repo)
	if _, err := repo.ParseName(input.Repo); err != nil {
		problems["repo"] = "Pick a repo."
	}
	slug := cmp.Or(Slugify(strings.ToLower(bug.Key)+" "+strings.TrimPrefix(bug.Title, bug.Key+":")), "bug-fix")
	if len(problems) > 0 {
		return "", nil, &Invalid{Problems: problems}
	}
	parts := BugSections(text)
	var body strings.Builder
	fmt.Fprintf(&body, "---\nrepo: %s\n---\n# %s\n\n## Why\nBug %s is open: %s\n", input.Repo, input.Title, bug.Key, bug.Title)
	if what := demote(parts["What goes wrong"]); what != "" {
		body.WriteString("\n" + what + "\n")
	}
	body.WriteString("\n## Done when\n- the steps under How to check below no longer show the bug\n- a test covers the case and fails without the fix\n- CI is green on the pull request\n")
	body.WriteString("\n## Context\nFrom the bug file " + ref + " on the base laptop.\n")
	for _, name := range []string{"Where", "How to check", "Fix idea"} {
		if value := demote(parts[name]); value != "" {
			body.WriteString("\n### " + name + "\n" + value + "\n")
		}
	}
	defaults, err := config.MissionDefaults()
	if err != nil {
		return "", nil, err
	}
	parsedSlug, err := mission.ParseSlug(slug)
	if err != nil {
		return "", nil, err
	}
	if _, err := mission.Parse(mission.ParseRequest{Raw: []byte(body.String()), Slug: parsedSlug, Defaults: defaults, Now: now, Zone: zone}); err != nil {
		return "", nil, err
	}
	return slug + ".md", []byte(body.String()), nil
}

func demote(text string) string {
	var out []string
	for line := range strings.Lines(text) {
		line = strings.TrimRight(line, "\r\n")
		if strings.HasPrefix(line, "#") {
			line = "#### " + strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
		out = append(out, line)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}
