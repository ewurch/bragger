# Bragger workspace

This folder is a bragger workspace. `applications.jsonl` holds job applications and `candidate-kb.jsonl` holds facts about the candidate.

- Change these files only through the `bragger` CLI. Never edit the `.jsonl` files directly.
- If bragger refuses to read a file, stop and show the user the error. Don't edit the file yourself.
- Read data with `bragger list --json`, `bragger show <id> --json` and `bragger kb show --json`.
- Run `bragger help` and `bragger kb` for commands, fields and categories.
- Store in the knowledge base only facts the user stated or confirmed.
- Ask the user before running `bragger remove` or `bragger kb remove`.
