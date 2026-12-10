package web_test

import (
	"encoding/json/v2"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

type exported struct {
	Rows []map[string]string `json:"rows"`
}

func TestProbeLiveBoard(t *testing.T) {
	base := os.Getenv("BEYOND_PROBE_URL")
	if base == "" {
		t.Skip("set BEYOND_PROBE_URL to a running board, such as http://127.0.0.1:7777")
	}
	chrome := findChrome()
	if chrome == "" {
		t.Fatal("no Chrome found; set BEYOND_CHROME")
	}
	details := []string{}
	for _, list := range []struct{ entity, page, prefix string }{
		{"missions", "/missions", "/missions/"},
		{"bugs", "/bugs", "/bugs/view/"},
		{"library", "/library", "/library/view/"},
		{"reports", "/reports", "/reports/view/"},
	} {
		want := len(exportRows(t, base, list.entity))
		links := crawl(t, base, list.page, list.prefix)
		if len(links) != want {
			t.Errorf("%s: the pages link %d items, the export has %d", list.entity, len(links), want)
		}
		details = append(details, links...)
		t.Logf("%s: %d items", list.entity, len(links))
	}
	lists := []string{"/", "/missions", "/needs", "/bugs", "/bugs?size=100", "/library", "/reports", "/history", "/history?nights=14", "/base", "/quality", "/search?q=a", "/bugs/new"}
	browser := launch(t, chrome)
	visit := func(width int, paths []string) int {
		browser.call(t, "Emulation.setDeviceMetricsOverride", map[string]any{"width": width, "height": 900, "deviceScaleFactor": 1, "mobile": width < 600})
		failed := 0
		for _, path := range paths {
			state := browser.open(t, base+path)
			name := fmt.Sprintf("%s at %d px", path, width)
			problems := []string{}
			if !state.HTMX || state.Broken || state.Heading == "" {
				problems = append(problems, fmt.Sprintf("page state %+v", state))
			}
			if state.Overflow > 1 {
				problems = append(problems, fmt.Sprintf("scrolls sideways by %d px", state.Overflow))
			}
			for _, region := range state.Regions {
				if !region.Filled {
					problems = append(problems, "region "+region.ID+" is empty")
				}
			}
			problems = append(problems, browser.takeProblems()...)
			for _, problem := range problems {
				t.Errorf("%s: %s", name, problem)
			}
			if len(problems) > 0 {
				failed++
			}
		}
		return failed
	}
	started := time.Now()
	failed := visit(1440, append(append([]string{}, lists...), details...))
	sample := lists
	for _, prefix := range []string{"/missions/", "/bugs/view/", "/library/view/", "/reports/view/"} {
		taken := 0
		for _, path := range details {
			if strings.HasPrefix(path, prefix) && taken < 10 {
				sample = append(sample, path)
				taken++
			}
		}
	}
	failed += visit(375, sample)
	t.Logf("probed %d pages at 1440 px and %d at 375 px in %s; %d with problems", len(lists)+len(details), len(sample), time.Since(started).Round(time.Second), failed)
}

func exportRows(t *testing.T, base, entity string) []map[string]string {
	t.Helper()
	var rows exported
	if err := json.Unmarshal([]byte(fetch(t, base+"/export/"+url.PathEscape(entity)+".json")), &rows); err != nil {
		t.Fatal(err)
	}
	return rows.Rows
}

func crawl(t *testing.T, base, page, prefix string) []string {
	t.Helper()
	link := regexp.MustCompile(`href="(` + regexp.QuoteMeta(prefix) + `[^"?#]+)"`)
	seen := map[string]bool{}
	found := []string{}
	for number := 1; number <= 200; number++ {
		before := len(found)
		for _, match := range link.FindAllStringSubmatch(fetch(t, base+page+"?page="+strconv.Itoa(number)), -1) {
			path := html.UnescapeString(match[1])
			if !seen[path] {
				seen[path] = true
				found = append(found, path)
			}
		}
		if len(found) == before {
			return found
		}
	}
	return found
}

func fetch(t *testing.T, address string) string {
	t.Helper()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, address, nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("%s: %d %s", address, response.StatusCode, firstLine(string(body)))
	}
	return string(body)
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}
