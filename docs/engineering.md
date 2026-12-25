# Engineering rules

These rules are not optional. CI checks every rule that a tool can check.

## Toolchain

- Go 1.27 or later. Use the standard library first. The one extension is `golang.org/x/sync/errgroup`.
- Build, test and install with `GOEXPERIMENT=jsonv2`. JSON uses `encoding/json/v2` and `encoding/json/jsontext` only, never `encoding/json`.
- IDs come from the standard `uuid` package, version 7 only: `uuid.NewV7()`. Never `uuid.New()` or `uuid.NewV4()`.

## Architecture

A reconcile loop with a functional core.

```mermaid
flowchart LR
  O[Observe<br/>store, gh, clock] --> D[Decide<br/>pure]
  D --> A[Act<br/>claude, store, events]
  A --> O
```

- Each tick reads what is, not what happened. A missed event or a restart heals on the next tick.
- `engine.Decide(MissionState, Observation) []Action` is pure: no I/O, no clock, no randomness.
- Every action is idempotent. Running a tick twice does no harm.
- Interfaces live where they are used (`engine/ports.go`). Adapters are packages named after what they wrap: `claude`, `github`, `sqlite`.

## State

No implicit state. Every state is a named type.

- No `bool` fields or parameters in the core packages (`engine`, `mission`, `id`, `repo`). Two flags hide four states; name the real ones.
- No nil pointer that means something. Absence is its own variant.
- Sum types are sealed interfaces with an unexported method and a `//sumtype:decl` comment. Switches over them are exhaustive and have no `default`.
- Each state carries only the data that is valid in that state. A state that cannot exist cannot be built.

### Mission states

| State | Carries |
|---|---|
| `Queued` | since |
| `Playing` | session, run, started |
| `Waiting` | session, since, running background work |
| `WaitingCI` | session, pull request, head commit |
| `Won` | pull request, head commit |
| `AtBoss` | pull request, request |
| `Shipped` | pull request |
| `Stuck` | reason |

### Observations

| Observation | Carries |
|---|---|
| `PlayerActive` | none |
| `PlayerWaiting` | running background work |
| `PlayerExited` | run outcome |
| `NoPullRequest` | none |
| `CIPending` | pull request, head commit |
| `CIRed` | pull request, head commit, log tail |
| `CIGreen` | pull request, head commit |
| `DeadlinePassed` | at |

## Values

Parse, don't validate. Raw input becomes a type once, at the edge.

- No raw `string`, `int` or `float64` for domain values. Each has a type with a constructor (`ParseX(raw) (X, error)`) and unexported fields.
- Raw values exist only inside adapters: YAML, `gh` output, `claude` stream-json, SQL rows.
- Money is `USD`, stored as integer cents. Time is `time.Time`; deadlines are `mission.Deadline`, and a missing deadline is its own variant.
- Typed collections only: `map[id.Session]PlayerHandle`, `[]DoneWhenLine`. Never `map[string]any`, `interface{}` or `any` in domain code.

| Domain value | Type |
|---|---|
| mission file name | `mission.Slug` |
| mission row | `id.Mission` (UUIDv7) |
| claude session | `id.Session` (UUIDv7) |
| run, request, event | `id.Run`, `id.Request`, `id.Event` (UUIDv7) |
| budget | `money.USD` |
| deadline | `mission.Deadline` |
| pull request, commit | `repo.PRNumber`, `repo.CommitSHA` |
| boss level | `boss.ID` (stage 2) |

## Code layout

- One package per responsibility. A package does one job, and its name says which.
- Inside a package, one file per concept: `states.go`, `observations.go`, `decide.go`. Never one large file for a whole package. A file that grows past about 300 lines splits by concept.
- Code used by two or more packages moves into its own package, named after what it does: `deadline`, `gitref`, `retry`. Never `util`, `common`, `helpers`, `shared` or `misc`.
- Dependencies point inward: adapters import the core packages; the core imports no adapter.

## Naming

