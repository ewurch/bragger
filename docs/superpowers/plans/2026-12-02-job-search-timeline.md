# Job-search timeline Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make bragger safe and useful for an active job search: no silent data loss, agents write only through the CLI, each application keeps a dated timeline, and quiet applications auto-close as `no-response`.

**Architecture:** One generic, strict, atomic JSONL reader/writer serves both data files. Timeline, status rules and auto-close live in `internal/models` as pure functions over `Application`; the CLI wires them in (`--json` output, `note` command, auto-close before app commands, migration inside `bragger upgrade`, a hard version gate).

**Tech Stack:** Go 1.23, standard library only. Tests: `go test`; CLI tests build the binary (`cmd/bragger/main_test.go`).

**Spec:** `docs/superpowers/specs/2026-12-02-job-search-timeline-design.md`

## Global Constraints

- Go 1.23, standard library only: go.mod gets no `require`.
- No personal data anywhere: tests and fixtures use invented companies, people and notes. The repo is public.
- JSON field names, exactly: `history`, `at`, `status`, `auto`, `note`. Legacy `notes` stays readable only for migration.
- Statuses, exactly: `applied`, `interviewing`, `rejected`, `offer`, `withdrawn`, `no-response`.
- Auto-close threshold: a fixed 30 days (`models.QuietAfter = 30 * 24 * time.Hour`). No flag, setting or environment variable.
- Only `applied` auto-closes. `interviewing` is never changed by bragger.
- Notices and errors for `--json` commands go to stderr; stdout carries only JSON.
- `templates.Version` becomes `"0.5.0"` (Task 4).
- Every task ends with `go test ./...` and `go vet ./...` passing, then one commit. Commit messages follow the repo's `feat:`/`fix:`/`docs:` style and end with `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.
- Never run against, copy into the repo, or commit a real workspace.

## Review Focus

1. **A workspace older than `.bragger/` (only `applications.jsonl` with old `notes`).** Load says to run `bragger upgrade`; `upgrade` says to run `init`; `init` writes the current version. `upgrade` must still migrate, so migration runs whatever the version. Test: Task 4 `TestCLIUpgradeMigratesWhenVersionCurrent`.
2. **Note text with newlines, quotes and non-ASCII must survive migration byte for byte.** Test: Task 4 `TestMigrateLegacyPreservesText`.
3. **Setting the status an application already has** (`update --status applied` on an applied one) must not add a timeline entry. Test: Task 3 `TestSetStatusSameStatusNoEvent`.
4. **A record with no `updated_at`** (hand-made or very old). Auto-close falls back to `date_applied`, and skips the record if that doesn't parse either. Test: Task 5 `TestAutoCloseZeroUpdatedAt`.
5. **`--json` edge cases agents will hit:** `list --json` with no applications prints `[]` (not `null`); `stats --json` with no applications prints rates of 0, because `json.Marshal` fails on NaN; `show` accepts `--json` before or after the id. Tests: Task 2 `TestCLIJSONEmpty`, `TestCLIShowJSONFlagOrder`.

---

### Task 1: Strict, atomic JSONL storage

**Files:**
- Create: `internal/storage/jsonlfile.go`
- Create: `internal/storage/jsonlfile_test.go`
- Modify: `internal/storage/jsonl.go` (`Load`, `Save`)
- Modify: `internal/storage/knowledge.go` (`Load`, `Save`)
- Test: `cmd/bragger/main_test.go` (new `TestCLIRefusesMalformedLine`)

**Interfaces:**
- Produces: `func readJSONL[T any](path string, check func(*T) error) ([]*T, error)`. A missing file gives an empty slice and nil. Blank lines are skipped. Each non-blank line is decoded with `DisallowUnknownFields`. `check` may be nil. Every error names the file's base name and the 1-based line number.
- Produces: `func writeJSONL[T any](path string, items []*T) error`. Writes a temp file in the same directory (`os.CreateTemp(dir, base+".tmp-*")`), checks every write, flushes, syncs and closes, sets mode 0644, and renames it over `path`. On any error it removes the temp file and leaves `path` untouched.
- `Storage.Load/Save` and `KBStorage.Load/Save` become thin calls to these (applications pass `nil` as `check` until Task 3; the KB always passes `nil`).

