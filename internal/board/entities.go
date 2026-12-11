package board

import (
	"cmp"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
)

var Bugs = query.Entity[source.Bug]{
	Name: "bugs",
	Fields: []query.Field[source.Bug]{
		text("key", "ID", func(b source.Bug) string { return b.Key }),
		text("title", "Title", func(b source.Bug) string { return b.Title }),
		enum("status", "Status", func(b source.Bug) string { return StatusName(b.Status) }),
		enum("severity", "Severity", func(b source.Bug) string { return SeverityName(b.Severity) }),
		enum("domain", "Domain", func(b source.Bug) string { return b.Domain }),
		enum("folder", "Folder", func(b source.Bug) string { return b.Folder }),
		enum("repo", "Repo", func(b source.Bug) string { return firstWord(b.Repo) }),
		date("found", "Found", func(b source.Bug) source.Date { return b.Found }),
		enum("has_pr", "Fix PR", func(b source.Bug) string { return yesNo(len(b.PullLinks) > 0) }),
		enum("verified", "Verified", func(b source.Bug) string { return yesNo(b.Verified != "") }),
	},
	Newest: func(a, b source.Bug) int {
		return cmp.Or(dayOf(b.Found).Compare(dayOf(a.Found)), b.Modified.Compare(a.Modified), strings.Compare(a.Path, b.Path))
	},
}

var Drafts = query.Entity[Draft]{
	Name: "drafts",
	Fields: []query.Field[Draft]{
		text("name", "Draft", func(d Draft) string { return d.Name + "\n" + DraftTitle(d) }),
		enum("check", "Check", func(d Draft) string { return DraftCheckName(d.Check) }),
		enum("repo", "Repo", func(d Draft) string { return DraftRepo(d) }),
	},
	Newest: func(a, b Draft) int {
		return cmp.Or(b.Modified.Compare(a.Modified), strings.Compare(a.Name, b.Name))
	},
}

var Docs = query.Entity[source.Doc]{
	Name: "library",
	Fields: []query.Field[source.Doc]{
		text("title", "Title", func(d source.Doc) string { return d.Title + "\n" + strings.Join(d.Headings, "\n") }),
		text("path", "Path", func(d source.Doc) string { return d.Path }),
		enum("folder", "Pinned folder", func(d source.Doc) string { return d.Pin }),
		enum("format", "Format", func(d source.Doc) string { return FormatName(d.Format) }),
		date("date", "Date", func(d source.Doc) source.Date { return d.Date }),
	},
	Newest: func(a, b source.Doc) int {
		return cmp.Or(dayOf(b.Date).Compare(dayOf(a.Date)), b.Modified.Compare(a.Modified), strings.Compare(a.Path, b.Path))
	},
}

var Reports = query.Entity[source.Report]{
	Name: "reports",
	Fields: []query.Field[source.Report]{
		text("title", "Title", func(r source.Report) string { return r.Title + "\n" + strings.Join(r.Headings, "\n") }),
		enum("origin", "Origin", func(r source.Report) string { return OriginName(r.Origin) }),
		enum("kind", "Kind", func(r source.Report) string { return ReportKind(r.Origin) }),
		enum("host", "Source", func(r source.Report) string { return ReportHost(r.Origin) }),
		enum("format", "Format", func(r source.Report) string { return FormatName(r.Format) }),
		enum("confidential", "Confidential", func(r source.Report) string { return yesNo(Confidential(r.Origin) != "") }),
		enum("version", "Version", func(r source.Report) string { return VersionName(r.Version) }),
		date("date", "Date", func(r source.Report) source.Date { return source.KnownDate{Day: r.Date} }),
	},
	Newest: func(a, b source.Report) int {
		return cmp.Or(b.Date.Compare(a.Date), strings.Compare(path.Join(a.Folder, a.Path), path.Join(b.Folder, b.Path)))
	},
}

