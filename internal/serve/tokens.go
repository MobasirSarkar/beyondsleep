package serve

import (
	"crypto/rand"
	"maps"
)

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
	b.update(func(next map[RunToken]runRef) { next[token] = ref })
}

func (b *tokenBook) remove(token RunToken) {
	b.update(func(next map[RunToken]runRef) { delete(next, token) })
}

func (b *tokenBook) update(change func(map[RunToken]runRef)) {
	for {
		current := b.current.Load()
		next := maps.Clone(*current)
		change(next)
		if b.current.CompareAndSwap(current, &next) {
			return
		}
	}
}

func (b *tokenBook) lookup(token RunToken) tokenLookup {
	ref, known := (*b.current.Load())[token]
	if !known {
		return tokenUnknown{}
	}
	return tokenKnown{ref: ref}
}