- [ ] **Step 1: Write the failing tests** in `internal/storage/jsonlfile_test.go`, using a local `type item struct { ID string `json:"id"`; V any `json:"v,omitempty"` }`:

```go
func TestReadJSONLMissingFile(t *testing.T)      // nil error, len 0
func TestReadJSONLSkipsBlankLines(t *testing.T)  // "{\"id\":\"a\"}\n\n{\"id\":\"b\"}\n" -> 2 items
func TestReadJSONLMalformedLine(t *testing.T)    // line 3 is {"id":"c",} -> err contains "line 3" and "invalid JSON"
func TestReadJSONLUnknownField(t *testing.T)     // {"id":"a","extra":1} -> err contains "line 1" and `unknown field "extra"`
                                                  //   and "written by a different bragger version or edited by hand"
func TestReadJSONLCheckError(t *testing.T)       // check fails on id "b" (line 2) -> err contains "line 2" and the check's message
func TestWriteJSONLKeepsOriginalOnError(t *testing.T) // write valid file; writeJSONL with V: make(chan int) -> error;
                                                  //   file bytes unchanged; os.ReadDir shows no "*.tmp-*" files
func TestWriteJSONLRoundTrip(t *testing.T)       // write 2 items, read back equal; file mode 0644
```

In `cmd/bragger/main_test.go`, `TestCLIRefusesMalformedLine` adds two apps, appends `{"id":"app-hand0001","company":"Hand","role":"Z","status":"applied",}` to `applications.jsonl` and saves the file's bytes. Then it checks three things:
- `list` exits non-zero with output containing `line 3`.
- `show <first-id>` and `update <first-id> --status interviewing` exit non-zero with output containing `line 3`, not "not found".
- The file's bytes are unchanged.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./internal/storage/ ./cmd/bragger/ -run 'JSONL|Malformed'`
Expected: FAIL (`readJSONL` undefined; the CLI test sees the line dropped)

