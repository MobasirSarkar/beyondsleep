package web_test

import (
	"bufio"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

type sseEvent struct {
	name string
	data string
}

func openEvents(t *testing.T, base, page string, version uint64) <-chan sseEvent {
	t.Helper()
	query := url.Values{"page": {page}, "v": {strconv.FormatUint(version, 10)}}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/events?"+query.Encode(), nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = response.Body.Close() })
	if response.StatusCode != http.StatusOK || response.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("events: %d %s", response.StatusCode, response.Header.Get("Content-Type"))
	}
	events := make(chan sseEvent, 64)
	go func() {
		defer close(events)
		scanner := bufio.NewScanner(response.Body)
		scanner.Buffer(make([]byte, 1<<20), 1<<22)
		current := sseEvent{}
		for scanner.Scan() {
			line := scanner.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				current.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				current.data += strings.TrimPrefix(line, "data: ") + "\n"
			case line == "" && current.name != "":
				events <- current
				current = sseEvent{}
			}
		}
	}()
	return events
}

func collect(t *testing.T, events <-chan sseEvent) map[string]string {
	t.Helper()
	got := map[string]string{}
	timeout := time.After(5 * time.Second)
	for {
		select {
		case event := <-events:
			got[event.name] = event.data
		case <-time.After(300 * time.Millisecond):
			if len(got) > 0 {
				return got
			}
		case <-timeout:
			return got
		}
	}
}

func names(events map[string]string) []string {
	var list []string
	for name := range events {
		list = append(list, name)
	}
	slices.Sort(list)
	return list
}

func TestLiveStreamPushesOnlyChangedRegions(t *testing.T) {
	handler, arena, feed := fixture(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	t.Cleanup(server.CloseClientConnections)

	stale := collect(t, openEvents(t, server.URL, "/missions", 0))
	for _, want := range []string{"r-arena", "r-missions", "r-nav", "r-stale"} {
		if _, sent := stale[want]; !sent {
			t.Errorf("a client behind the feed gets every part; missing %s in %v", want, names(stale))
		}
	}

	events := openEvents(t, server.URL, "/missions?state=won", feed.View().Version)
	arena.snapshot.Missions[0].Title = "Send the weekly digest email"
	_ = feed.Refresh(t.Context())
	changed := collect(t, events)
	if !slices.Equal(names(changed), []string{"r-missions"}) || !strings.Contains(changed["r-missions"], "Send the weekly digest email") {
		t.Fatalf("a title change pushes the mission table only: %v", names(changed))
	}
	if strings.Contains(changed["r-missions"], "Export any table as CSV") {
		t.Error("the pushed table keeps the page's filter")
	}

	overview := openEvents(t, server.URL, "/", feed.View().Version)
	arena.snapshot.Missions[0].Title = "Send the monthly digest email"
	_ = feed.Refresh(t.Context())
	if wins := collect(t, overview)["r-wins"]; !strings.Contains(wins, "Send the monthly digest email") {
		t.Errorf("regions inside cards update too: %q", wins)
	}
	collect(t, events)

	arena.err = errors.New("ssh: connect to host arena: Connection refused")
	_ = feed.Refresh(t.Context())
	down := collect(t, events)
	if !slices.Equal(names(down), []string{"r-arena", "r-stale"}) || !strings.Contains(down["r-stale"], "Connection refused") {
		t.Fatalf("a failed poll pushes the Arena badge and stale bar only: %v", names(down))
	}
}

func TestLiveStreamRefusesOtherTargets(t *testing.T) {
	server, _, _ := fixture(t)
	for _, page := range []string{"", "missions", "https://evil.example/", "//evil.example/x", "/events", "/events?page=/missions", "/assets/board.css", "/library/raw/research/realtime/README.md", "/nowhere/../assets/x"} {
		response := local(t, server, "/events?"+url.Values{"page": {page}}.Encode())
		if response.status != http.StatusBadRequest {
			t.Errorf("page %q: got %d, want 400", page, response.status)
		}
	}
}
