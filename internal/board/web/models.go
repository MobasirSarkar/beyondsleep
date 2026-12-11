package web

import (
	"crypto/sha256"
	"net/http"
	"sync"
	"time"

	"github.com/MobasirSarkar/beyondsleep/internal/board"
	"github.com/MobasirSarkar/beyondsleep/internal/board/query"
	"github.com/MobasirSarkar/beyondsleep/internal/board/ui"
)

const liveWriteBuffer = 32 << 10

const rawPolicy = "sandbox; default-src 'none'; img-src data:; style-src 'unsafe-inline'; font-src data:; frame-ancestors 'self'"

const repoTimeout = 15 * time.Second

const (
	draftPath    = "/base/drafts/"
	draftRawPath = "/base/drafts/raw/"
)

const (
	liveRecheck   = 30 * time.Second
	liveHeartbeat = 20 * time.Second
)

const (
	formLimit    = 64 << 10
	nameAttempts = 50
)

const (
	searchLimit = 200
	pageHits    = 10
	paletteHits = 4
)

const contentSecurityPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'self'"

type exportColumn[T any] struct {
	key, label string
	value      func(T) string
}

type badRequest struct{ reason string }

type frame struct {
	key      string
	title    string
	subtitle string
	tools    []ui.Component
	body     []ui.Component
	code     int
}

type stageTally struct {
	stage    string
	lives    int64
	failures int
}

type list[T any] struct {
	entity  query.Entity[T]
	path    string
	search  string
	columns []column[T]
	href    func(T) string
	empty   ui.EmptyState
}

type column[T any] struct {
	label  string
	sort   string
	align  ui.Align
	mobile ui.Visibility
	cell   func(T) ui.Component
}

type listView[T any] struct {
	Query  query.Query
	Page   query.Page[T]
	Filter ui.Component
	Table  ui.Table
}

type liveSink struct {
	header http.Header
	page   *ui.Page
}

type rendered struct {
	html string
	sum  [sha256.Size]byte
}

type clockView struct {
	now  time.Time
	zone *time.Location
}

type Server struct {
	renderer *ui.Renderer
	clock    func() time.Time
	config   board.Config
	feed     *board.Feed
	mux      *http.ServeMux
	token    string
	writes   sync.Mutex
}

type Options struct {
	Renderer *ui.Renderer
	Clock    func() time.Time
	Config   board.Config
	Feed     *board.Feed
}
