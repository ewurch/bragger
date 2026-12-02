# Bragger

A job-search organizer for you and your AI agents: applications with a timeline, and a knowledge base of facts about you.

## Install

```bash
brew install ewurch/tap/bragger
# or
go install github.com/ewurch/bragger/cmd/bragger@latest
```

## Quick start

```bash
bragger init
bragger add --company Acme --role Engineer --jd-file jd.txt
bragger list
bragger update <id> --status interviewing --notes "Phone screen went well"
bragger kb add --category experience --data '{"company":"Acme","role":"Engineer","start_date":"2022-01"}'
bragger kb show --json
```

## Commands

| Command | What it does |
|---------|--------------|
| `init` | Write AGENTS.md for your agent |
| `add` | Add an application |
| `list` | List applications |
| `show` | Show one application |
| `update` | Change an application's status, notes and more |
| `remove` | Remove an application |
| `stats` | Summarize applications by status |
| `kb` | Add, show, update and remove knowledge base entries |
| `version` | Print the version |
| `help` | Show help |

Run `bragger help`, `bragger <command> -h` and `bragger kb` for details.

## Statuses and auto-close

Statuses: `applied`, `interviewing`, `rejected`, `offer`, `withdrawn`, `no-response`.

An `applied` application with no change for 30 days becomes `no-response`.

## Using it with an agent

- `bragger init` writes AGENTS.md, and never overwrites one.
- Agents change data only through the CLI and read it with `--json`.
- Resume and cover-letter writing are up to you and your agent.

## Upgrading from v0.4 or older

Install v0.5.0 (`go install github.com/ewurch/bragger/cmd/bragger@v0.5.0`), run its `bragger upgrade`, then install this version.

## Upgrading from v0.5

v0.5's instructions for agents call commands this version removed. Delete the old `AGENTS.md`, the `.claude/skills/` folder v0.5's `bragger init` created, and `.bragger/`, then run `bragger init`.

## License

MIT
