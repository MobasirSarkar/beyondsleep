package web_test

import (
	"bufio"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	chromeStartLimit = 60 * time.Second
	chromeCallLimit  = 15 * time.Second
	chromeOutputCap  = 64 << 10
)

type chromeOutput struct {
	mu   sync.Mutex
	text []byte
}

type browser struct {
	output   chromeOutput
	exited   chan struct{}
	exitErr  error
	write    *os.File
	session  string
	mu       sync.Mutex
	next     int
	waiting  map[int]chan cdpMessage
	loaded   chan struct{}
	problems []string
}

type cdpMessage struct {
	ID        int            `json:"id,omitzero"`
	Method    string         `json:"method,omitzero"`
	SessionID string         `json:"sessionId,omitzero"`
	Params    map[string]any `json:"params,omitzero"`
	Result    map[string]any `json:"result,omitzero"`
	Error     map[string]any `json:"error,omitzero"`
}

const pageCheck = `JSON.stringify({
	htmx: typeof htmx !== "undefined",
	regions: [...document.querySelectorAll("[data-region]")].map(r => ({id: r.dataset.region, filled: r.innerText.trim().length > 0 || r.querySelector("svg, iframe") !== null})),
	broken: /<no value>|ZgotmplZ|%!/.test(document.documentElement.outerHTML),
	overflow: document.documentElement.scrollWidth - window.innerWidth,
	heading: (document.querySelector("h1") || {}).textContent || "",
	boostedFiles: [...document.querySelectorAll('a[href^="/export/"], a[href^="/make/"], a[href*="/raw/"]')].filter(a => a.getAttribute("hx-boost") !== "false").map(a => a.getAttribute("href"))
})`

type pageState struct {
	HTMX    bool `json:"htmx"`
	Regions []struct {
		ID     string `json:"id"`
		Filled bool   `json:"filled"`
	} `json:"regions"`
	Broken   bool     `json:"broken"`
	Overflow int      `json:"overflow"`
	Heading  string   `json:"heading"`
	Boosted  []string `json:"boostedFiles"`
}