- [ ] **Step 3: Implement `readJSONL` and `writeJSONL` in `internal/storage/jsonlfile.go`.** Keep the current 10 MB `bufio.Scanner` buffer. Decode each line with `json.NewDecoder(bytes.NewReader(line))` plus `DisallowUnknownFields()`. Use this error copy:
  - `<file> line <n>: invalid JSON (<decoder error>). Fix or remove that line; bragger will not read or save the file until then.`
  - `<file> line <n>: unknown field "<name>". It was written by a different bragger version or edited by hand. Fix or remove that line.` (Parse the name from the decoder's `json: unknown field "x"` error.)
  - `<file> line <n>: <check error>`

- [ ] **Step 4: Point `Storage.Load/Save` and `KBStorage.Load/Save` at the helpers**, and delete their scanner and `os.Create` code. Where commands call `Get`/`Update`/`Remove` (`cmdShow`, `cmdUpdate`, `cmdRemove` and the KB's `update`/`remove`), print "not found" only when `errors.Is(err, os.ErrNotExist)`; any other error is printed as is, with exit 1.

- [ ] **Step 5: Run all tests**

Run: `go test ./... && go vet ./...`
Expected: PASS

- [ ] **Step 6: Commit**: `fix: refuse malformed JSONL lines and save atomically`

---

### Task 2: `--json` output; the CLI is the only writer

**Files:**
- Create: `cmd/bragger/args.go`
- Modify: `cmd/bragger/main.go` (`main` dispatch for `list`/`show`/`stats`, `cmdList`, `cmdShow`, `cmdStats`, `printUsage`)
- Modify: `cmd/bragger/kb.go` (`cmdKBShow`, `printKBUsage`)
- Modify: `templates/skills/applications/SKILL.md`, `templates/skills/candidate-kb/SKILL.md`, `templates/AGENTS.md`, `README.md`
- Test: `cmd/bragger/main_test.go`

**Interfaces:**
- Produces: `func parseIDArgs(fs *flag.FlagSet, args []string) (string, error)` in `args.go`. It accepts the id before or after the flags: if `args[0]` doesn't start with `-`, that's the id and the rest are parsed; otherwise it parses everything and takes `fs.Arg(0)`. It returns an error when there is no id. Task 3 reuses it for `note`.
- Produces: `type appStats struct { Total int `json:"total"`; ByStatus map[string]int `json:"by_status"`; ByMonth map[string]int `json:"by_month"`; ResponseRate float64 `json:"response_rate"`; InterviewRate float64 `json:"interview_rate"`; OfferRate float64 `json:"offer_rate"` }` and `func computeStats(apps []*models.Application) appStats`. `ByStatus` has a key for every valid status, including zeros. `ByMonth` covers the last 6 months that have applications. Rates are percentages from 0 to 100, and 0 when `Total == 0`. The text `stats` renders from this struct; Task 5 extends it with the new statuses.
- Produces, in the test file: `func runAppSplit(t *testing.T, workDir string, args ...string) (stdout, stderr string, err error)`.

- [ ] **Step 1: Write the failing tests**

```go
func TestCLIJSONEmpty(t *testing.T)        // list --json stdout == "[]\n"; stats --json parses, total 0, response_rate 0
func TestCLIListJSON(t *testing.T)         // 2 adds; list --json unmarshals into []models.Application, len 2, ids match
func TestCLIShowJSONFlagOrder(t *testing.T) // show <id> --json and show --json <id> both unmarshal to the same ID
func TestCLIStatsJSON(t *testing.T)        // 1 applied + 1 interviewing: total 2, by_status["interviewing"] 1, response_rate 50
func TestCLIKBShowJSON(t *testing.T)       // add 1 profile + 1 context entry; kb show --json len 2; kb show profile --json len 1
```

All of them read stdout through `runAppSplit` and require stdout to be valid JSON.

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./cmd/bragger/ -run JSON`
Expected: FAIL (flag provided but not defined: -json)

- [ ] **Step 3: Implement `parseIDArgs`, then `--json` on `list`, `show`, `stats` and `kb show`.** Print with `json.MarshalIndent(v, "", "  ")` and a trailing newline. `list` prints a non-nil slice. In `--json` mode every error goes to stderr. `kb show` keeps its positional filter (`profile`, `context` or a category), which can come before or after `--json`. Existing text output stays byte-identical.

- [ ] **Step 4: Update the docs.**
  - **Applications skill:** delete "Implementation Notes" (reading the file, writing it with the Write tool, ID generation) and steps 4–7 of "Add Application". Agents read with `bragger list --json` / `bragger show <id> --json` and change data only with `bragger` commands. Add the rule: "Never edit `applications.jsonl` or `candidate-kb.jsonl` directly. bragger refuses to read a file with a malformed line."
  - **candidate-kb skill:** the same rule next to "Storage Location", and `bragger kb show --json`.
  - **AGENTS.md:** the rule plus the `--json` commands in the quick reference.
  - **README and `printUsage`/`printKBUsage`:** document `--json`.

- [ ] **Step 5: Run all tests**

Run: `go test ./... && go vet ./...`
Expected: PASS

- [ ] **Step 6: Commit**: `feat: add --json output and make the CLI the only writer`

---

### Task 3: Timeline per application

**Files:**
- Modify: `internal/models/application.go`
- Modify: `internal/models/application_test.go`
- Modify: `internal/storage/jsonl.go` (`Load` passes a check)
- Modify: `cmd/bragger/main.go` (`appFlags.applyToApplication`, `cmdAdd`, `cmdUpdate`, `cmdShow`, dispatch for `note`, `printUsage`)
- Modify: `templates/skills/applications/SKILL.md`, `templates/AGENTS.md`, `README.md`
- Test: `cmd/bragger/main_test.go`, `internal/storage/jsonl_test.go`

**Interfaces:**
- Produces in `models`:
  - `type Event struct { At time.Time `json:"at"`; Status Status `json:"status,omitempty"`; Auto bool `json:"auto,omitempty"`; Note string `json:"note,omitempty"` }`
  - `Application.History []Event `json:"history,omitempty"``. `Application.Notes` stays, documented as legacy and read only for migration (Task 4).
  - `func (a *Application) SetStatus(s Status, at time.Time, auto bool)` appends a status event and sets `a.Status` only when `s != a.Status`.
  - `func (a *Application) AddNote(text string, at time.Time)` appends a note event.
  - `func (a *Application) Validate() error` checks two things. Non-empty `Notes` gives `old "notes" field. Run 'bragger upgrade' to move notes into the timeline.` A `Status` different from the last status event (or from `applied` when there is none) gives `status "<s>" does not match the timeline (last status: "<t>"). Fix that line by hand.`
- `Storage.Load` passes `func(a *models.Application) error { return a.Validate() }` to `readJSONL`.
- `func (f *appFlags) applyToApplication(app *models.Application, now time.Time) error` routes `--status` through `SetStatus(…, now, false)` and `--notes` through `AddNote(…, now)`. `--date` sets only `DateApplied`. `cmdUpdate` applies the flags inside the `store.Update` callback, replacing the field-by-field copy.

- [ ] **Step 1: Write the failing tests**

```go
// internal/models/application_test.go
func TestSetStatusAppendsEvent(t *testing.T)     // applied -> interviewing at T: Status interviewing, History == [{At:T, Status:"interviewing"}]
func TestSetStatusSameStatusNoEvent(t *testing.T) // applied -> applied: History empty
func TestAddNote(t *testing.T)                    // two notes append in order with their times
func TestValidate(t *testing.T)                   // table: no history+applied ok; history ending interviewing+Status interviewing ok;
                                                  //   no history+offer -> "does not match"; Notes "x" -> `old "notes" field` and "bragger upgrade"
// internal/storage/jsonl_test.go
func TestStorageLoadRefusesStatusMismatch(t *testing.T) // raw line 2 {"id":"app-b","company":"C","role":"R","status":"offer","date_applied":"2026-01-02"} -> err contains "line 2"
// cmd/bragger/main_test.go
func TestCLINoteAppends(t *testing.T)    // note <id> First; note <id> Second words here; show has "Timeline:", "note: First" before "note: Second words here"
func TestCLINotesFlagAppends(t *testing.T) // update --notes A then --notes B: both in show
func TestCLIBackfillTimeline(t *testing.T) // add --date 2025-01-15 --status interviewing: show line "2025-01-15  applied",
                                           //   then "<today>  interviewing"; show --json history len 1
func TestCLIUpdateDateNoEvent(t *testing.T) // update --date 2025-02-01: show --json date_applied "2025-02-01", history len unchanged
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./... -run 'SetStatus|AddNote|Validate|Mismatch|Note|Backfill|UpdateDate'`
Expected: FAIL (`SetStatus` undefined; `note` is an unknown command)

- [ ] **Step 3: Implement the model methods** in `application.go`.

- [ ] **Step 4: Wire the CLI.**
  - `bragger note <id> <text...>`: uses `parseIDArgs` and joins the remaining args with spaces. An empty text is an error. It saves through `store.Update` and prints `Note added to <id>.`
  - `cmdAdd`: a non-`applied` `--status` goes through `SetStatus` dated now, and `--notes` through `AddNote`. In interactive mode, "Notes (optional)" becomes a note.
  - Interactive `cmdUpdate`: the status prompt goes through `SetStatus`, and "New notes" becomes `Add a note [enter to skip]:` going through `AddNote`.
  - `cmdShow`: replace the `Notes:` line with a `Timeline:` section. The first line is `<date_applied>  applied`, followed by one line per event (`2006-01-02` date, two spaces): `<status>`, `<status> (auto: no change in 30 days)` when `Auto`, or `note: <text>`.

- [ ] **Step 5: Update the docs.** In the applications skill, the data model gets `history` instead of `notes`, plus `bragger note`, the rule that `--notes` appends, and the fact that notes are never edited (a correction is a new note). Add `bragger note <id> "text"` to the AGENTS.md quick reference and to the README commands table. In `printUsage`, add `note` and change `--notes` to "Add a note (appends to the timeline)".

- [ ] **Step 6: Run all tests**

Run: `go test ./... && go vet ./...`
Expected: PASS (existing "update notes" tests still find the text, now in the timeline)

- [ ] **Step 7: Commit**: `feat: record status changes and notes in a per-application timeline`

---

### Task 4: Migration in `bragger upgrade`, and a hard version gate

**Files:**
- Modify: `internal/models/application.go`, `internal/models/application_test.go`
- Modify: `internal/storage/jsonl.go`, `internal/storage/jsonl_test.go`
- Modify: `cmd/bragger/init.go` (`cmdUpgrade`)
- Modify: `cmd/bragger/main.go` (replace `checkAndWarnOutdatedWorkspace`)
- Modify: `templates/embed.go` (`Version = "0.5.0"`), `README.md`
- Test: `cmd/bragger/main_test.go`

**Interfaces:**
- Consumes: `Event`, `SetStatus`, `AddNote`, and `Validate` (Task 3); `readJSONL`/`writeJSONL` (Task 1).
- Produces: `func (a *Application) MigrateLegacy() bool`. If `Notes != ""`, it appends a note event with that exact text at `UpdatedAt`, then clears `Notes`. Then, if `Status` differs from the timeline's last status (or from `applied` when there is none), it appends a status event at `UpdatedAt`. It never changes `UpdatedAt`, and returns whether anything changed.
- Produces: `func (s *Storage) MigrateToTimeline(backupPath string) (int, error)`. It reads with a nil check and runs `MigrateLegacy` on each record. If none changed, it returns 0 and touches nothing. Otherwise it copies the original file's bytes to `backupPath` (creating parent directories) and writes the migrated records with `writeJSONL`. It returns the count of changed records.
- Produces: `func requireCurrentWorkspace()` in `main.go`. Skipped for `init`, `upgrade`, `version` and `help`. If `.bragger/version` exists and differs from `templates.Version`, it prints this to stderr and exits 1: `This workspace was set up by bragger v<old>; this is v<new>. Run 'bragger upgrade' first: it updates the agent skills and AGENTS.md and moves notes into each application's timeline (applications.jsonl is backed up first).` With no version file, it does nothing. `BRAGGER_NO_UPGRADE_NOTICE` and the old soft notice are deleted.

- [ ] **Step 1: Write the failing tests**

```go
// internal/models/application_test.go
func TestMigrateLegacy(t *testing.T)              // Notes "Referral", Status offer, UpdatedAt T -> true; History [{T, Note:"Referral"},{T, Status:offer}];
                                                   //   Notes ""; UpdatedAt == T; Validate() nil; second call false
func TestMigrateLegacyNothingToDo(t *testing.T)   // applied, no notes -> false, History empty
func TestMigrateLegacyPreservesText(t *testing.T) // Notes "line one\nsaid \"great\" — ok ✓" kept byte for byte through
                                                   //   MigrateLegacy + writeJSONL + readJSONL
// internal/storage/jsonl_test.go
func TestMigrateToTimelineBackup(t *testing.T)    // raw v0.4 lines; returns 2; backup bytes == original bytes; Load() succeeds
func TestMigrateToTimelineNoop(t *testing.T)      // already-migrated file: returns 0; no backup file; file mtime unchanged
// cmd/bragger/main_test.go (helper: writeWorkspace(t, dir, version, appsJSONL string))
func TestCLIVersionGate(t *testing.T)             // version "0.4.0": list exits non-zero, output contains "Run 'bragger upgrade' first";
                                                   //   version, help still succeed
func TestCLIUpgradeMigrates(t *testing.T)         // version "0.4.0" + 2 raw v0.4 records (one with notes + interviewing):
                                                   //   upgrade succeeds, output mentions 2 applications and the backup path;
                                                   //   .bragger/backup/0.4.0/applications.jsonl == original bytes;
                                                   //   show --json: history has the note text and an interviewing event,
                                                   //   updated_at unchanged; .bragger/version == "0.5.0"; list succeeds
func TestCLIUpgradeMigratesWhenVersionCurrent(t *testing.T) // version == templates.Version + a record with notes:
                                                   //   upgrade migrates it and still says the workspace is at the latest version
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./... -run 'Migrate|VersionGate|Upgrade'`
Expected: FAIL (`MigrateLegacy` undefined; `list` succeeds under the old version)

- [ ] **Step 3: Implement `MigrateLegacy`, `MigrateToTimeline` and `requireCurrentWorkspace`**, and set `Version = "0.5.0"`.

- [ ] **Step 4: Restructure `cmdUpgrade`.** First check that `.bragger/` exists, as today. Read the current version, then call `MigrateToTimeline(".bragger/backup/<current>/applications.jsonl")`. When the count is above 0, print `Moved notes and statuses into the timeline for <n> application(s). Backup: <path>`. Then, if the version already matches, print the existing "already at version" line and return; otherwise refresh the templates as today.

- [ ] **Step 5: Update the docs.** Add an "Upgrading" section to the README. After installing a new bragger, run `bragger upgrade` once in each workspace; other commands stop until you do. Use the same bragger version on every machine that opens a workspace, because v0.4.0 and older drop the timeline when they save.

- [ ] **Step 6: Run all tests**

Run: `go test ./... && go vet ./...`
Expected: PASS

- [ ] **Step 7: Commit**: `feat: migrate notes into the timeline during upgrade and require upgraded workspaces`

---

### Task 5: New statuses and auto-close

**Files:**
- Modify: `internal/models/application.go`, `internal/models/application_test.go`
- Create: `cmd/bragger/autoclose.go`
- Modify: `cmd/bragger/main.go` (dispatch, `cmdList`, `computeStats` and text `stats`, status validation copy, interactive prompt, `printUsage`)
- Modify: `templates/skills/applications/SKILL.md`, `templates/AGENTS.md`, `README.md`
- Test: `cmd/bragger/main_test.go`

**Interfaces:**
- Consumes: `SetStatus` (Task 3), `computeStats` and `runAppSplit` (Task 2).
- Produces in `models`:
  - `StatusWithdrawn Status = "withdrawn"`, `StatusNoResponse Status = "no-response"`, accepted by `IsValid`.
  - `var AllStatuses = []Status{StatusApplied, StatusInterviewing, StatusRejected, StatusOffer, StatusWithdrawn, StatusNoResponse}`, used for validation messages, stats rows and the interactive prompt.
  - `const QuietAfter = 30 * 24 * time.Hour`
  - `func (a *Application) lastChange() (time.Time, bool)` returns `UpdatedAt`; when that is zero, `DateApplied` parsed as `2006-01-02` in local time; when that fails too, false.
  - `func AutoClose(apps []*Application, now time.Time) []*Application`. For each `applied` app with `now.Sub(lastChange) >= QuietAfter`, it calls `SetStatus(StatusNoResponse, now, true)` and sets `UpdatedAt = now`. It returns the closed apps in input order.
  - `func (a *Application) QuietDays(now time.Time) int` returns whole days since the last change, for `interviewing` apps at or over the threshold, and 0 otherwise.
- Produces in `cmd/bragger/autoclose.go`: `func runAutoClose(store *storage.Storage, now time.Time) error`. It loads, calls `AutoClose`, saves once if anything closed, and writes the notice to stderr. `main` calls it before `add`, `list`, `show`, `update`, `remove`, `stats` and `note`; on error it prints the error to stderr and exits 1.

Notice copy, exactly ("application"/"applications" by count):

```
Closed 3 applications as no-response (no change in 30+ days): app-1a2b3c4d, app-5e6f7a8b, app-9c0d1e2f
  Got a late reply? bragger update <id> --status interviewing
```

- [ ] **Step 1: Write the failing tests**

```go
// internal/models/application_test.go
func TestAutoClose(t *testing.T)            // now N. applied at N-30d: closed, Status no-response, last event {At:N, Status:no-response, Auto:true},
                                             //   UpdatedAt N. applied at N-29d: untouched. interviewing at N-60d and rejected at N-60d: untouched
func TestAutoCloseZeroUpdatedAt(t *testing.T) // zero UpdatedAt + DateApplied 60 days before N: closed; zero UpdatedAt + DateApplied "bad": untouched
func TestQuietDays(t *testing.T)            // interviewing N-45d -> 45; interviewing N-10d -> 0; applied N-45d -> 0
func TestStatusIsValidNew(t *testing.T)     // "withdrawn", "no-response" valid; "ghosted" invalid
// cmd/bragger/main_test.go (records written as raw v0.5 JSON with old updated_at values; no .bragger dir)
func TestCLIAutoClose(t *testing.T)
//   applied updated 40 days ago + interviewing updated 45 days ago.
//   list --json: stderr has "Closed 1 application as no-response (no change in 30+ days): <id>"
//     and "Got a late reply? bragger update <id> --status interviewing"; stdout is JSON with that app as no-response.
//   list (text): "interviewing (quiet 45d)". A second list prints no "Closed" notice.
//   update <id> --status interviewing; show: "no-response (auto: no change in 30 days)" then "interviewing".
//   stats: rows for "withdrawn:" and "no-response:".
func TestCLIInvalidStatusListsAll(t *testing.T) // --status ghosted: output lists all six statuses
```

- [ ] **Step 2: Run the tests to verify they fail**

Run: `go test ./... -run 'AutoClose|QuietDays|IsValidNew|ListsAll'`
Expected: FAIL (`AutoClose` undefined)

- [ ] **Step 3: Implement the model parts**, then `runAutoClose` and its call in `main` after `requireCurrentWorkspace`.

- [ ] **Step 4: Update the commands.** `cmdList` shows the status column as `interviewing (quiet <n>d)` when `QuietDays > 0`, and `--json` keeps the plain status. `computeStats` and the text `stats` cover all six statuses: a response still means interviewing, rejected or offer. The `--status` validation message and the interactive prompt are built from `AllStatuses`.

- [ ] **Step 5: Update the docs.** In the applications skill: the statuses table with `withdrawn` (you pulled out) and `no-response`; auto-close (an `applied` application with no change for 30 days becomes `no-response`, and a late reply is a normal `update --status`); and that `interviewing` is never auto-closed. Update the statuses in AGENTS.md, the README and `printUsage` to match.

- [ ] **Step 6: Run all tests**

Run: `go test ./... && go vet ./...`
Expected: PASS

- [ ] **Step 7: Commit**: `feat: add withdrawn and no-response statuses and auto-close quiet applications`

---

### Task 6: End-to-end check on a throwaway workspace copy (no commit)

- [ ] **Step 1: Build:** `go build -o "$SCRATCH/bragger" ./cmd/bragger`. `$SCRATCH` is the session scratchpad and must be outside the repo.
- [ ] **Step 2: Copy a real v0.4.0 workspace** (the owner names it) to `$SCRATCH/ws-copy`. Never the original, never into the repo.
- [ ] **Step 3: In the copy, run the following and record the output:**
  - `bragger list` must stop and say to upgrade.
  - `bragger upgrade` prints the migrated count and the backup path.
  - `bragger list` prints the auto-close notice for quiet `applied` apps.
  - `bragger list --json | jq length` must equal the original line count.
  - `bragger show <an id that had notes>` shows the old notes text in the timeline.
- [ ] **Step 4: Check:** `diff <(jq -r .notes .bragger/backup/0.4.0/applications.jsonl | sort) <(jq -r '.history[]? | .note // empty' applications.jsonl | sort)` shows every old note carried over exactly. Records whose notes were empty print an empty line in the first list only, which is expected.
- [ ] **Step 5: Report** what was verified, without personal content (counts and messages only), and delete `$SCRATCH/ws-copy`.
