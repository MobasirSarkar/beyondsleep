package source

import (
	"bytes"
	"time"

	"github.com/MobasirSarkar/beyondsleep/pkg/id"
)

const (
	snapshotLimit = 16 << 20
	stderrLimit   = 4 << 10
	arenaTimeout  = 30 * time.Second
	maxPages      = 20
)

const bugFileLimit = 256 << 10

const (
	docFileLimit = 4 << 20
	maxHeadings  = 40
)

const pinsFileLimit = 64 << 10

type Arena struct {
	host string
	dir  string
}

type ArenaError struct {
	Step string
	Err  error
}

//sumtype:decl
type Cursor interface{ isCursor() }

type FromTheStart struct{}

type AfterEventID struct{ Event id.Event }

type limitedBuffer struct {
	bytes.Buffer
	limit   int
	dropped int
}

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

//sumtype:decl
type Status interface{ isStatus() }

type StatusOpen struct{}

type StatusInProgress struct{}

type StatusFixed struct{}

type StatusDeployed struct{}

type StatusNotABug struct{}

type StatusUnknown struct{ Raw string }

//sumtype:decl
type Format interface{ isFormat() }

type Markdown struct{}

type HTML struct{}

type outline struct {
	title    string
	headings []string
}

type Doc struct {
	Path     string
	Pin      string
	Title    string
	Headings []string
	Format   Format
	Date     Date
	Size     int64
	Modified time.Time
}

type Pins struct{ paths []string }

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

//sumtype:decl
type Version interface{ isVersion() }

type Latest struct{}

type OlderExport struct{ Newer string }

type Result[T any] struct {
	Rows       []T
	Unreadable []Unreadable
	Notes      []Note
}

type Unreadable struct {
	Path   string
	Reason string
}

type Note struct {
	Path  string
	Field string
	Value string
}

//sumtype:decl
type Date interface{ isDate() }

type KnownDate struct{ Day time.Time }

type UnknownDate struct{}

type file struct {
	path     string
	text     string
	size     int64
	modified time.Time
}

type walk struct {
	files      []file
	unreadable []Unreadable
}
