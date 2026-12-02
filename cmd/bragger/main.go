package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/ewurch/bragger/internal/models"
	"github.com/ewurch/bragger/internal/storage"
	"github.com/ewurch/bragger/templates"
)

// appFlags holds all the optional flags for add/update commands
type appFlags struct {
	company    string
	role       string
	status     string
	date       string
	jdURL      string
	jdContent  string
	jdFile     string
	companyURL string
	resumePath string
	notes      string
}

// registerAppFlags registers all application flags on a FlagSet
func registerAppFlags(fs *flag.FlagSet) *appFlags {
	f := &appFlags{}
	fs.StringVar(&f.company, "company", "", "Company name")
	fs.StringVar(&f.role, "role", "", "Job title")
	fs.StringVar(&f.status, "status", "", "Application status ("+statusList("/")+")")
	fs.StringVar(&f.date, "date", "", "Date applied (YYYY-MM-DD format)")
	fs.StringVar(&f.jdURL, "jd-url", "", "Job description URL")
	fs.StringVar(&f.jdContent, "jd-content", "", "Job description text (inline)")
	fs.StringVar(&f.jdFile, "jd-file", "", "Path to file containing job description")
	fs.StringVar(&f.companyURL, "company-url", "", "Company website")
	fs.StringVar(&f.resumePath, "resume-path", "", "Path to resume file")
	fs.StringVar(&f.notes, "notes", "", "Add a note (appends to the timeline)")
	return f
}

// hasAnyFlag returns true if any flag was provided
func (f *appFlags) hasAnyFlag() bool {
	return f.company != "" || f.role != "" || f.status != "" || f.date != "" ||
		f.jdURL != "" || f.jdContent != "" || f.jdFile != "" ||
		f.companyURL != "" || f.resumePath != "" || f.notes != ""
}

// validate checks flag values and returns an error message if invalid
func (f *appFlags) validate() string {
	// Validate JD content flags are not both provided
	if f.jdContent != "" && f.jdFile != "" {
		return "Error: --jd-content and --jd-file cannot be used together"
	}

	// Validate status if provided
	if f.status != "" {
		status := models.Status(f.status)
		if !status.IsValid() {
			return "Error: --status must be one of: " + statusList(", ")
		}
	}

	// Validate date format if provided
	if f.date != "" {
		if _, err := time.Parse("2006-01-02", f.date); err != nil {
			return "Error: --date must be in YYYY-MM-DD format"
		}
	}

	return ""
}

// loadJDContent reads JD content from file if jdFile is set
func (f *appFlags) loadJDContent() (string, error) {
	if f.jdFile != "" {
		content, err := os.ReadFile(f.jdFile)
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(string(content)), nil
	}
	return f.jdContent, nil
}

// applyToApplication applies non-empty flag values to an application.
// --status and --notes are recorded in the timeline at now; --date only
// changes DateApplied. jdContent comes from loadJDContent, which callers run
// before saving anything so a bad --jd-file changes nothing.
func (f *appFlags) applyToApplication(app *models.Application, now time.Time, jdContent string) {
	if f.company != "" {
		app.Company = f.company
	}
	if f.role != "" {
		app.Role = f.role
	}
	if f.status != "" {
		app.SetStatus(models.Status(f.status), now, false)
	}
	if f.date != "" {
		app.DateApplied = f.date
	}
	if f.jdURL != "" {
		app.JDURL = f.jdURL
	}
	if f.companyURL != "" {
		app.CompanyURL = f.companyURL
	}
	if f.resumePath != "" {
		app.ResumePath = f.resumePath
	}
	if f.notes != "" {
		app.AddNote(f.notes, now)
	}
	if jdContent != "" {
		app.JDContent = jdContent
	}
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	cmd := os.Args[1]
	switch cmd {
	case "add", "list", "show", "update", "remove", "stats", "note", "kb":
		requireCurrentWorkspace()
	}
	switch cmd {
	case "add", "list", "show", "update", "remove", "stats", "note":
		skipID := ""
		if (cmd == "update" || cmd == "note" || cmd == "remove") && len(os.Args) > 2 && !strings.HasPrefix(os.Args[2], "-") {
			skipID = os.Args[2]
		}
		if err := runAutoClose(storage.New(""), time.Now(), skipID); err != nil {
			fmt.Fprintf(os.Stderr, "Error: %v\n", err)
			os.Exit(1)
		}
	}

	store := storage.New("")

	kbStore := storage.NewKBStorage("")

	switch os.Args[1] {
	case "init":
		cmdInit()
	case "add":
		cmdAdd(store, os.Args[2:])
	case "list":
		cmdList(store, os.Args[2:])
	case "update":
		if len(os.Args) < 3 {
			fmt.Println("Usage: bragger update <id> [flags]")
			os.Exit(1)
		}
		cmdUpdate(store, os.Args[2], os.Args[3:])
	case "remove":
		if len(os.Args) < 3 {
			fmt.Println("Usage: bragger remove <id>")
			os.Exit(1)
		}
		cmdRemove(store, os.Args[2])
	case "note":
		cmdNote(store, os.Args[2:])
	case "show":
		cmdShow(store, os.Args[2:])
	case "stats":
		cmdStats(store, os.Args[2:])
	case "upgrade":
		cmdUpgrade()
	case "version":
		cmdVersion()
	case "kb":
		if len(os.Args) < 3 {
			printKBUsage()
			os.Exit(1)
		}
		cmdKB(kbStore, os.Args[2], os.Args[3:])
	case "help":
		printUsage()
	default:
		fmt.Printf("Unknown command: %s\n", os.Args[1])
		printUsage()
		os.Exit(1)
	}
}

