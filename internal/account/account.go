package account

import (
	"fmt"
	"path/filepath"
	"regexp"
	"time"
)

var managedID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func (Use) isChoice()        {}
func (AllResting) isChoice() {}
func (NoAccounts) isChoice() {}

func (e *ParseError) Error() string {
	return fmt.Sprintf("account: invalid %s %q", e.Field, e.Value)
}

func ParseID(raw string) (ID, error) {
	if raw != systemText && !managedID.MatchString(raw) {
		return ID{}, &ParseError{Field: "id", Value: raw}
	}
	return ID{text: raw}, nil
}

func SystemID() ID { return ID{text: systemText} }

func (i ID) String() string { return i.text }

func ParseHome(raw string) (Home, error) {
	if !filepath.IsAbs(raw) || filepath.Clean(raw) != raw {
		return Home{}, &ParseError{Field: "home", Value: raw}
	}
	return Home{path: raw}, nil
}

func (h Home) String() string { return h.path }

// Pick returns the first account in the list with usage left at now.
func Pick(list List, rests Rests, now time.Time) Choice {
	if len(list) == 0 {
		return NoAccounts{}
	}
	var earliest time.Time
	for _, candidate := range list {
		until, resting := rests[candidate.ID]
		if !resting || !now.Before(until) {
			return Use{Account: candidate}
		}
		if earliest.IsZero() || until.Before(earliest) {
			earliest = until
		}
	}
	return AllResting{Until: earliest}
}