var Missions = query.Entity[status.Mission]{
	Name: "missions",
	Fields: []query.Field[status.Mission]{
		text("title", "Mission", func(m status.Mission) string { return m.Slug + "\n" + m.Title }),
		enum("state", "State", func(m status.Mission) string { return m.State.Name }),
		enum("repo", "Repo", func(m status.Mission) string { return m.Repo }),
		date("deadline", "Deadline", func(m status.Mission) source.Date { return stampDate(m.Deadline) }),
		number("lives_left", "Lives left", func(m status.Mission) int64 { return m.LivesLeft }),
		number("lives_lost", "Lives lost", func(m status.Mission) int64 { return m.LivesStart - m.LivesLeft }),
		enum("has_pr", "PR", func(m status.Mission) string { return yesNo(m.State.PR != 0) }),
		enum("has_boss", "Boss level", func(m status.Mission) string { return yesNo(len(m.Bosses) > 0) }),
		enum("player", "Player", func(m status.Mission) string { return PlayerName(m.Run) }),
	},
	Newest: func(a, b status.Mission) int { return strings.Compare(b.ID, a.ID) },
}

func StatusName(s source.Status) string {
	switch s.(type) {
	case source.StatusOpen:
		return "open"
	case source.StatusInProgress:
		return "in progress"
	case source.StatusFixed:
		return "fixed"
	case source.StatusDeployed:
		return "deployed"
	case source.StatusNotABug:
		return "not a bug"
	case source.StatusUnknown:
		return "unknown"
	}
	return "unknown"
}

func SeverityName(s source.Severity) string {
	switch s.(type) {
	case source.SeverityHigh:
		return "high"
	case source.SeverityMedium:
		return "medium"
	case source.SeverityLow:
		return "low"
	case source.SeverityUnknown:
		return "unknown"
	}
	return "unknown"
}

func FormatName(f source.Format) string {
	switch f.(type) {
	case source.Markdown:
		return "md"
	case source.HTML:
		return "html"
	}
	return "unknown"
}

func OriginName(o source.Origin) string {
	switch o.(type) {
	case source.Beyond:
		return "Beyond"
	case source.External:
		return "External"
	}
	return "unknown"
}

func ReportKind(o source.Origin) string {
	switch origin := o.(type) {
	case source.Beyond:
		return origin.Kind
	case source.External:
		return "export"
	}
	return "unknown"
}

func ReportHost(o source.Origin) string {
	switch origin := o.(type) {
	case source.Beyond:
		return "beyond"
	case source.External:
		return origin.Host
	}
	return "unknown"
}

func Confidential(o source.Origin) string {
	if origin, isExternal := o.(source.External); isExternal {
		return origin.Confidential
	}
	return ""
}

func VersionName(v source.Version) string {
	switch v.(type) {
	case source.Latest:
		return "latest"
	case source.OlderExport:
		return "older export"
	}
	return "unknown"
}

func PlayerName(run *status.Run) string {
	if run == nil || run.Slot == 0 {
		return "none"
	}
	return fmt.Sprintf("P%d", run.Slot)
}

func text[T any](key, label string, get func(T) string) query.Field[T] {
	return query.Field[T]{Key: key, Label: label, Kind: query.TextKind{}, Get: func(row T) query.Value { return query.Text{Text: get(row)} }}
}

func enum[T any](key, label string, get func(T) string) query.Field[T] {
	return query.Field[T]{Key: key, Label: label, Kind: query.EnumKind{}, Get: func(row T) query.Value {
		value := get(row)
		if value == "" {
			return query.Missing{}
		}
		return query.Text{Text: value}
	}}
}

func date[T any](key, label string, get func(T) source.Date) query.Field[T] {
	return query.Field[T]{Key: key, Label: label, Kind: query.DateKind{}, Get: func(row T) query.Value {
		if known, isKnown := get(row).(source.KnownDate); isKnown {
			return query.Day{Day: known.Day}
		}
		return query.Missing{}
	}}
}

func number[T any](key, label string, get func(T) int64) query.Field[T] {
	return query.Field[T]{Key: key, Label: label, Kind: query.NumberKind{}, Get: func(row T) query.Value { return query.Number{Number: get(row)} }}
}

func dayOf(d source.Date) time.Time {
	if known, isKnown := d.(source.KnownDate); isKnown {
		return known.Day
	}
	return time.Time{}
}

func stampDate(raw string) source.Date {
	at, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return source.UnknownDate{}
	}
	return source.KnownDate{Day: at}
}

func yesNo(yes bool) string {
	if yes {
		return "yes"
	}
	return "no"
}

func firstWord(text string) string {
	word, _, _ := strings.Cut(strings.TrimSpace(text), " ")
	return word
}