// statusList joins every valid status with sep, for messages and prompts.
func statusList(sep string) string {
	names := make([]string, len(models.AllStatuses))
	for i, s := range models.AllStatuses {
		names[i] = string(s)
	}
	return strings.Join(names, sep)
}

func printUsage() {
	fmt.Println(`Bragger - Job application tracker and AI-powered resume generator

Usage:
  bragger <command> [arguments]

Commands:
  init             Initialize a Bragger workspace in the current directory
  add              Add a new application
  list             List all applications (--json for machine-readable output)
  show <id>        Show details of an application (--json for machine-readable output)
  update <id>      Update an application
  note <id> <text> Add a note to an application's timeline
  remove <id>      Remove an application
  stats            Show application statistics (--json for machine-readable output)
  kb <subcommand>  Manage candidate knowledge base (run 'bragger kb' for details)
  upgrade          Upgrade workspace to latest version
  version          Show CLI and workspace version
  help             Show this help message

Flags for add command (optional - without flags, runs interactively):
  --company        Company name (required with flags)
  --role           Job title (required with flags)
  --status         Status: applied, interviewing, rejected, offer, withdrawn, no-response (default: applied)
  --date           Date applied in YYYY-MM-DD format (default: today)
  --jd-url         Job description URL
  --jd-content     Job description text (inline)
  --jd-file        Path to file containing job description
  --company-url    Company website
  --resume-path    Path to resume file
  --notes          Add a note (appends to the timeline)

Flags for update command (optional - without flags, runs interactively):
  All flags from add command are supported. Only provided flags will be updated.

Examples:
  bragger init
  bragger add                                            # Interactive mode
  bragger add --company "Acme" --role "Engineer"         # Flag mode (quick)
  bragger add --company "Acme" --role "Engineer" --jd-url "https://..."
  bragger add --company "Acme" --role "Engineer" --jd-file ./jd.txt
  bragger add --company "Old" --role "Dev" --date "2025-01-15" --status "interviewing"
  bragger list
  bragger list --json                                    # JSON array on stdout
  bragger show app-a1b2c3d4
  bragger show app-a1b2c3d4 --json
  bragger stats --json
  bragger update app-a1b2c3d4                            # Interactive mode
  bragger update app-a1b2c3d4 --status "interviewing"    # Flag mode (quick)
  bragger update app-a1b2c3d4 --status "offer" --notes "Accepted!"
  bragger remove app-a1b2c3d4
  bragger kb show                                        # Show knowledge base
  bragger kb show --json                                 # Knowledge base as JSON
  bragger kb add --type profile --category contact --data '{"name":"John"}'`)
}

