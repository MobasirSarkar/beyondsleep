package claude

import (
	"bytes"
	"encoding/json/v2"
	"strings"

	"github.com/MobasirSarkar/beyondsleep/pkg/safetext"
)

func (NoMirror) isMirror() {}
func (MirrorTo) isMirror() {}

func (SaidText) isEvent()   {}
func (UsedTool) isEvent()   {}
func (Ended) isEvent()      {}
func (OtherEvent) isEvent() {}

func ParseEvents(line []byte) ([]Event, error) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return []Event{OtherEvent{}}, nil
	}
	var parsed eventLine
	if err := json.Unmarshal(line, &parsed); err != nil {
		return nil, err
	}
	switch parsed.Type {
	case resultType:
		result, err := parseResultLine(line)
		if err != nil {
			return nil, err
		}
		return []Event{Ended{Result: result}}, nil
	case "assistant":
		return assistantEvents(parsed), nil
	}
	return []Event{OtherEvent{}}, nil
}

func assistantEvents(parsed eventLine) []Event {
	var body messageBody
	var blocks []contentBlock
	if json.Unmarshal(parsed.Message, &body) != nil || json.Unmarshal(body.Content, &blocks) != nil {
		return []Event{OtherEvent{}}
	}
	events := make([]Event, 0, len(blocks))
	for _, block := range blocks {
		switch block.Type {
		case "text":
			if text := strings.TrimSpace(safetext.Printable(block.Text)); text != "" {
				events = append(events, SaidText{Text: text})
			}
		case "tool_use":
			events = append(events, UsedTool{Name: oneLine(block.Name), Detail: oneLine(block.Input.detail())})
		}
	}
	return events
}

func (input toolInput) detail() string {
	for _, value := range []string{input.Command, input.FilePath, input.Path, input.Pattern, input.URL, input.Description} {
		if value != "" {
			return value
		}
	}
	return ""
}

func oneLine(raw string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(raw), "\n")
	return safetext.Clip(safetext.Printable(first), toolDetailBytes)
}