func TestPagesInARealBrowser(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		if os.Getenv("BEYOND_E2E") != "" {
			t.Fatal("BEYOND_E2E is set but no Chrome was found; set BEYOND_CHROME")
		}
		t.Skip("no Chrome found; set BEYOND_CHROME or install google-chrome to run the browser check")
	}
	handler, arena, feed, _ := writableFixture(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	browser := launch(t, chrome)
	mission := arena.snapshot.Missions[0].ID
	pages := []string{"/", "/missions", "/missions?state=won&sort=-deadline", "/missions/" + mission, "/needs", "/bugs", "/bugs?severity=high",
		"/bugs/view/api/2026-12-01-API-001-digest-email-never-sends.md", "/library", "/library/view/research/realtime/README.md",
		"/library/view/research/realtime/2026-12-02-join-trace.html", "/reports", "/history", "/history?nights=14", "/base", "/quality", "/ui", "/search?q=digest", "/bugs/new"}
	for _, width := range []int{1440, 375} {
		browser.call(t, "Emulation.setDeviceMetricsOverride", map[string]any{"width": width, "height": 900, "deviceScaleFactor": 1, "mobile": width < 600})
		for _, path := range pages {
			state := browser.open(t, server.URL+path)
			name := fmt.Sprintf("%s at %d px", path, width)
			if !state.HTMX || state.Broken || state.Heading == "" {
				t.Errorf("%s: %+v", name, state)
			}
			if len(state.Boosted) > 0 {
				t.Errorf("%s: file links that htmx would swap into the page: %v", name, state.Boosted)
			}
			if state.Overflow > 1 {
				t.Errorf("%s: scrolls sideways by %d px", name, state.Overflow)
			}
			for _, region := range state.Regions {
				if !region.Filled {
					t.Errorf("%s: region %s is empty", name, region.ID)
				}
			}
			for _, problem := range browser.takeProblems() {
				t.Errorf("%s: %s", name, problem)
			}
		}
	}
	browser.open(t, server.URL+"/")
	browser.eval(t, `window.boardMarker = "kept"; setTimeout(() => document.querySelector('nav a[href="/missions"], a[href="/missions"]').click()); "ok"`)
	moved := browser.eval(t, `new Promise(done => { const start = Date.now(); const tick = () => {
		if (location.pathname === "/missions" && document.querySelector("h1").textContent === "Missions") return done(String(window.boardMarker));
		if (Date.now() - start > 5000) return done("timeout " + location.pathname);
		setTimeout(tick, 50); }; tick(); })`)
	if moved != "kept" {
		t.Errorf("nav links swap the page with htmx instead of a full load: %s", moved)
	}
	for _, problem := range browser.takeProblems() {
		t.Errorf("after htmx navigation: %s", problem)
	}

	browser.open(t, server.URL+"/history")
	browser.eval(t, `window.boardMarker = "saved"; setTimeout(() => document.querySelector('form[action="/make/save"] button').click()); "ok"`)
	if got := browser.waitFor(t, `location.pathname.startsWith("/reports/view/") && document.querySelector("h1").textContent.startsWith("Week to")`); got != "saved" {
		t.Errorf("saving a report opens it without a full load: %s", got)
	}

	browser.open(t, server.URL+"/missions")
	browser.eval(t, `window.boardMarker = "palette"; document.dispatchEvent(new KeyboardEvent("keydown", {key: "k", ctrlKey: true})); const input = document.querySelector("dialog.palette input"); input.value = "digest"; input.dispatchEvent(new Event("input", {bubbles: true})); "ok"`)
	if got := browser.waitFor(t, `document.querySelector("dialog.palette").open && document.activeElement.name === "q" && document.querySelector(".palette-results").textContent.includes("Digest email never sends") && document.querySelector('.palette-results a[href^="/bugs/view/"]')["htmx-internal-data"]?.boosted`); got != "palette" {
		t.Errorf("Ctrl+K searches as you type: %s", got)
	}
	browser.eval(t, `setTimeout(() => document.querySelector('.palette-results a[href^="/bugs/view/"]').click()); "ok"`)
	if got := browser.waitFor(t, `location.pathname.startsWith("/bugs/view/api/") && !document.querySelector("dialog.palette").open`); got != "palette" {
		t.Errorf("a palette hit opens without a full load: %s", got)
	}

	browser.open(t, server.URL+"/bugs/new")
	browser.eval(t, `window.boardMarker = "bug"; const f = document.querySelector('form[action="/bugs/new"]'); f.title.value = "Badge list loads twice"; f.repo.value = "api"; f.where.value = "lib/badges.ex:10"; f.what.value = "Two queries run."; f.check.value = "Count queries."; setTimeout(() => f.requestSubmit()); "ok"`)
	if got := browser.waitFor(t, `location.pathname === "/bugs/view/api/2026-12-11-api-003-badge-list-loads-twice.md" && document.querySelector('form[action="/missions/drafts"]')?.["htmx-internal-data"]?.boosted`); got != "bug" {
		t.Errorf("a new bug opens without a full load: %s", got)
	}
	browser.eval(t, `setTimeout(() => document.querySelector('form[action="/missions/drafts"]').requestSubmit()); "ok"`)
	if got := browser.waitFor(t, `location.pathname === "/base" && document.querySelector('[data-region="drafts"]').textContent.includes("ready to start")`); got != "bug" {
		t.Errorf("a draft shows on Base: %s", got)
	}

	browser.open(t, server.URL+"/missions")
	browser.eval(t, `window.boardMarker = "live"; "ok"`)
	arena.snapshot.Missions[0].Title = "Send the weekly digest email"
	_ = feed.Refresh(t.Context())
	if got := browser.waitFor(t, `document.querySelector("#r-missions").innerText.includes("Send the weekly digest email")`); got != "live" {
		t.Errorf("a new snapshot swaps the mission table in place: %s", got)
	}
	arena.err = errors.New("ssh: connect to host arena: Connection refused")
	_ = feed.Refresh(t.Context())
	if got := browser.waitFor(t, `document.querySelector("#r-stale").innerText.includes("Connection refused") && document.querySelector("#r-arena").textContent.includes("stale")`); got != "live" {
		t.Errorf("a lost Arena shows as stale without a reload: %s", got)
	}
	for _, problem := range browser.takeProblems() {
		t.Errorf("during live updates: %s", problem)
	}
}

