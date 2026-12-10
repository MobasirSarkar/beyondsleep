package mission

import (
	"fmt"
	"strings"
)

type sections struct {
	title    Title
	why      Text
	doneWhen DoneWhen
	context  Text
	extra    Text
}

type section struct {
	heading string
	lines   []string
}

const (
	maxDoneWhenLines = 50
	codeFence        = "```"
)

func parseSections(body string) (sections, error) {
	titleLine, rest, err := splitTitle(body)
	if err != nil {
		return sections{}, err
	}
	title, err := ParseTitle(titleLine)
	if err != nil {
		return sections{}, &FileError{Part: "title", Err: err}
	}
	found, err := splitSections(rest)
	if err != nil {
		return sections{}, err
	}
	return readSections(title, found)
}

func splitTitle(body string) (string, string, error) {
	trimmed := strings.TrimLeft(body, "\n")
	first, rest, _ := strings.Cut(trimmed, "\n")
	title, isTitle := strings.CutPrefix(first, "# ")
	if !isTitle {
		return "", "", &FileError{Part: "title", Err: fmt.Errorf("the body must start with a # title line")}
	}
	return title, rest, nil
}

func splitSections(rest string) ([]section, error) {
	var found []section
	inFence := false
	for number, line := range strings.Split(rest, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), codeFence) {
			inFence = !inFence
		}
		if heading, isHeading := strings.CutPrefix(line, "## "); isHeading && !inFence {
			found = append(found, section{heading: strings.TrimSpace(heading)})
			continue
		}
		if len(found) == 0 {
			if strings.TrimSpace(line) != "" {
				return nil, &FileError{Part: "body", Err: fmt.Errorf("line %d: text before the first ## section", number+2)}
			}
			continue
		}
		last := &found[len(found)-1]
		last.lines = append(last.lines, line)
	}
	return found, nil
}

func readSections(title Title, found []section) (sections, error) {
	result := sections{title: title}
	seen := map[string]struct{}{}
	var extra []string
	for _, current := range found {
		key := strings.ToLower(current.heading)
		if _, duplicate := seen[key]; duplicate {
			return sections{}, &FileError{Part: "section " + current.heading, Err: fmt.Errorf("appears twice")}
		}
		seen[key] = struct{}{}
		if err := readSection(&result, key, current, &extra); err != nil {
			return sections{}, err
		}
	}
	return finishSections(result, seen, extra)
}

func readSection(result *sections, key string, current section, extra *[]string) error {
	content := strings.Join(current.lines, "\n")
	var err error
	switch key {
	case "why":
		result.why, err = ParseText(content)
	case "done when":
		result.doneWhen, err = parseDoneWhen(current.lines)
	case "context":
		result.context, err = ParseText(content)
	default:
		*extra = append(*extra, "## "+current.heading+"\n"+content)
	}
	if err != nil {
		return &FileError{Part: "section " + current.heading, Err: err}
	}
	return nil
}

func finishSections(result sections, seen map[string]struct{}, extra []string) (sections, error) {
	for _, required := range []string{"why", "done when"} {
		if _, present := seen[required]; !present {
			return sections{}, &FileError{Part: "sections", Err: fmt.Errorf("## %s is required", required)}
		}
	}
	if result.why.String() == "" {
		return sections{}, &FileError{Part: "section Why", Err: fmt.Errorf("is empty")}
	}
	joined, err := ParseText(strings.Join(extra, "\n\n"))
	if err != nil {
		return sections{}, &FileError{Part: "extra sections", Err: err}
	}
	result.extra = joined
	return result, nil
}

func parseDoneWhen(lines []string) (DoneWhen, error) {
	var items []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		switch {
		case trimmed == "":
		case strings.HasPrefix(trimmed, "- "), strings.HasPrefix(trimmed, "* "):
			items = append(items, trimmed[2:])
		case len(items) > 0 && (strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")):
			items[len(items)-1] += " " + trimmed
		default:
			return nil, fmt.Errorf("%q: each line is a - bullet", trimmed)
		}
	}
	if len(items) == 0 || len(items) > maxDoneWhenLines {
		return nil, fmt.Errorf("use 1 to %d bullets", maxDoneWhenLines)
	}
	doneWhen := make(DoneWhen, 0, len(items))
	for _, item := range items {
		line, err := ParseDoneWhenLine(item)
		if err != nil {
			return nil, err
		}
		doneWhen = append(doneWhen, line)
	}
	return doneWhen, nil
}
