package intake

import "github.com/MobasirSarkar/beyondsleep/internal/mission"

const (
	ref          = "origin/main"
	folder       = "missions/"
	extension    = ".md"
	listingLimit = 1 << 20
)

type Source struct {
	git string
	dir string
	env []string
}

type Listing struct {
	Entries  []Entry
	Rejected []Rejected
}

type Entry struct {
	Name FileName
	Slug mission.Slug
	Blob BlobID
}

type Rejected struct {
	Name FileName
	Blob BlobID
	Err  error
}

type FileName struct{ text string }

type BlobID struct{ sha string }

type SourceError struct {
	Step string
	Err  error
}
