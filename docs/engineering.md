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

- No `bool` fields or parameters in `engine` and `types`. Two flags hide four states; name the real ones.
- No nil pointer that means something. Absence is its own variant.
- Sum types are sealed interfaces with an unexported method and a `//sumtype:decl` comment. Switches over them are exhaustive and have no `default`.
- Each state carries only the data that is valid in that state. A state that cannot exist cannot be built.

### Mission states

| State | Carries |
|---|---|
| `Queued` | since |
| `Playing` | session, run, started |
| `WaitingCI` | session, pull request, head commit |
| `Checkpoint` | pull request, head commit, lives |
| `Won` | pull request |
| `AtBoss` | pull request, request |
| `Shipped` | pull request |
| `Failed` | pull request, unmet done-when lines |
| `Stuck` | reason |

### Observations

| Observation | Carries |
|---|---|
| `PlayerActive` | none |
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
- Money is `USD`, stored as integer cents. Time is `Instant` and `Deadline`, always zoned.
- Typed collections only: `map[SessionID]PlayerHandle`, `[]DoneWhenLine`. Never `map[string]any`, `interface{}` or `any` in domain code.

| Domain value | Type |
|---|---|
| mission file name | `MissionSlug` |
| mission row | `MissionKey` (UUIDv7) |
| claude session | `SessionID` (UUIDv7) |
| run, request, event | `RunID`, `RequestID`, `EventID` (UUIDv7) |
| retries | `Lives` (`Use()` returns `LivesLeft` or `OutOfLives`) |
| budget | `USD` |
| deadline | `Deadline` |
| pull request, commit | `PRNumber`, `CommitSHA` |
| boss level | `BossID` |

## Code layout

- One package per responsibility. A package does one job, and its name says which.
- Inside a package, one file per concept: `states.go`, `observations.go`, `decide.go`. Never one large file for a whole package. A file that grows past about 300 lines splits by concept.
- Code used by two or more packages moves into its own package, named after what it does: `deadline`, `gitref`, `retry`. Never `util`, `common`, `helpers`, `shared` or `misc`.
- Dependencies point inward: adapters import `engine` and `types`; `engine` and `types` import no adapter.

## Naming

- Names say what a thing is or does, in plain words. A reader who has not seen the code understands them.
- Package names: short, lowercase, one word, a noun: `mission`, `sqlite`, `recap`.
- No stutter: `mission.Parse`, not `mission.ParseMission`; `recap.Writer`, not `recap.RecapWriter`.
- Types are nouns, functions are verbs: `Lives`, `UseLife`, `StartPlayer`.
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
  - `errgroup.WithContext` for goroutines that live and die together: the first error cancels the others, and `Wait` returns it. `beyond serve` runs its tick loop, writer and socket listener in one errgroup.
  - `errgroup.SetLimit` for bounded fan-out inside a tick, such as checking CI for every waiting mission.
  - `sync.WaitGroup.Go` for tasks whose failure must not stop their siblings. One player's crash is recorded as its outcome; it never cancels other players.
- Every goroutine takes a `context.Context` and has one owner that waits for it.
- The root context comes from `signal.NotifyContext` for SIGINT and SIGTERM.
- Every blocking channel send or receive also selects on `ctx.Done()`.
- Only the sender closes a channel. Buffer sizes are named constants with a reason.
- Share by communicating. Where a value must be shared, use typed atomics (`atomic.Int64`, `atomic.Pointer[T]`), not a mutex around a map.
- Subprocesses use `exec.CommandContext` with `Setpgid`, a `Cancel` that sends SIGTERM to the process group, and a `WaitDelay`. No orphan `claude` or `gh` process survives the engine.
- Shutdown order: stop accepting work, signal players and wait, flush the last batch, close the database, wait for every goroutine.

## Testing

- `engine.Decide` is table-tested: every state against every observation.
- Time-based behaviour uses `testing/synctest`. No `time.Sleep` in tests.
- Tests use `t.Context()`.
- Every package test checks the `goroutineleak` profile is empty at the end.
- Adapters get one integration test each: `claude` against `testdata/fakeclaude`, `sqlite` against a temporary file, `github` against recorded `gh` output.

## CI gate

- `go test -race ./...`
- `go vet ./...`
- golangci-lint: `gochecksumtype` (exhaustive sum-type switches), `exhaustive` (enum switches), `contextcheck`, `depguard` (bans `encoding/json`), `forbidigo` (bans `uuid.New`, `uuid.NewV4`).
- `tools/beyondlint`, a small `go/analysis` pass for what linters cannot see: bare `go` statements, `bool` fields and parameters in `engine` and `types`, and `any`, `interface{}` or `map[string]any` in domain code.
