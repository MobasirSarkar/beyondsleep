package claude

import (
	"encoding/json/jsontext"
	"testing"
)

func FuzzEventType(f *testing.F) {
	f.Add([]byte(`{"type":"result"}`), "result")
	f.Add([]byte(`{"duration_api_ms":1,"nested":{"type":"x"},"type":"result"}`), "assistant")
	f.Add([]byte("not json"), "")
	f.Fuzz(func(t *testing.T, line []byte, kind string) {
		_ = eventType(line)
		built, err := jsontext.AppendQuote(nil, kind)
		if err != nil {
			return
		}
		wrapped := append(append([]byte(`{"pad":[1,{"type":"other"}],"type":`), built...), '}')
		if got := eventType(wrapped); got != kind {
			t.Fatalf("eventType(%s) = %q, want %q", wrapped, got, kind)
		}
	})
}
