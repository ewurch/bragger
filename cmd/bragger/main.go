package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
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
	log.SetFlags(0)
	if len(os.Args) < 2 {
		log.Fatal(usage())
	}

	cmd, args := os.Args[1], os.Args[2:]
	switch cmd {
	case "init":
		cmdInit(args)
	case "add":
		cmdAdd(args)
	case "list":
		cmdList(args)
	case "update":
		cmdUpdate(args)
	case "remove":
		cmdRemove(args)
	case "show":
		cmdShow(args)
	case "stats":
		cmdStats(args)
	case "version":
		cmdVersion()
	case "kb":
		cmdKB(storage.NewKBStorage(""), args)
	case "help", "-h", "--help":
		fmt.Print(usage())
	default:
		log.Fatalf("Unknown command: %s\n%s", cmd, usage())
	}
}

// openStore returns the applications store after closing quiet applications.
// skipID is the application the running command targets, left alone.
func openStore(skipID string) *storage.Storage {
	store := storage.New("")
	if err := runAutoClose(store, time.Now(), skipID); err != nil {
		log.Fatalf("Error: %v%s", err, v04Hint(err))
	}
	return store
}

// v04Hint returns a line that sends a v0.4 workspace to the v0.5.0 upgrade
// rather than to deleting the lines this version refuses, or "" otherwise.
func v04Hint(err error) string {
	version, verr := os.ReadFile(filepath.Join(".bragger", "version"))
	v04 := strings.Contains(err.Error(), `unknown field "notes"`) ||
		(verr == nil && strings.TrimSpace(string(version)) != "0.5.0")
	if !v04 {
		return ""
	}
	return "\nThis looks like a bragger v0.4 workspace. Don't remove lines: install v0.5.0 (go install github.com/ewurch/bragger/cmd/bragger@v0.5.0), run its 'bragger upgrade', then use this version."
}

// statusList joins every valid status with sep, for messages and prompts.
func statusList(sep string) string {
	names := make([]string, len(models.AllStatuses))
	for i, s := range models.AllStatuses {
		names[i] = string(s)
	}
	return strings.Join(names, sep)
}

func usage() string {
	return fmt.Sprintf(`bragger - job-search organizer: applications with a timeline and a candidate knowledge base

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

func cmdAdd(args []string) {
	fs := flag.NewFlagSet("add", flag.ExitOnError)
	flags := registerAppFlags(fs)
	fs.Parse(args)
	noStrayArgs(fs)

	if flags.company == "" || flags.role == "" {
		log.Fatal("Error: --company and --role are required")
	}

	if errMsg := flags.validate(); errMsg != "" {
		log.Fatal(errMsg)
	}

	jdContent, err := flags.loadJDContent()
	if err != nil {
		log.Fatalf("Error reading JD file: %v", err)
	}

	app := models.NewApplication(flags.company, flags.role)
	flags.applyToApplication(app, time.Now(), jdContent)

	if err := openStore("").Add(app); err != nil {
		log.Fatalf("Error adding application: %v", err)
	}

	fmt.Printf("\nApplication added successfully!\n")
	fmt.Printf("ID: %s\n", app.ID)
	fmt.Printf("Company: %s\n", app.Company)
	fmt.Printf("Role: %s\n", app.Role)
	fmt.Printf("Status: %s\n", app.Status)
	fmt.Printf("Date Applied: %s\n", app.DateApplied)
}

func cmdList(args []string) {
	fs := flag.NewFlagSet("list", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print applications as JSON")
	fs.Parse(args)
	noStrayArgs(fs)

	apps, err := openStore("").Load()
	if err != nil {
		log.Fatalf("Error loading applications: %v", err)
	}

	if *asJSON {
		printJSON(apps)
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

func cmdShow(args []string) {
	fs := flag.NewFlagSet("show", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print the application as JSON")
	id := parseOptionalPositional(fs, args)
	if id == "" {
		log.Fatal("Usage: bragger show <id> [--json]")
	}

	app, err := openStore("").Get(id)
	if errors.Is(err, os.ErrNotExist) {
		log.Fatalf("Application not found: %s", id)
	}
	if err != nil {
		log.Fatal(err)
	}

	if *asJSON {
		printJSON(app)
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

func cmdUpdate(args []string) {
	fs := flag.NewFlagSet("update", flag.ExitOnError)
	flags := registerAppFlags(fs)
	id, args := idArg(fs, "Usage: bragger update <id> [flags]", args)
	fs.Parse(args)
	noStrayArgs(fs)

	if fs.NFlag() == 0 {
		fmt.Fprintln(os.Stderr, "Usage: bragger update <id> [flags]")
		fs.PrintDefaults()
		os.Exit(1)
	}

	if errMsg := flags.validate(); errMsg != "" {
		log.Fatal(errMsg)
	}

	jdContent, err := flags.loadJDContent()
	if err != nil {
		log.Fatalf("Error reading JD file: %v", err)
	}

	store := openStore(id)
	app, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		log.Fatalf("Application not found: %s", id)
	}
	if err != nil {
		log.Fatal(err)
	}

	err = store.Update(id, func(a *models.Application) {
		flags.applyToApplication(a, time.Now(), jdContent)
		app = a
	})
	if err != nil {
		log.Fatalf("Error updating application: %v", err)
	}

	fmt.Println("Application updated successfully!")
	fmt.Printf("ID: %s\n", app.ID)
	fmt.Printf("Company: %s\n", app.Company)
	fmt.Printf("Role: %s\n", app.Role)
	fmt.Printf("Status: %s\n", app.Status)
	fmt.Printf("Date Applied: %s\n", app.DateApplied)
}

func cmdRemove(args []string) {
	fs := flag.NewFlagSet("remove", flag.ExitOnError)
	id, args := idArg(fs, "Usage: bragger remove <id>", args)
	fs.Parse(args)
	noStrayArgs(fs)

	store := openStore(id)
	app, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		log.Fatalf("Application not found: %s", id)
	}
	if err != nil {
		log.Fatal(err)
	}

	if !confirm(fmt.Sprintf("Remove application for %s at %s?", app.Role, app.Company)) {
		log.Fatal("Cancelled.")
	}

	if err := store.Remove(id); err != nil {
		log.Fatalf("Error removing application: %v", err)
	}

	fmt.Println("Application removed.")
}

func truncate(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-3]) + "..."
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
func cmdStats(args []string) {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print statistics as JSON")
	fs.Parse(args)
	noStrayArgs(fs)

	apps, err := openStore("").Load()
	if err != nil {
		log.Fatalf("Error loading applications: %v", err)
	}

	st := computeStats(apps)

	if *asJSON {
		printJSON(st)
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