- Names say what a thing is or does, in plain words. A reader who has not seen the code understands them.
- Package names: short, lowercase, one word, a noun: `mission`, `sqlite`, `recap`.
- No stutter: `mission.Parse`, not `mission.ParseMission`; `recap.Writer`, not `recap.RecapWriter`.
- Types are nouns, functions are verbs: `Deadline`, `StartPlayer`.
- No abbreviations except the common ones: `ID`, `URL`, `PR`, `CI`, `SHA`, `USD`.
- Error values are `ErrX`; error types are `XError`.
- No two names that differ by one letter or mean nearly the same thing in one package.

## Comments

None, unless the code cannot say it: a non-obvious reason, a workaround for an external bug, or a limit set outside this repo. Then one line that says why, never what. Code is made readable by names and small functions, not by comments.

## File order

1. Types, then their constructor.
2. Exported functions and methods: the main entry points.
3. Unexported helpers, below the code that calls them, in the order they are called.

A reader starts at the top and reads down from what to how.

## Errors

- Every error that a caller can act on is typed: a sentinel `ErrX` or a struct type `XError` with typed fields.
- Wrap with `fmt.Errorf("…: %w", err)`. Check with `errors.Is` and `errors.AsType`. Never compare error strings.
- Each package returns its own error types. An adapter turns a raw error (`exec`, SQLite, YAML) into a package error at its edge.
- No `panic`, except for a programmer error found at startup.

## Requests and responses

- An operation that takes more than two inputs takes one request struct. An operation that returns more than one value returns one response struct and an error.
- Requests and responses are one level deep: typed fields only, no nested structs, no maps of structs. A nested shape is a sign that the operation does two jobs.
- The socket protocol and every `--json` output use the same flat request and response types.

## Storage

SQLite in WAL mode. One writer, many readers.

- One goroutine in `beyond serve` owns the only write connection. No other goroutine or process writes.
- One tick is one transaction: state changes, events and requests commit together or not at all.
- Every state change is compare-and-set on a row `version`. A stale write fails; it never overwrites.
- Tables are `STRICT`, with `CHECK` constraints on state tags and unique keys that stop double starts.
- Readers (board, status, recap) use a separate read-only pool.
- Player commands (`beyond boss`, `beyond bug`) send to `serve` over a Unix socket. They never open the database.

## Concurrency

- Every goroutine starts through a group. No bare `go` statements.
  - `errgroup.WithContext` for goroutines that live and die together: the first error cancels the others, and `Wait` returns it. `beyond serve` runs its tick loop, branch check and socket listener in one errgroup, and stops the writer after them.
  - `errgroup.SetLimit` for bounded fan-out inside a tick, such as checking CI for every waiting mission.
  - `sync.WaitGroup.Go` for tasks whose failure must not stop their siblings. One player's crash is recorded as its outcome; it never cancels other players.
- Every goroutine takes a `context.Context` and has one owner that waits for it.
- The root context comes from `signal.NotifyContext` for SIGINT and SIGTERM.
- Every blocking channel send or receive also selects on `ctx.Done()`.
- Only the sender closes a channel. Buffer sizes are named constants with a reason.
- Share by communicating. Where a value must be shared, use typed atomics (`atomic.Int64`, `atomic.Pointer[T]`), not a mutex around a map.
- Subprocesses use `exec.CommandContext` with `Setpgid`, a `Cancel` that sends SIGTERM to the process group, and a `WaitDelay`. No orphan `claude` or `gh` process survives the engine.
- Shutdown order: stop accepting work, signal players and wait, flush the last batch, close the database, wait for every goroutine.

## Security

Everything outside the engine is untrusted: mission files, pack files, config, `gh` output, `claude` output, CI logs, pull request text and every socket message. A player is an agent that reads untrusted text, so it is untrusted too.

### Commands