func cmdAdd(store *storage.Storage, args []string) {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	flags := registerAppFlags(fs)
	fs.Parse(args)

	var app *models.Application

	if flags.hasAnyFlag() {
		// Flag mode: validate required fields
		if flags.company == "" || flags.role == "" {
			fmt.Println("Error: --company and --role are required when using flags")
			os.Exit(1)
		}

		// Validate flags
		if errMsg := flags.validate(); errMsg != "" {
			fmt.Println(errMsg)
			os.Exit(1)
		}

		jdContent, err := flags.loadJDContent()
		if err != nil {
			fmt.Printf("Error reading JD file: %v\n", err)
			os.Exit(1)
		}

		app = models.NewApplication(flags.company, flags.role)
		flags.applyToApplication(app, time.Now(), jdContent)
	} else {
		// Interactive mode (original behavior)
		reader := bufio.NewReader(os.Stdin)

		fmt.Print("Company: ")
		company, _ := reader.ReadString('\n')
		company = strings.TrimSpace(company)
		if company == "" {
			fmt.Println("Company is required")
			os.Exit(1)
		}

		fmt.Print("Role: ")
		role, _ := reader.ReadString('\n')
		role = strings.TrimSpace(role)
		if role == "" {
			fmt.Println("Role is required")
			os.Exit(1)
		}

		app = models.NewApplication(company, role)

		fmt.Print("JD URL (optional): ")
		jdURL, _ := reader.ReadString('\n')
		app.JDURL = strings.TrimSpace(jdURL)

		fmt.Print("Company URL (optional): ")
		companyURL, _ := reader.ReadString('\n')
		app.CompanyURL = strings.TrimSpace(companyURL)

		fmt.Print("Resume path (optional, e.g., outputs/company_role/resume.html): ")
		resumePath, _ := reader.ReadString('\n')
		app.ResumePath = strings.TrimSpace(resumePath)

		fmt.Println("\nPaste the job description (enter a blank line when done):")
		var jdLines []string
		for {
			line, _ := reader.ReadString('\n')
			if strings.TrimSpace(line) == "" {
				break
			}
			jdLines = append(jdLines, strings.TrimRight(line, "\n"))
		}
		app.JDContent = strings.Join(jdLines, "\n")

		fmt.Print("Notes (optional): ")
		notes, _ := reader.ReadString('\n')
		if notes = strings.TrimSpace(notes); notes != "" {
			app.AddNote(notes, time.Now())
		}
	}

	if err := store.Add(app); err != nil {
		fmt.Printf("Error adding application: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("\nApplication added successfully!\n")
	fmt.Printf("ID: %s\n", app.ID)
	fmt.Printf("Company: %s\n", app.Company)
	fmt.Printf("Role: %s\n", app.Role)
	fmt.Printf("Status: %s\n", app.Status)
	fmt.Printf("Date Applied: %s\n", app.DateApplied)
}

func cmdList(store *storage.Storage, args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print applications as JSON")
	fs.Parse(args)

	apps, err := store.Load()
	if err != nil {
		if *asJSON {
			fmt.Fprintf(os.Stderr, "Error loading applications: %v\n", err)
		} else {
			fmt.Printf("Error loading applications: %v\n", err)
		}
		os.Exit(1)
	}

	if *asJSON {
		if apps == nil {
			apps = []*models.Application{}
		}
		exitOnJSONError(printJSON(apps))
		return
	}

	if len(apps) == 0 {
		fmt.Println("No applications found.")
		return
	}

	now := time.Now()
	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tCOMPANY\tROLE\tSTATUS\tDATE APPLIED")
	fmt.Fprintln(w, "--\t-------\t----\t------\t------------")

	for _, app := range apps {
		status := string(app.Status)
		if q := app.QuietDays(now); q > 0 {
			status = fmt.Sprintf("%s (quiet %dd)", status, q)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			app.ID,
			truncate(app.Company, 20),
			truncate(app.Role, 25),
			status,
			app.DateApplied,
		)
	}
	w.Flush()

	fmt.Printf("\nTotal: %d applications\n", len(apps))
}

func cmdShow(store *storage.Storage, args []string) {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print the application as JSON")
	id, err := parseIDArgs(fs, args)
	if err != nil {
		usage := "Usage: bragger show <id> [--json]"
		if *asJSON {
			fmt.Fprintln(os.Stderr, usage)
		} else {
			fmt.Println(usage)
		}
		os.Exit(1)
	}

	app, err := store.Get(id)
	if err != nil {
		msg := err.Error()
		if errors.Is(err, os.ErrNotExist) {
			msg = fmt.Sprintf("Application not found: %s", id)
		}
		if *asJSON {
			fmt.Fprintln(os.Stderr, msg)
		} else {
			fmt.Println(msg)
		}
		os.Exit(1)
	}

	if *asJSON {
		exitOnJSONError(printJSON(app))
		return
	}

	fmt.Printf("ID:           %s\n", app.ID)
	fmt.Printf("Company:      %s\n", app.Company)
	fmt.Printf("Role:         %s\n", app.Role)
	fmt.Printf("Status:       %s\n", app.Status)
	fmt.Printf("Date Applied: %s\n", app.DateApplied)

	if app.JDURL != "" {
		fmt.Printf("JD URL:       %s\n", app.JDURL)
	}
	if app.CompanyURL != "" {
		fmt.Printf("Company URL:  %s\n", app.CompanyURL)
	}
	if app.ResumePath != "" {
		fmt.Printf("Resume Path:  %s\n", app.ResumePath)
	}
	fmt.Printf("Created:      %s\n", app.CreatedAt.Format(time.RFC3339))
	fmt.Printf("Updated:      %s\n", app.UpdatedAt.Format(time.RFC3339))

	fmt.Printf("\nTimeline:\n")
	fmt.Printf("  %s  %s\n", app.DateApplied, models.StatusApplied)
	for _, e := range app.History {
		date := e.At.Format("2006-01-02")
		switch {
		case e.Note != "":
			prefix := fmt.Sprintf("  %s  note: ", date)
			fmt.Printf("%s%s\n", prefix, strings.ReplaceAll(e.Note, "\n", "\n"+strings.Repeat(" ", len(prefix))))
		case e.Auto:
			fmt.Printf("  %s  %s (auto: no change in 30 days)\n", date, e.Status)
		default:
			fmt.Printf("  %s  %s\n", date, e.Status)
		}
	}

	if app.JDContent != "" {
		fmt.Printf("\n--- Job Description ---\n%s\n", app.JDContent)
	}
}

func cmdNote(store *storage.Storage, args []string) {
	text := ""
	if len(args) > 0 {
		text = strings.TrimSpace(strings.Join(args[1:], " "))
	}
	if len(args) == 0 || strings.HasPrefix(args[0], "-") || text == "" {
		fmt.Println("Usage: bragger note <id> <text...>")
		os.Exit(1)
	}
	id := args[0]

	err := store.Update(id, func(a *models.Application) {
		a.AddNote(text, time.Now())
	})
	if errors.Is(err, os.ErrNotExist) {
		fmt.Printf("Application not found: %s\n", id)
		os.Exit(1)
	}
	if err != nil {
		fmt.Printf("Error adding note: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Note added to %s.\n", id)
}

func cmdUpdate(store *storage.Storage, id string, args []string) {
	app, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Printf("Application not found: %s\n", id)
		os.Exit(1)
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	fs := flag.NewFlagSet("update", flag.ExitOnError)
	flags := registerAppFlags(fs)
	fs.Parse(args)

	if flags.hasAnyFlag() {
		// Flag mode: validate and apply
		if errMsg := flags.validate(); errMsg != "" {
			fmt.Println(errMsg)
			os.Exit(1)
		}

		jdContent, err := flags.loadJDContent()
		if err != nil {
			fmt.Printf("Error reading JD file: %v\n", err)
			os.Exit(1)
		}

		err = store.Update(id, func(a *models.Application) {
			flags.applyToApplication(a, time.Now(), jdContent)
			app = a
		})
		if err != nil {
			fmt.Printf("Error updating application: %v\n", err)
			os.Exit(1)
		}

		fmt.Println("Application updated successfully!")
		fmt.Printf("ID: %s\n", app.ID)
		fmt.Printf("Company: %s\n", app.Company)
		fmt.Printf("Role: %s\n", app.Role)
		fmt.Printf("Status: %s\n", app.Status)
		fmt.Printf("Date Applied: %s\n", app.DateApplied)
	} else {
		// Interactive mode
		reader := bufio.NewReader(os.Stdin)

		fmt.Printf("Current status: %s\n", app.Status)
		fmt.Printf("New status (%s) [enter to skip]: ", statusList("/"))
		status, _ := reader.ReadString('\n')
		status = strings.TrimSpace(status)

		if status != "" {
			newStatus := models.Status(status)
			if !newStatus.IsValid() {
				fmt.Printf("Invalid status. Must be one of: %s\n", statusList(", "))
				os.Exit(1)
			}

			err = store.Update(id, func(a *models.Application) {
				a.SetStatus(newStatus, time.Now(), false)
			})
			if err != nil {
				fmt.Printf("Error updating application: %v\n", err)
				os.Exit(1)
			}

			fmt.Printf("Status updated to: %s\n", newStatus)
		}

		fmt.Print("Add a note [enter to skip]: ")
		note, _ := reader.ReadString('\n')
		note = strings.TrimSpace(note)

		if note != "" {
			err = store.Update(id, func(a *models.Application) {
				a.AddNote(note, time.Now())
			})
			if err != nil {
				fmt.Printf("Error adding note: %v\n", err)
				os.Exit(1)
			}
			fmt.Println("Note added.")
		}

		fmt.Println("Update complete.")
	}
}

func cmdRemove(store *storage.Storage, id string) {
	app, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Printf("Application not found: %s\n", id)
		os.Exit(1)
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	reader := bufio.NewReader(os.Stdin)
	fmt.Printf("Remove application for %s at %s? (y/N): ", app.Role, app.Company)
	confirm, _ := reader.ReadString('\n')
	confirm = strings.TrimSpace(strings.ToLower(confirm))

	if confirm != "y" && confirm != "yes" {
		fmt.Println("Cancelled.")
		return
	}

	if err := store.Remove(id); err != nil {
		fmt.Printf("Error removing application: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Application removed.")
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-3] + "..."
}

// cmdVersion prints the CLI version and workspace version (if initialized)
func cmdVersion() {
	fmt.Printf("CLI version:       v%s\n", templates.Version)

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Println("Workspace version: (unable to determine)")
		return
	}

	versionFile := filepath.Join(cwd, ".bragger", "version")
	versionBytes, err := os.ReadFile(versionFile)
	if err != nil {
		fmt.Println("Workspace version: (not initialized)")
		return
	}

	workspaceVersion := strings.TrimSpace(string(versionBytes))
	if workspaceVersion == templates.Version {
		fmt.Printf("Workspace version: v%s (up to date)\n", workspaceVersion)
	} else if workspaceIsNewer(workspaceVersion) {
		fmt.Printf("Workspace version: v%s\n%s\n", workspaceVersion, workspaceNewerMessage(workspaceVersion))
	} else {
		fmt.Printf("Workspace version: v%s (outdated, run 'bragger upgrade')\n", workspaceVersion)
	}
}

// appStats summarises applications for the stats command.
type appStats struct {
	Total         int            `json:"total"`
	ByStatus      map[string]int `json:"by_status"`
	ByMonth       map[string]int `json:"by_month"`
	ResponseRate  float64        `json:"response_rate"`
	InterviewRate float64        `json:"interview_rate"`
	OfferRate     float64        `json:"offer_rate"`
}

// computeStats counts applications by status and by month (the last 6 months
// that have applications) and derives the response, interview and offer rates
// as percentages.
func computeStats(apps []*models.Application) appStats {
	st := appStats{
		Total:    len(apps),
		ByStatus: map[string]int{},
		ByMonth:  map[string]int{},
	}
	for _, s := range models.AllStatuses {
		st.ByStatus[string(s)] = 0
	}

	monthCounts := make(map[string]int)
	for _, app := range apps {
		st.ByStatus[string(app.Status)]++
		if len(app.DateApplied) >= 7 {
			monthCounts[app.DateApplied[:7]]++ // YYYY-MM
		}
	}

	months := sortedMonthsDesc(monthCounts)
	if len(months) > 6 {
		months = months[:6]
	}
	for _, m := range months {
		st.ByMonth[m] = monthCounts[m]
	}

	if st.Total > 0 {
		total := float64(st.Total)
		st.ResponseRate = float64(st.responded()) / total * 100
		st.InterviewRate = float64(st.interviewed()) / total * 100
		st.OfferRate = float64(st.ByStatus[string(models.StatusOffer)]) / total * 100
	}
	return st
}

func (s appStats) responded() int {
	return s.ByStatus[string(models.StatusInterviewing)] + s.ByStatus[string(models.StatusRejected)] + s.ByStatus[string(models.StatusOffer)]
}

func (s appStats) interviewed() int {
	return s.ByStatus[string(models.StatusInterviewing)] + s.ByStatus[string(models.StatusOffer)]
}

// sortedMonthsDesc returns the keys of counts, newest first.
func sortedMonthsDesc(counts map[string]int) []string {
	months := make([]string, 0, len(counts))
	for month := range counts {
		months = append(months, month)
	}
	sort.Sort(sort.Reverse(sort.StringSlice(months)))
	return months
}

// cmdStats displays application statistics
func cmdStats(store *storage.Storage, args []string) {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print statistics as JSON")
	fs.Parse(args)

	apps, err := store.Load()
	if err != nil {
		if *asJSON {
			fmt.Fprintf(os.Stderr, "Error loading applications: %v\n", err)
		} else {
			fmt.Printf("Error loading applications: %v\n", err)
		}
		os.Exit(1)
	}

	st := computeStats(apps)

	if *asJSON {
		exitOnJSONError(printJSON(st))
		return
	}

	// Empty state
	if st.Total == 0 {
		fmt.Println("No applications yet.")
		fmt.Println("Run 'bragger add' to track your first application.")
		return
	}

	total := st.Total
	months := sortedMonthsDesc(st.ByMonth)

	// Find max count for bar scaling
	maxCount := 0
	for _, count := range st.ByStatus {
		if count > maxCount {
			maxCount = count
		}
	}

	// Print header
	fmt.Println("Application Statistics")
	fmt.Println("======================")
	fmt.Println()

	// Print status breakdown
	fmt.Println("By Status:")
	for _, status := range models.AllStatuses {
		count := st.ByStatus[string(status)]
		pct := float64(count) / float64(total) * 100
		bar := renderBar(count, maxCount, 20)
		fmt.Printf("  %-14s %3d  %-20s  %5.1f%%\n", string(status)+":", count, bar, pct)
	}

	fmt.Println("  ─────────────────────────────────────────────")
	fmt.Printf("  %-14s %3d\n", "Total:", total)
	fmt.Println()

	// Print monthly breakdown
	if len(months) > 0 {
		fmt.Println("By Month (last 6 months):")
		for _, month := range months {
			count := st.ByMonth[month]
			label := "applications"
			if count == 1 {
				label = "application"
			}
			fmt.Printf("  %s:  %2d %s\n", month, count, label)
		}
		fmt.Println()
	}

	fmt.Printf("Response Rate: %.0f%% (%d of %d received a response)\n", st.ResponseRate, st.responded(), total)
	fmt.Printf("Interview Rate: %.0f%% (%d of %d reached interview stage or beyond)\n", st.InterviewRate, st.interviewed(), total)
	fmt.Printf("Offer Rate: %.0f%% (%d of %d)\n", st.OfferRate, st.ByStatus[string(models.StatusOffer)], total)
}

// exitOnJSONError reports a JSON encoding failure on stderr and exits.
func exitOnJSONError(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
		os.Exit(1)
	}
}

// renderBar creates an ASCII bar chart
func renderBar(count, maxCount, maxWidth int) string {
	if maxCount == 0 || count == 0 {
		return ""
	}
	width := (count * maxWidth) / maxCount
	if width == 0 && count > 0 {
		width = 1 // Ensure at least 1 char for non-zero counts
	}
	return strings.Repeat("█", width)
}

// requireCurrentWorkspace stops the command when the workspace was set up by
// another bragger version. Workspaces without a version file pass.
func requireCurrentWorkspace() {
	cwd, err := os.Getwd()
	if err != nil {
		return
	}
	versionBytes, err := os.ReadFile(filepath.Join(cwd, ".bragger", "version"))
	if err != nil {
		return
	}
	ws := strings.TrimSpace(string(versionBytes))
	if ws == templates.Version {
		return
	}
	if workspaceIsNewer(ws) {
		exitWorkspaceNewer(ws)
	}
	fmt.Fprintf(os.Stderr,
		"This workspace was set up by bragger v%s; this is v%s. Run 'bragger upgrade' first: it updates the agent skills and AGENTS.md and moves notes into each application's timeline (applications.jsonl is backed up first).\n",
		ws, templates.Version)
	os.Exit(1)
}

func workspaceNewerMessage(ws string) string {
	return fmt.Sprintf("This workspace was set up by bragger v%s, which is newer than this bragger (v%s). Install bragger v%s or newer.",
		ws, templates.Version, ws)
}

func exitWorkspaceNewer(ws string) {
	fmt.Fprintln(os.Stderr, workspaceNewerMessage(ws))
	os.Exit(1)
}

// workspaceIsNewer reports whether ws is a higher major.minor.patch than this
// binary. An unparsable version counts as older.
func workspaceIsNewer(ws string) bool {
	w, ok := parseVersion(ws)
	if !ok {
		return false
	}
	b, _ := parseVersion(templates.Version)
	for i := range w {
		if w[i] != b[i] {
			return w[i] > b[i]
		}
	}
	return false
}

func parseVersion(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}
