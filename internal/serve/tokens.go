package serve

import (
	"crypto/rand"
	"maps"
	"sync/atomic"

	"github.com/MobasirSarkar/beyondsleep/internal/id"
)

type RunToken struct{ text string }

type runRef struct {
	Mission id.Mission
	Run     id.Run
}

type tokenBook struct {
	current atomic.Pointer[map[RunToken]runRef]
}

//sumtype:decl
type tokenLookup interface{ isTokenLookup() }

type tokenKnown struct{ ref runRef }

type tokenUnknown struct{}

func (tokenKnown) isTokenLookup()   {}
func (tokenUnknown) isTokenLookup() {}

func newRunToken() RunToken {
	return RunToken{text: rand.Text()}
}

func ParseRunToken(raw string) RunToken {
	return RunToken{text: raw}
}

func (t RunToken) String() string {
	return t.text
}

func newTokenBook() *tokenBook {
	book := &tokenBook{}
	book.current.Store(&map[RunToken]runRef{})
	return book
}

func (b *tokenBook) add(token RunToken, ref runRef) {
	next := maps.Clone(*b.current.Load())
	next[token] = ref
	b.current.Store(&next)
}

func (b *tokenBook) remove(token RunToken) {
	next := maps.Clone(*b.current.Load())
	delete(next, token)
	b.current.Store(&next)
}

func (b *tokenBook) lookup(token RunToken) tokenLookup {
	ref, known := (*b.current.Load())[token]
	if !known {
		return tokenUnknown{}
	}
	return tokenKnown{ref: ref}
}