- Never start a shell. Every subprocess runs through `exec.CommandContext` with an argument list. No `sh -c`, `bash -c` or `eval`, anywhere.
- No untrusted value becomes a program name or a flag. Values that reach `git` or `gh` come after `--`, or are parsed types that cannot start with `-`.
- Boss-level commands are fixed argument lists from your pack. Players fill typed parameters only. See [packs](packs.md#boss-levels).
- `recap.command` is an argument list in config, never a shell string.

### Input

- Every input has a size limit, read through `io.LimitReader`: mission files, config, `gh` output, `claude` stream-json lines, CI log tails and socket messages.
- Decoding of our own formats is strict: unknown fields, duplicate keys, anchors, aliases and custom tags are errors. Output of outside tools (`claude`, `gh`) changes between versions, so adapters decode only the fields they use and parse each one into its type.
- Every value is parsed into its type at the edge. Parse failures are typed errors; nothing is half-accepted.
- Every parser has a fuzz test.

### Files

- All file access under the base repo, worktrees and the state folder goes through `os.Root`, so no path escapes its folder.
- Mission slugs, branch names and pack paths are parsed types. A `..`, an absolute path or a leading `-` is rejected.
- The state folder is `0700`; the database, its WAL files and the socket are `0600`. Read-only commands never create the database.

### Players

- Each player runs in its own user and PID namespace. When the player exits, or `serve` dies, the kernel kills every process in it, including ones that called `setsid`.
- Players share the arena user, so the namespace bounds process lifetime and identity, not file access. The arena itself is the sandbox.
- `serve` refuses to start if it cannot create the namespace. There is no unisolated fallback.
- This needs no root and no AppArmor rule, including on Ubuntu with `apparmor_restrict_unprivileged_userns=1`. That setting removes privileges inside new namespaces; the engine needs none there, and it writes the ID map from the parent.

### The socket

- The Unix socket lives in the state folder. `serve` checks the peer's user id (`SO_PEERCRED`) and refuses any other user.
- `serve` tells players from you by the caller's PID namespace, which a player cannot leave. Players cannot `start` missions.
- Each player gets a random run token in its environment. A `bug` request must carry it and come from that player's namespace, so a stolen token is useless.
- One bug report per run.
- At most 16 connections are served at once; the rest wait in the kernel queue. An `accept` error backs off and retries, and never stops `serve`.
- One JSON request per connection, with a size limit and a read deadline. The answer is one JSON value, except for `subscribe`.
- `subscribe` keeps its connection open and sends one event per line. At most 16 streams are open, and they do not count against the 16 connections. A reader that takes nothing for 10 seconds is dropped; it resumes after its last event id.
- Players cannot read the event stream or report pushes.

### Secrets

- The engine holds no tokens. `claude`, `gh` and `git` use their own logins.
- Players get an explicit environment allow-list, never the engine's full environment.
- Logs, events and the recap never contain environment values, tokens or socket run tokens.

### Output

- Text from players, CI logs and pull requests is stripped of terminal control characters before it reaches a terminal, so it cannot move the cursor, change the title or hide lines.
- Untrusted text placed in a prompt is fenced and labelled as data.

### SQL

- Parameters only. No SQL is ever built from strings.

### Dependencies

- As few as possible. `govulncheck` and `gosec` run in CI.

## Testing

- `engine.Decide` is table-tested: every state against every observation.
- Time-based behaviour uses `testing/synctest`. No `time.Sleep` in tests.
- Tests use `t.Context()`.
- Every package test checks the `goroutineleak` profile is empty at the end.
- Adapters get one integration test each: `claude` against `testdata/fakeclaude`, `sqlite` against a temporary file, `github` against recorded `gh` output.

## CI gate

- `go test -race ./...`
- `go vet ./...`
- `govulncheck ./...` (`make vuln`); `gosec` runs inside golangci-lint
- golangci-lint: `gochecksumtype` (exhaustive sum-type switches), `exhaustive` (enum switches), `contextcheck`, `depguard` (bans `encoding/json`), `forbidigo` (bans `uuid.New`, `uuid.NewV4`).
- `tools/beyondlint`, a small `go/analysis` pass for what linters cannot see: bare `go` statements, `bool` fields and parameters in `engine` and `types`, and `any`, `interface{}` or `map[string]any` in domain code.
