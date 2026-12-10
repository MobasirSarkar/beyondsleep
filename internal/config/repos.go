package config

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

func (e *UnknownRepoError) Error() string {
	return fmt.Sprintf("repo %q is not in beyond.yaml", e.Name)
}

func (r Repos) Lookup(name repo.Name) (Repo, error) {
	found, present := r[name]
	if !present {
		return Repo{}, &UnknownRepoError{Name: name}
	}
	return found, nil
}

func (r Repos) Sorted() []Repo {
	return slices.SortedFunc(maps.Values(r), func(a, b Repo) int {
		return cmp.Compare(a.Name.String(), b.Name.String())
	})
}
