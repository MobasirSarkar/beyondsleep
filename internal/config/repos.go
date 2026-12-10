package config

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

type Repo struct {
	Name     repo.Name
	FullName repo.FullName
	Base     repo.BaseBranch
}

type Repos map[repo.Name]Repo

type UnknownRepoError struct{ Name repo.Name }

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
