package mission

import (
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/MobasirSarkar/beyondsleep/internal/boss"
	"github.com/MobasirSarkar/beyondsleep/internal/clock"
	"github.com/MobasirSarkar/beyondsleep/internal/frontmatter"
	"github.com/MobasirSarkar/beyondsleep/internal/money"
	"github.com/MobasirSarkar/beyondsleep/internal/repo"
)

type File struct {
	Slug     Slug
	Title    Title
	Why      Text
	DoneWhen DoneWhen
	Context  Text
	Extra    Text
	Repo     repo.Name
	Base     Base
	Deadline Deadline
	Budget   money.USD
	Pace     Pace
	Lives    Lives
	Bosses   []boss.ID
}

type ParseRequest struct {
	Raw      []byte
	Slug     Slug
	Defaults Defaults
	Now      time.Time
	Zone     clock.Zone
}

type FileError struct {
	Part string
	Err  error
}

func (e *FileError) Error() string {
	return fmt.Sprintf("mission file: %s: %v", e.Part, e.Err)
}

func (e *FileError) Unwrap() error {
	return e.Err
}

const MaxFileSize = 64 << 10

func Parse(request ParseRequest) (File, error) {
	if request.Defaults.Pace == nil {
		return File{}, &FileError{Part: "defaults", Err: fmt.Errorf("not set; build them from the config")}
	}
	if len(request.Raw) > MaxFileSize {
		return File{}, &FileError{Part: "size", Err: fmt.Errorf("larger than %d bytes", MaxFileSize)}
	}
	if !utf8.Valid(request.Raw) {
		return File{}, &FileError{Part: "encoding", Err: fmt.Errorf("not valid UTF-8")}
	}
	head, body, err := splitFrontMatter(string(request.Raw))
	if err != nil {
		return File{}, err
	}
	settings, err := parseFrontMatter(head, request)
	if err != nil {
		return File{}, err
	}
	content, err := parseSections(body)
	if err != nil {
		return File{}, err
	}
	return File{
		Slug:     request.Slug,
		Title:    content.title,
		Why:      content.why,
		DoneWhen: content.doneWhen,
		Context:  content.context,
		Extra:    content.extra,
		Repo:     settings.repo,
		Base:     settings.base,
		Deadline: settings.deadline,
		Budget:   settings.budget,
		Pace:     settings.pace,
		Lives:    settings.lives,
		Bosses:   settings.bosses,
	}, nil
}

func splitFrontMatter(raw string) (string, string, error) {
	document, err := frontmatter.Split(raw)
	if err != nil {
		return "", "", &FileError{Part: "front matter", Err: fmt.Errorf("no closing --- line")}
	}
	switch d := document.(type) {
	case frontmatter.WithFrontMatter:
		return d.Head, d.Body, nil
	case frontmatter.Plain:
	}
	return "", "", &FileError{Part: "front matter", Err: fmt.Errorf("the file must start with a --- line")}
}