func (b *browser) waitFor(t *testing.T, condition string) string {
	t.Helper()
	return b.eval(t, `new Promise(done => { const start = Date.now(); const tick = () => {
		if (`+condition+`) return done(String(window.boardMarker));
		if (Date.now() - start > 5000) return done("timeout");
		setTimeout(tick, 50); }; tick(); })`)
}

func findChrome() string {
	if path := os.Getenv("BEYOND_CHROME"); path != "" {
		return path
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func (o *chromeOutput) Write(chunk []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.text = append(o.text, chunk[:min(len(chunk), max(0, chromeOutputCap-len(o.text)))]...)
	return len(chunk), nil
}

func (o *chromeOutput) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	return string(o.text)
}

func launch(t *testing.T, chrome string) *browser {
	t.Helper()
	toChrome, ourWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	ourRead, fromChrome, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	profile, err := os.MkdirTemp("", "beyond-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.CommandContext(t.Context(), chrome, "--headless=new", "--remote-debugging-pipe", "--no-first-run", "--no-default-browser-check",
		"--disable-gpu", "--no-sandbox", "--disable-extensions", "--user-data-dir="+profile, "about:blank")
	command.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + profile}
	command.ExtraFiles = []*os.File{toChrome, fromChrome}
	b := &browser{write: ourWrite, waiting: map[int]chan cdpMessage{}, loaded: make(chan struct{}, 16), exited: make(chan struct{})}
	command.Stdout, command.Stderr = &b.output, &b.output
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	_ = toChrome.Close()
	_ = fromChrome.Close()
	go func() {
		b.exitErr = command.Wait()
		close(b.exited)
	}()
	go b.read(ourRead)
	t.Cleanup(func() {
		_ = ourWrite.Close()
		_ = command.Process.Kill()
		<-b.exited
		_ = ourRead.Close()
		for range 20 {
			if os.RemoveAll(profile) == nil {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	})
	target := b.send(t, "", "Target.createTarget", map[string]any{"url": "about:blank"}, chromeStartLimit)
	attached := b.callBrowser(t, "Target.attachToTarget", map[string]any{"targetId": target["targetId"], "flatten": true})
	b.session, _ = attached["sessionId"].(string)
	for _, domain := range []string{"Page.enable", "Runtime.enable", "Log.enable", "Network.enable"} {
		b.call(t, domain, map[string]any{})
	}
	return b
}

func (b *browser) read(pipe *os.File) {
	reader := bufio.NewReader(pipe)
	for {
		raw, err := reader.ReadBytes(0)
		if err != nil {
			return
		}
		var message cdpMessage
		if json.Unmarshal(raw[:len(raw)-1], &message) != nil {
			continue
		}
		b.mu.Lock()
		if reply, waiting := b.waiting[message.ID]; waiting && message.ID != 0 {
			delete(b.waiting, message.ID)
			b.mu.Unlock()
			reply <- message
			continue
		}
		b.record(message)
		b.mu.Unlock()
	}
}

func (b *browser) record(message cdpMessage) {
	params := message.Params
	switch message.Method {
	case "Page.loadEventFired":
		select {
		case b.loaded <- struct{}{}:
		default:
		}
	case "Runtime.exceptionThrown":
		b.problems = append(b.problems, fmt.Sprintf("exception: %v", params["exceptionDetails"]))
	case "Runtime.consoleAPICalled":
		if params["type"] == "error" {
			b.problems = append(b.problems, fmt.Sprintf("console error: %v", params["args"]))
		}
	case "Log.entryAdded":
		entry, _ := params["entry"].(map[string]any)
		text, _ := entry["text"].(string)
		url, _ := entry["url"].(string)
		if entry["level"] == "error" && !expectedBlock(text, url) {
			b.problems = append(b.problems, fmt.Sprintf("log error: %s %s", text, url))
		}
	case "Network.responseReceived":
		response, _ := params["response"].(map[string]any)
		code, _ := response["status"].(float64)
		url, _ := response["url"].(string)
		if code >= 400 && !strings.Contains(url, "favicon") {
			b.problems = append(b.problems, fmt.Sprintf("HTTP %v for %s", code, url))
		}
	}
}

func expectedBlock(text, url string) bool {
	return strings.Contains(text, "Blocked script execution") || strings.Contains(url, "/library/raw/") || strings.Contains(url, "/reports/raw/")
}

func (b *browser) takeProblems() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	problems := b.problems
	b.problems = nil
	return problems
}

func (b *browser) send(t *testing.T, session, method string, params map[string]any, limit time.Duration) map[string]any {
	t.Helper()
	b.mu.Lock()
	b.next++
	id := b.next
	reply := make(chan cdpMessage, 1)
	b.waiting[id] = reply
	b.mu.Unlock()
	raw, err := json.Marshal(cdpMessage{ID: id, Method: method, SessionID: session, Params: params})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.write.Write(append(raw, 0)); err != nil {
		t.Fatal(err)
	}
	select {
	case message := <-reply:
		if message.Error != nil {
			t.Fatalf("%s: %v", method, message.Error)
		}
		return message.Result
	case <-b.exited:
		t.Fatalf("%s: Chrome exited: %v\nChrome output:\n%s", method, b.exitErr, b.output.String())
	case <-time.After(limit):
		t.Fatalf("%s: no answer from Chrome in %s\nChrome output:\n%s", method, limit, b.output.String())
	}
	return nil
}

func (b *browser) callBrowser(t *testing.T, method string, params map[string]any) map[string]any {
	t.Helper()
	return b.send(t, "", method, params, chromeCallLimit)
}

func (b *browser) call(t *testing.T, method string, params map[string]any) map[string]any {
	t.Helper()
	return b.send(t, b.session, method, params, chromeCallLimit)
}

func (b *browser) open(t *testing.T, url string) pageState {
	t.Helper()
	for len(b.loaded) > 0 {
		<-b.loaded
	}
	b.call(t, "Page.navigate", map[string]any{"url": url})
	select {
	case <-b.loaded:
	case <-time.After(15 * time.Second):
		t.Fatalf("%s did not load", url)
	}
	var state pageState
	if err := json.Unmarshal([]byte(b.eval(t, pageCheck)), &state); err != nil {
		t.Fatalf("%s: %v", url, err)
	}
	return state
}

func (b *browser) eval(t *testing.T, expression string) string {
	t.Helper()
	result := b.call(t, "Runtime.evaluate", map[string]any{"expression": expression, "awaitPromise": true, "returnByValue": true})
	if details, failed := result["exceptionDetails"]; failed {
		t.Fatalf("eval: %v", details)
	}
	value, _ := result["result"].(map[string]any)
	text, isText := value["value"].(string)
	if !isText {
		t.Fatalf("eval returned %v", value)
	}
	return text
}

func TestFormsWorkBeforeHtmxWiresThem(t *testing.T) {
	chrome := findChrome()
	if chrome == "" {
		t.Skip("no Chrome found; set BEYOND_CHROME or install google-chrome to run the browser check")
	}
	handler, _, _, _ := writableFixture(t)
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	browser := launch(t, chrome)
	browser.open(t, server.URL+"/bugs/view/api/2026-12-01-API-001-digest-email-never-sends.md")
	for len(browser.loaded) > 0 {
		<-browser.loaded
	}
	browser.eval(t, `window.boardMarker = "native"; const draft = document.querySelector('form[action="/missions/drafts"]'); setTimeout(() => HTMLFormElement.prototype.submit.call(draft), 0); "ok"`)
	select {
	case <-browser.loaded:
	case <-time.After(15 * time.Second):
		t.Fatal("the plain form post never loaded a page")
	}
	if got := browser.waitFor(t, `location.pathname === "/base" && document.querySelector('[data-region="drafts"]').textContent.includes("ready to start")`); got != "undefined" {
		t.Errorf("a plain form post, sent before htmx wires the form, saves the draft with a full load: %s", got)
	}
	for _, problem := range browser.takeProblems() {
		t.Errorf("plain form post: %s", problem)
	}
}
