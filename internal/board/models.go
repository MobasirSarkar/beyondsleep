package board

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board/source"
	"github.com/MobasirSarkar/beyondsleep/internal/status"
	"github.com/MobasirSarkar/beyondsleep/internal/stream"
)

const gitOutputLimit = 1 << 20

const (
	configLimit    = 16 << 10
	defaultArenaIn = "beyond"
)

const keptEvents = 20_000

const (
	streamSilence = 45 * time.Second // three alive lines
	retryFirst    = time.Second
	retryMost     = 30 * time.Second
	// Player time and the current night move with the clock, not with events.
	snapshotAge = 10 * time.Minute
)

var errSilent = fmt.Errorf("no word from the arena for %s", streamSilence)

const (
	gitTimeout   = 5 * time.Second
	shownCommits = 20
)

const (
	fileMode     = 0o600
	dirMode      = 0o700
	titleLimit   = 120
	sectionLimit = 8 << 10
	slugLimit    = 60
)

type Config struct {
	Arena     source.Arena
	Workspace string
	Bugs      Place
	Reports   Place
	Pins      Place
	Missions  Place
	External  []string
}

//sumtype:decl
type Place interface{ isPlace() }

type At struct{ Path string }

type NotSet struct{}

type ConfigError struct {
	Key string
	Err error
}

type Draft struct {
	Name     string
	Modified time.Time
	Check    DraftCheck
}

//sumtype:decl
type DraftCheck interface{ isDraftCheck() }

type Ready struct{ Title, Repo string }

type Broken struct{ Problem string }

type Arena interface {
	Sync(ctx context.Context, cursor source.Cursor) (status.Snapshot, error)
	Follow(ctx context.Context, handle func(stream.Event) error) error
	Host() string
}

//sumtype:decl
type Health interface{ isHealth() }

type Waiting struct{}

type Fresh struct{ At time.Time }

type Stale struct {
	At      time.Time
	Problem string
}

type Down struct{ Problem string }

type View struct {
	Snapshot status.Snapshot
	Health   Health
	Host     string
	Version  uint64
}

type Feed struct {
	arena Arena
	clock func() time.Time

	mu       sync.RWMutex
	snapshot status.Snapshot
	events   map[string]status.Event
	corrupt  map[string]status.CorruptRow
	cursor   source.Cursor
	health   Health
	synced   time.Time
	changed  chan struct{}
	version  uint64
}

type NotConfigured struct{ Key string }

//sumtype:decl
type NeedKind interface{ isNeedKind() }

type BugReport struct{ Request string }

type Stuck struct{ Reason string }

type Need struct {
	Mission status.Mission
	Kind    NeedKind
	Since   time.Time
}

type PinChange interface{ isPinChange() }

type Pin struct{ Path string }

type Unpin struct{ Path string }

type Repo struct {
	Name    string
	Branch  string
	Changed int
	Track   Tracking
}

//sumtype:decl
type Tracking interface{ isTracking() }

type Tracked struct {
	Upstream string
	Ahead    int
	Behind   int
	Unpushed []Commit
}

type NoUpstream struct{}

type RepoError struct{ Problem string }

type Commit struct {
	Hash    string
	Subject string
	At      time.Time
}

type Invalid struct{ Problems map[string]string }

type Exists struct{ Name string }

type BugInput struct {
	Title, Folder, Severity, Repo, Where, What, Check, Fix string
}

type BugFolder struct {
	Name   string
	Prefix string
	Domain string
	Next   int
}

type DraftInput struct {
	Title, Repo string
}
