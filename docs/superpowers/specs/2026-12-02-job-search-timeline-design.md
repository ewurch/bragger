# Bragger catch-up with beads: safe saves, CLI-only writes, application timeline, auto-close

Date: 2026-12-02
Status: design, awaiting approval

## Intent

Bragger was built in December 2025 on the mechanics of
[beads](https://github.com/steveyegge/beads) v0.35: a JSONL file as the
database, a CLI that agents drive, and agent instructions written into the
workspace. Beads has shipped about 115 releases since then. This design
adopts the parts of that work that fit bragger, for one purpose: **bragger
serves an active job search, so it has to be reliable and useful day to
day.** It must never lose data, it must keep the story of each application,
and applications that never hear back must stop looking open.

## Beads since v0.35: what fits

The biggest change in beads is one bragger should *not* follow. Beads
replaced JSONL-as-database with Dolt (v0.50, Feb 2026), built and then
removed JSONL sync and merge features, and now treats JSONL only as an
export. Beads did that because many agents write to it at once, across
machines and branches. Bragger has one writer and a few records a month, so
JSONL stays.

| Beads change | Bragger today | Decision |
|---|---|---|
| `bd note` appends to notes (v0.62); overwriting notes needs `--force` (1.4 rc) | `--notes` replaces the notes | Adopt: notes become timeline entries (Part 3) |
| Audit log of status changes (v0.62), events journal, `bd history` | Only `updated_at` | Adopt: status changes become timeline entries (Part 3) |
| Consistent `--json` output, `[]` for empty, `--stdin` | No `--json`; the applications skill tells agents to rewrite `applications.jsonl` directly | Adopt `--json`; the CLI becomes the only writer (Part 2) |
| `bd stale`; dated deferrals that wake on the next read | Nothing marks applications that never hear back | Adopt as auto-close (Part 4) |
| Custom statuses with categories (v0.62) | Four fixed statuses | Adopt the idea, not the mechanism: two new fixed statuses (Part 4) |
| Refuse rather than guess: schema version guard, init refusals, `bd backup` | Save truncates in place; malformed lines are silently dropped | Adopt: safe saves (Part 1). No backup command: the workspace's git repo is the backup |
| `bd prime` and a managed, versioned AGENTS.md section (v0.61) | `bragger upgrade` overwrites AGENTS.md and skills | Later |
| Shared `.agents/skills/` location, `bd setup <agent>` recipes | Writes `.claude/skills/` only | Later |
| Adaptive short IDs, partial-ID matching; `delete` refuses abbreviations (1.3.3) | Full `app-xxxxxxxx` required | Later |
| Dolt, sync, federation, HTTP backend, `bd serve` | | Does not fit: built for many concurrent writers |
| Dependencies, epics, `ready`, claims and leases, molecules, formulas, gates, messaging | | Does not fit: agent work coordination |
| GitHub, Jira, Linear, Azure DevOps, Notion sync | | Does not fit |
| Compaction and memory decay; `bd remember` | | Does not fit: résumé facts must not decay, and KB context entries already serve as memory |
| Labels, query language, free-form metadata | | Does not fit at this scale: `--json` plus `jq` covers it |
| Anonymous usage telemetry (on by default in bd 1.3.x) | | Does not fit: bragger holds personal data |

## Goals

1. No silent data loss: a bad line or a failed write never deletes records.
2. Agents change data only through the CLI, and can read everything through
   `--json`.
3. Each application keeps a dated timeline of its status changes and notes.
4. An `applied` application with no change for 30 days closes itself as
   `no-response`, visibly and reversibly.

## Non-goals

- Any database other than JSONL; locking or concurrent writers.
- Configurable statuses, labels, list filters, a query language.
- New stats built on the timeline (such as time to first response). The
  timeline is recorded now; metrics come later. Dating an entry in the past
  ("the rejection came last Tuesday") waits for those metrics.
- History or provenance for knowledge-base entries.
- Changing how bragger installs agent instructions (managed AGENTS.md
  section, `bragger prime`, `.agents/skills/`), and partial IDs.
- The resume-builder skill rewrite (a separate backlog item).

## Anti-goals

- Bragger changing a record without saying so on the terminal.
- Losing or rewording any existing note during migration.
- Anything that adds a second data file to keep consistent or back up.
- Personal data anywhere in this repo: tests and fixtures use invented
  companies, people and notes. The repo is public.

## Constraints

- Go 1.23, standard library only (go.mod has no dependencies; keep it so).
- Data files live in the workspace root and are found from the current
  directory, as today.
- One user, one writer. No locking.
- Existing workspaces migrate in one explicit step, `bragger upgrade`
  (Part 3), with nothing to do by hand.
- Bragger v0.4.0 and older decode into structs and drop unknown fields, so
  an old binary saving a migrated file would erase every timeline. The
  release notes must tell users to upgrade bragger everywhere a workspace is
  used. Part 1 prevents this for every version after this one.
- Bump `templates.Version` to the next minor version so `bragger upgrade`
  refreshes workspace skills and AGENTS.md. Cutting a release is out of
  scope.

## Approaches considered

1. **Timeline inside each application (chosen).** Each record gets a
   `history` list of dated status changes and notes. One file stays the
   only copy, `show` prints one ordered timeline, and stats can read it
   directly. Every change rewrites the whole file, as it already does, made
   safe by Part 1.
2. **Separate append-only `events.jsonl`**, like beads' audit log. Appends
   cannot lose history on a bad save, but two files must stay consistent
   (removing an application orphans its events), `show` and `stats` must
   join them, and there are two files to back up. Beads needed it so
   history survives database compaction, which bragger does not have.
3. **Keep the notes text, add only a status history.** Smallest change, but
   an application's story lives in two places, and dated lines inside free
   text cannot be sorted or counted.

The owner chose 1.

## Design

### Part 1: safe saves (applications and knowledge base)

- Save writes to a temporary file in the same directory, checks every write
  and the close, syncs it, and renames it over the original. A failure
  leaves the original untouched.
- Load stops with an error on any line that is not valid JSON, naming the
  file and line number and saying to fix or remove that line. Blank lines
  are skipped. Every command that loads the file stops; nothing is listed
  or saved until the file is fixed. (Today the line is skipped and the next
  save deletes it.)
- Load also stops on any field this version of bragger does not know,
  naming the line and the field, and saying it was written by a different
  bragger version or edited by hand. Free-form values inside known fields
  (the KB's `data` object) are not checked.
- Load also stops on an application whose `status` does not match its
  timeline (Part 3), naming the line.
- `applications.jsonl` and `candidate-kb.jsonl` both get this. Their two
  storage implementations are near-duplicates today; whether to share one
  JSONL helper is the builder's call.

### Part 2: the CLI is the only writer

- `--json` on `list`, `show`, `stats` and `kb show`. `list --json` prints an
  array, `[]` when empty; `show --json` prints the record, timeline
  included; `stats --json` prints the counts and rates. Notices and errors
  go to stderr so stdout stays valid JSON.
- `kb context` stays markdown.
- Rewrite the applications skill and AGENTS.md: agents read through
  `--json` and change data only through `bragger` commands, and never edit
  the JSONL files. Remove the skill's instructions to append to the file,
  write it back with the Write tool, and generate IDs. Document the new
  statuses, `bragger note`, the timeline and auto-close.
- Update the README and `bragger help` to match.

### Part 3: a timeline per application

Each application gets a `history` list, oldest first, of what happened
after it was applied for. An entry has `at` (timestamp, same format as
`created_at`) and either `status` (with `auto: true` when bragger set it)
or `note`. The application itself is not an entry: `date_applied` stays the
one place that date lives, and `show` prints it as the timeline's first
line.

```json
{
  "id": "app-1a2b3c4d",
  "company": "Acme",
  "status": "no-response",
  "date_applied": "2025-12-23",
  "history": [
    {"at": "2025-12-25T10:12:00Z", "note": "Referral from a friend"},
    {"at": "2026-12-02T09:00:00Z", "status": "no-response", "auto": true}
  ]
}
```

- Every entry is dated when bragger records it. There is no way to date an
  entry in the past; `--date` only sets `date_applied`, on `add` and
  `update` alike, and changes no entry.
- `status` stays on the record as the current status. It must equal the
  last status entry, or be `applied` when there is none; otherwise load
  stops (Part 1).
- `bragger note <id> <text...>` appends a note. `--notes` on `add` and
  `update` also appends a note; it no longer replaces anything. Notes cannot
  be edited or deleted; a correction is a new note.
- A status change through `update` (flags or interactive) appends a status
  entry. Edits to other fields (company, role, JD, URLs, resume path,
  `date_applied`) do not create entries but still bump `updated_at`.
- `add` with `--status` other than `applied` (a backfill) appends that
  status, dated now.
- `show` prints a Timeline section, one line per entry, after the applied
  line: `2025-12-23  applied`, `2025-12-25  note: Referral from a friend`,
  `2026-12-02  no-response (auto: no change in 30 days)`.

**Migration happens in `bragger upgrade`, not on load.** Workspaces from
v0.4.0 have skills that tell agents to rewrite `applications.jsonl` and
overwrite `notes`; if those skills kept running against migrated data, they
would put `notes` back next to a timeline. So the skills and the data move
together:

- `bragger upgrade` backs up `applications.jsonl` into its existing backup
  folder, then, for each record: if `notes` is not empty, a note entry with
  that exact text at `updated_at`; then, if the status is not `applied`,
  that status at `updated_at`; then drops `notes`. It never changes
  `updated_at`, or auto-close would never fire on old records. It prints
  how many applications it migrated, then refreshes the skills and
  AGENTS.md as today.
- Every command except `init`, `upgrade`, `version` and `help` stops when
  the workspace's `.bragger/version` is older than the binary, saying to run `bragger upgrade` first and what it
  will change. This replaces today's soft notice and its
  `BRAGGER_NO_UPGRADE_NOTICE` switch, for all future versions: the skills
  in a workspace always match the bragger that runs there.

### Part 4: new statuses and auto-close

- New statuses: `withdrawn` (the user pulled out; set by hand) and
  `no-response` (set by auto-close or by hand). Valid wherever a status is
  accepted.
- Auto-close runs at the start of every command that loads applications
  (not `init`, `upgrade`, `version`, `help` or `kb`). Every `applied`
  application whose `updated_at` is 30 or more days old gets status
  `no-response` with an `auto: true` entry, saved once through Part 1.
- When anything closed, one notice goes to stderr, before the command's own
  output:

  ```
  Closed 3 applications as no-response (no change in 30+ days): app-1a2b3c4d, app-…, app-…
    Got a late reply? bragger update <id> --status interviewing
  ```

- Only `applied` auto-closes. An `interviewing` application with no change
  for 30+ days is never changed; `list` shows its status as
  `interviewing (quiet 45d)`.
- The threshold is a fixed 30 days in code: no flag, setting or
  environment variable.
- A late reply is a normal status change; the timeline keeps both entries,
  and `updated_at` restarts the clock.
- `stats` lists the two new statuses. A response still means
  interviewing, rejected or offer, so `no-response` and `withdrawn` count
  as no response.

## Proof

- Tests with invented data cover: atomic save leaving the original intact
  on failure; a malformed line, an unknown field and a status that does not
  match the timeline each stopping load with the line number; commands
  stopping in an outdated workspace; `upgrade` migrating old records (notes
  text preserved exactly, `updated_at` unchanged, backup written);
  `note` and `--notes` appending; status entries on update and backfilled
  `add`; `--date` changing only `date_applied`; auto-close at 29 vs 30
  days, `interviewing` untouched, the notice on stderr with clean `--json`
  stdout; `stats` with the new statuses.
- Run the built binary against a throwaway copy of a real workspace, outside
  the repo, and show the auto-close notice, a `show` timeline and
  `list --json`. Never commit that copy.

## Decided by the designer, not the owner

The owner decided: the purpose (an active job search), auto-close, the
30-day threshold, and keeping the timeline inside each application. These
were the designer's calls, open to the owner's correction:

- The order and split into four parts; Part 1 refusing to load rather than
  skipping bad lines.
- `interviewing` never auto-closes; `withdrawn` added alongside
  `no-response`.
- `date_applied` is not repeated as a timeline entry; entries are dated
  when recorded, with no backdating.
- Migration runs in `bragger upgrade`, and an outdated workspace stops every
  command until it has run (replacing the soft notice).
- Fixed threshold with no setting; `list` marks quiet `interviewing`
  applications instead of warning on every command.

## Left to the builder

Code layout, whether the two storage types share a JSONL helper, the exact
wording of help text, errors and notices, how `stats --json` is shaped, and
how tests are split between unit and CLI tests.
