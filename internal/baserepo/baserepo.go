// Package baserepo writes a new base repo from the template.
package baserepo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/internal/repo"
	"github.com/MobasirSarkar/beyondsleep/template"
)

func (e *SameNameError) Error() string {
	return fmt.Sprintf("%s and %s would get the same short name; add one of them to beyond.yaml by hand", e.First, e.Second)
}

func (e *TemplateError) Error() string {
	return "template: " + e.Path + " has no sample repo to replace"
}

func Create(request Request) (err error) {
	entries, err := named(request.Repos)
	if err != nil {
		return err
	}
	files, err := render(entries)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(request.Dir, folderMode); err != nil {
		return err
	}
	root, err := os.OpenRoot(request.Dir)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if err := checkEmpty(root); err != nil {
		return err
	}
	for name, body := range files {
		if err := root.MkdirAll(path.Dir(name), folderMode); err != nil {
			return err
		}
		if err := root.WriteFile(name, body, fileMode); err != nil {
			return err
		}
	}
	return nil
}

func named(repos []repo.FullName) ([]entry, error) {
	if len(repos) == 0 {
		return nil, ErrNoRepo
	}
	taken := map[repo.Name]repo.FullName{}
	entries := make([]entry, 0, len(repos))
	for _, fullName := range repos {
		name, err := repo.ParseName(shortName(fullName))
		if err != nil {
			return nil, err
		}
		if first, exists := taken[name]; exists {
			return nil, &SameNameError{First: first, Second: fullName}
		}
		taken[name] = fullName
		entries = append(entries, entry{name: name, fullName: fullName})
	}
	return entries, nil
}

// shortName turns a GitHub name such as My.App into the lowercase words missions use.
func shortName(fullName repo.FullName) string {
	words := strings.FieldsFunc(strings.ToLower(fullName.Name()), func(char rune) bool {
		return char == '.' || char == '_' || char == '-'
	})
	return strings.Join(words, "-")
}

func render(entries []entry) (map[string][]byte, error) {
	files := map[string][]byte{}
	err := fs.WalkDir(template.Files, ".", func(name string, item fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if item.IsDir() {
			if item.Name() == "__pycache__" {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(name, "_test.py") {
			return nil
		}
		files[name], err = template.Files.ReadFile(name)
		return err
	})
	if err != nil {
		return nil, err
	}
	var repos strings.Builder
	for _, e := range entries {
		fmt.Fprintf(&repos, "  - name: %s\n    github: %s\n", e.name, e.fullName)
	}
	if err := replace(files, configPath, sampleRepos, repos.String()); err != nil {
		return nil, err
	}
	return files, replace(files, examplePath, sampleTarget, "repo: "+entries[0].name.String()+"\n")
}

func replace(files map[string][]byte, name, sample, actual string) error {
	before := string(files[name])
	if strings.Count(before, sample) != 1 {
		return &TemplateError{Path: name}
	}
	files[name] = []byte(strings.Replace(before, sample, actual, 1))
	return nil
}

// checkEmpty accepts a fresh clone, which holds only .git.
func checkEmpty(root *os.Root) (err error) {
	folder, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, folder.Close()) }()
	names, err := folder.Readdirnames(-1)
	if err != nil {
		return err
	}
	for _, name := range names {
		if name != ".git" {
			return ErrNotEmpty
		}
	}
	return nil
}
