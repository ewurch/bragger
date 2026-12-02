package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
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
	fs.StringVar(&f.company, "company", "", "Company name (required for add)")
	fs.StringVar(&f.role, "role", "", "Job title (required for add)")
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
	case "add", "list", "show", "update", "remove", "stats":
		skipID := ""
		if (cmd == "update" || cmd == "remove") && len(os.Args) > 2 && !strings.HasPrefix(os.Args[2], "-") {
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
	case "show":
		cmdShow(store, os.Args[2:])
	case "stats":
		cmdStats(store, os.Args[2:])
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
	fmt.Printf(`bragger - job-search organizer: applications with a timeline and a candidate knowledge base

Usage:
  bragger <command> [arguments]

Commands:
  init             Write an AGENTS.md describing the workspace
  add              Add an application (--company and --role required)
  list             List applications (--json for machine-readable output)
  show <id>        Show an application and its timeline (--json)
  update <id>      Update an application (--notes adds a timeline note)
  remove <id>      Remove an application
  stats            Show application statistics (--json)
  kb <subcommand>  Manage the candidate knowledge base (run 'bragger kb')
  version          Show the bragger version
  help             Show this help message

Statuses: %s

Examples:
  bragger add --company "Acme" --role "Engineer" --jd-url "https://example.com/jobs/1"
  bragger list --json
  bragger show app-a1b2c3d4
  bragger update app-a1b2c3d4 --status "interviewing"
  bragger update app-a1b2c3d4 --notes "Phone screen went well"
  bragger kb show

Run 'bragger <command> -h' for its flags.
`, statusList(", "))
}

func cmdAdd(store *storage.Storage, args []string) {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	flags := registerAppFlags(fs)
	fs.Parse(args)

	if flags.company == "" || flags.role == "" {
		fmt.Fprintln(os.Stderr, "Error: --company and --role are required")
		os.Exit(1)
	}

	if errMsg := flags.validate(); errMsg != "" {
		fmt.Println(errMsg)
		os.Exit(1)
	}

	jdContent, err := flags.loadJDContent()
	if err != nil {
		fmt.Printf("Error reading JD file: %v\n", err)
		os.Exit(1)
	}

	app := models.NewApplication(flags.company, flags.role)
	flags.applyToApplication(app, time.Now(), jdContent)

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

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tCOMPANY\tROLE\tSTATUS\tDATE APPLIED")
	fmt.Fprintln(w, "--\t-------\t----\t------\t------------")

	for _, app := range apps {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n",
			app.ID,
			truncate(app.Company, 20),
			truncate(app.Role, 25),
			app.Status,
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

	if fs.NFlag() == 0 {
		fmt.Fprintln(os.Stderr, "Usage: bragger update <id> [flags]")
		fs.PrintDefaults()
		os.Exit(1)
	}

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

// cmdVersion prints the bragger version.
func cmdVersion() {
	fmt.Printf("bragger v%s\n", templates.Version)
}

// appStats summarises applications for the stats command.
type appStats struct {
	Total         int            `json:"total"`
	ByStatus      map[string]int `json:"by_status"`
	ResponseRate  float64        `json:"response_rate"`
	InterviewRate float64        `json:"interview_rate"`
	OfferRate     float64        `json:"offer_rate"`
}

// computeStats counts applications by status and derives the response,
// interview and offer rates as percentages.
func computeStats(apps []*models.Application) appStats {
	st := appStats{
		Total:    len(apps),
		ByStatus: map[string]int{},
	}
	for _, s := range models.AllStatuses {
		st.ByStatus[string(s)] = 0
	}

	for _, app := range apps {
		st.ByStatus[string(app.Status)]++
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
	fmt.Printf("Total: %d\n", total)
	for _, status := range models.AllStatuses {
		fmt.Printf("%s: %d\n", status, st.ByStatus[string(status)])
	}
	fmt.Printf("Response rate: %.1f%%\n", st.ResponseRate)
	fmt.Printf("Interview rate: %.1f%%\n", st.InterviewRate)
	fmt.Printf("Offer rate: %.1f%%\n", st.OfferRate)
}

// exitOnJSONError reports a JSON encoding failure on stderr and exits.
func exitOnJSONError(err error) {
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error encoding JSON: %v\n", err)
		os.Exit(1)
	}
}
