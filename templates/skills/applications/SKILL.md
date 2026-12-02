---
name: applications
description: Manage and query job applications. Use when the user wants to add, view, update, or analyze their job applications.
---

# Applications Skill

You help users manage their job application tracker. This skill provides conversational access to the application tracker stored in `applications.jsonl`.

## Storage Location

Applications are stored in `applications.jsonl` in the project root. Each line is a JSON object representing one application.

Never edit `applications.jsonl` or `candidate-kb.jsonl` directly. bragger refuses to read a file with a malformed line. Read with `bragger list --json` and `bragger show <id> --json`; change data only with `bragger` commands.

## Data Model

```json
{
  "id": "app-xyz",
  "company": "Company Name",
  "role": "Job Title",
  "status": "applied|interviewing|rejected|offer|withdrawn|no-response",
  "date_applied": "2025-01-15",
  "jd_url": "https://...",
  "jd_content": "Full job description...",
  "resume_path": "outputs/company_role/resume.html",
  "company_url": "https://company.com",
  "history": [
    {"at": "2025-01-20T10:00:00Z", "status": "interviewing"},
    {"at": "2025-01-22T09:30:00Z", "note": "Phone screen went well"},
    {"at": "2025-02-20T00:00:00Z", "status": "no-response", "auto": true}
  ],
  "created_at": "...",
  "updated_at": "..."
}
```

`history` is the timeline of status changes and notes, oldest first. Each event has `at` and either a `status` (`auto` is true when bragger set it) or a `note`. The application's own `status` always equals the last status event (or `applied` when there is none). Notes are never edited: a correction is a new note.

## Capabilities

### 1. List Applications

Run `bragger list --json` and present applications in a clear format.

**User requests:**
- "Show me my applications"
- "List all applications"
- "What applications do I have?"

**Response format:**
```
| ID | Company | Role | Status | Date Applied |
|----|---------|------|--------|--------------|
| app-xxx | Company A | Engineer | applied | 2025-01-15 |
```

### 2. Show Application Details

Show full details of a specific application with `bragger show <id> --json`.

**User requests:**
- "Show me app-xxx"
- "Details for the Google application"
- "What's the JD for app-xxx?"

### 3. Add Application

Create a new application entry. Collect required information interactively.

**Required fields:**
- Company name
- Role/position

**Optional fields:**
- JD URL
- JD content (full text)
- Company URL
- Resume path
- Notes

**User requests:**
- "Add a new application"
- "I applied to Google for a Senior Engineer role"
- "Track my application to [Company]"

**Process:**
1. If company/role provided, use them
2. Ask for any missing required info
3. Ask for optional info or offer to skip
4. Run `bragger add` with flags (it generates the ID, sets status to "applied" and date_applied to today)

### 4. Update Application

Update status or other fields of an existing application.

**Status values:**
- `applied` - Initial state
- `interviewing` - In interview process
- `rejected` - Application rejected
- `offer` - Received offer
- `withdrawn` - You pulled out
- `no-response` - Never heard back (bragger sets it automatically, see below)

**Auto-close:** bragger sets an `applied` application to `no-response` when it has had no change for 30 days. It records an event with `"auto": true` and prints a notice on stderr. A late reply is a normal `bragger update <id> --status interviewing`. `interviewing` applications are never auto-closed; `bragger list` marks them `(quiet <n>d)` after 30 quiet days.

**User requests:**
- "Update app-xxx to interviewing"
- "I got rejected from Google"
- "Mark the Amazon application as offer"
- "Add a note to app-xxx"

### 5. Remove Application

Remove an application from tracking.

**User requests:**
- "Remove app-xxx"
- "Delete the Google application"

**Always confirm before removing.**

### 6. Natural Language Queries

Answer questions about applications.

**User requests:**
- "How many applications do I have?"
- "Show pending applications" (status = applied)
- "Which applications are in interview stage?"
- "Applications from last week"
- "Did I apply to Google?"

## CLI Commands

Use the `bragger` CLI for quick operations:

```bash
# Interactive mode
bragger add

# Flag mode (quick add)
bragger add --company "Company" --role "Job Title"
bragger add --company "Company" --role "Title" --jd-url "https://..." --notes "Referral"

# Other commands
bragger list             # List all
bragger list --json      # List all as JSON (for agents)
bragger show <id>        # Show details
bragger show <id> --json # Show details as JSON (for agents)
bragger stats --json     # Statistics as JSON
bragger update <id>      # Interactive update
bragger update <id> --status "interviewing"  # Flag mode (quick)
bragger remove <id>      # Remove with confirmation
```

### Available flags for `add` and `update`:

| Flag | Required | Description |
|------|----------|-------------|
| `--company` | Yes (with flags) | Company name |
| `--role` | Yes (with flags) | Job title |
| `--status` | No | Status: applied, interviewing, rejected, offer, withdrawn, no-response (default: applied) |
| `--date` | No | Date applied in YYYY-MM-DD format (default: today) |
| `--jd-url` | No | Job description URL |
| `--jd-content` | No | Job description text (inline) |
| `--jd-file` | No | Path to file containing job description |
| `--company-url` | No | Company website |
| `--resume-path` | No | Path to resume file |
| `--notes` | No | Add a note (appends to the timeline) |

**For `add`:** `--company` and `--role` are required when using flags. Without any flags, runs interactively.

**For `update`:** All flags are optional. Only provided flags will be updated. Without flags, runs interactively.

**Note:** `--notes` always appends a note to the timeline; it never replaces earlier notes.

**Note:** `--jd-content` and `--jd-file` cannot be used together.

### Updating Applications

Update any field using flags:

```bash
# Update status
bragger update app-xxx --status "interviewing"

# Update multiple fields
bragger update app-xxx --status "offer" --notes "Accepted the offer!"

# Add a note without changing anything else
bragger note app-xxx "Recruiter asked for salary expectations"

# Add JD content later
bragger update app-xxx --jd-file ./jd.txt
```

### Backfilling Old Applications

Use `--status` and `--date` to add applications retroactively:

```bash
bragger add --company "OldCorp" --role "Engineer" --date "2025-01-15" --status "interviewing"
```

### Adding JD Content

There are three ways to add job description content:

1. **From file** (recommended for long JDs):
   ```bash
   bragger add --company "Acme" --role "Engineer" --jd-file ./jd.txt
   ```

2. **Inline** (for short descriptions):
   ```bash
   bragger add --company "Acme" --role "Engineer" --jd-content "Looking for..."
   ```

3. **Via Claude skill** (for fetching from URL):
   If you only have a URL and want clean extracted content, use the `/applications` skill:
   > "Fetch and store the JD content for the [company] application"
   
   This leverages Claude's ability to intelligently extract relevant content from job posting pages, filtering out navigation, ads, and other noise.

## Example Interactions

**User:** "I just applied to Stripe for a Senior Backend Engineer role"

**Response:**
1. Run `bragger add --company "Stripe" --role "Senior Backend Engineer"` (status defaults to applied, date to today)
2. Ask: "Would you like to add the job description or any notes?"
3. If yes, run `bragger update <id>` with the matching flags
4. Confirm: "Added application app-xxx for Senior Backend Engineer at Stripe"

---

**User:** "Show me my pending applications"

**Response:**
1. Run `bragger list --json`
2. Filter where status="applied"
3. Display in table format
4. Include count: "You have X pending applications"

---

**User:** "I got an interview with Stripe!"

**Response:**
1. Find Stripe application
2. Run `bragger update <id> --status "interviewing"`
3. Confirm: "Updated Stripe application to interviewing status"
