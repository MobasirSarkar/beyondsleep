package mission

import (
	"fmt"
	"unicode/utf8"

	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func (e *FileError) Error() string {
	return fmt.Sprintf("mission file: %s: %v", e.Part, e.Err)
}

func (e *FileError) Unwrap() error {
	return e.Err
}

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
		Bosses:   settings.bosses,
		After:    settings.after,
	}, nil
}

func splitFrontMatter(raw string) (string, string, error) {
	document, err := safetext.SplitFrontMatter(raw)
	if err != nil {
		return "", "", &FileError{Part: "front matter", Err: fmt.Errorf("no closing --- line")}
	}
	switch d := document.(type) {
	case safetext.WithFrontMatter:
		return d.Head, d.Body, nil
	case safetext.Plain:
	}
	return "", "", &FileError{Part: "front matter", Err: fmt.Errorf("the file must start with a --- line")}
}
