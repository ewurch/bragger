package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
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
	fs.StringVar(&f.status, "status", "", "Application status (applied/interviewing/rejected/offer)")
	fs.StringVar(&f.date, "date", "", "Date applied (YYYY-MM-DD format)")
	fs.StringVar(&f.jdURL, "jd-url", "", "Job description URL")
	fs.StringVar(&f.jdContent, "jd-content", "", "Job description text (inline)")
	fs.StringVar(&f.jdFile, "jd-file", "", "Path to file containing job description")
	fs.StringVar(&f.companyURL, "company-url", "", "Company website")
	fs.StringVar(&f.resumePath, "resume-path", "", "Path to resume file")
	fs.StringVar(&f.notes, "notes", "", "Notes about application")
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
			return "Error: --status must be one of: applied, interviewing, rejected, offer"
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

// applyToApplication applies non-empty flag values to an application
func (f *appFlags) applyToApplication(app *models.Application) error {
	if f.company != "" {
		app.Company = f.company
	}
	if f.role != "" {
		app.Role = f.role
	}
	if f.status != "" {
		app.Status = models.Status(f.status)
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
		app.Notes = f.notes
	}

	// Handle JD content (from file or inline)
	jdContent, err := f.loadJDContent()
	if err != nil {
		return fmt.Errorf("Error reading JD file: %v", err)
	}
	if jdContent != "" {
		app.JDContent = jdContent
	}

	return nil
}

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	// Check for outdated workspace (skip for init/upgrade/help/version)
	cmd := os.Args[1]
	if cmd != "init" && cmd != "upgrade" && cmd != "help" && cmd != "version" {
		checkAndWarnOutdatedWorkspace()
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
  remove <id>      Remove an application
  stats            Show application statistics (--json for machine-readable output)
  kb <subcommand>  Manage candidate knowledge base (run 'bragger kb' for details)
  upgrade          Upgrade workspace to latest version
  version          Show CLI and workspace version
  help             Show this help message

Flags for add command (optional - without flags, runs interactively):
  --company        Company name (required with flags)
  --role           Job title (required with flags)
  --status         Status: applied, interviewing, rejected, offer (default: applied)
  --date           Date applied in YYYY-MM-DD format (default: today)
  --jd-url         Job description URL
  --jd-content     Job description text (inline)
  --jd-file        Path to file containing job description
  --company-url    Company website
  --resume-path    Path to resume file
  --notes          Notes about application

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

		app = models.NewApplication(flags.company, flags.role)
		if err := flags.applyToApplication(app); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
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
		app.Notes = strings.TrimSpace(notes)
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
	if app.Notes != "" {
		fmt.Printf("Notes:        %s\n", app.Notes)
	}

	fmt.Printf("Created:      %s\n", app.CreatedAt.Format(time.RFC3339))
	fmt.Printf("Updated:      %s\n", app.UpdatedAt.Format(time.RFC3339))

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

	if flags.hasAnyFlag() {
		// Flag mode: validate and apply
		if errMsg := flags.validate(); errMsg != "" {
			fmt.Println(errMsg)
			os.Exit(1)
		}

		if err := flags.applyToApplication(app); err != nil {
			fmt.Println(err)
			os.Exit(1)
		}

		// Save the updated application
		err = store.Update(id, func(a *models.Application) {
			a.Company = app.Company
			a.Role = app.Role
			a.Status = app.Status
			a.DateApplied = app.DateApplied
			a.JDURL = app.JDURL
			a.JDContent = app.JDContent
			a.CompanyURL = app.CompanyURL
			a.ResumePath = app.ResumePath
			a.Notes = app.Notes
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
		fmt.Print("New status (applied/interviewing/rejected/offer) [enter to skip]: ")
		status, _ := reader.ReadString('\n')
		status = strings.TrimSpace(status)

		if status != "" {
			newStatus := models.Status(status)
			if !newStatus.IsValid() {
				fmt.Println("Invalid status. Must be: applied, interviewing, rejected, or offer")
				os.Exit(1)
			}

			err = store.Update(id, func(a *models.Application) {
				a.Status = newStatus
			})
			if err != nil {
				fmt.Printf("Error updating application: %v\n", err)
				os.Exit(1)
			}

			fmt.Printf("Status updated to: %s\n", newStatus)
		}

		fmt.Printf("Current notes: %s\n", app.Notes)
		fmt.Print("New notes [enter to skip]: ")
		notes, _ := reader.ReadString('\n')
		notes = strings.TrimSpace(notes)

		if notes != "" {
			err = store.Update(id, func(a *models.Application) {
				a.Notes = notes
			})
			if err != nil {
				fmt.Printf("Error updating notes: %v\n", err)
				os.Exit(1)
			}
			fmt.Println("Notes updated.")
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
		Total: len(apps),
		ByStatus: map[string]int{
			string(models.StatusApplied):      0,
			string(models.StatusInterviewing): 0,
			string(models.StatusRejected):     0,
			string(models.StatusOffer):        0,
		},
		ByMonth: map[string]int{},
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
	statuses := []models.Status{
		models.StatusApplied,
		models.StatusInterviewing,
		models.StatusRejected,
		models.StatusOffer,
	}

	for _, status := range statuses {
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

// checkAndWarnOutdatedWorkspace prints a warning to stderr if the workspace
// has outdated templates. Can be suppressed with BRAGGER_NO_UPGRADE_NOTICE=1.
func checkAndWarnOutdatedWorkspace() {
	// Check if warning is suppressed via environment variable
	if os.Getenv("BRAGGER_NO_UPGRADE_NOTICE") == "1" {
		return
	}

	cwd, err := os.Getwd()
	if err != nil {
		return // silently fail
	}

	versionFile := filepath.Join(cwd, ".bragger", "version")
	versionBytes, err := os.ReadFile(versionFile)
	if err != nil {
		return // workspace not initialized or no version file
	}

	currentVersion := strings.TrimSpace(string(versionBytes))
	if currentVersion != templates.Version {
		fmt.Fprintf(os.Stderr,
			"Note: Workspace templates are outdated (v%s -> v%s). Run 'bragger upgrade' to update.\n\n",
			currentVersion, templates.Version)
	}
}
