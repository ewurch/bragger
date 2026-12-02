package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/ewurch/bragger/internal/models"
	"github.com/ewurch/bragger/internal/storage"
)

func printKBUsage() {
	fmt.Println(`Candidate Knowledge Base - Manage your profile and contextual information

Usage:
  bragger kb <subcommand> [arguments]

Subcommands:
  show [filter]            Show knowledge base entries (all, or those whose type or category matches)
                           Add --json for machine-readable output
  add                      Add a new KB entry
  update <id>              Update an existing KB entry
  remove <id>              Remove a KB entry

Flags for add/update:
  --type         Entry type: "profile" or "context" (required for add)
  --category     Category (required). Profile: contact, experience, education, skills, certifications, languages
  --data         JSON data for profile entries (e.g., '{"name":"John","email":"john@example.com"}')
  --content      Text content for context entries
  --source       Source of information (e.g., "cv-import", "user", "app-xxx")

Profile Categories & Required Fields:
  contact:        name, email (optional: phone, location, linkedin, github, website)
  experience:     company, role, start_date (optional: end_date, location, description, highlights)
  education:      institution, degree (optional: field, start_date, end_date, gpa)
  skills:         (optional: languages, frameworks, tools, databases, cloud, other)
  certifications: name (optional: issuer, date, expiry_date, credential_id)
  languages:      language (optional: proficiency)

Examples:
  bragger kb show                                    # Show all KB entries
  bragger kb show profile                            # Show profile entries only
  bragger kb show context                            # Show context entries only

  # Add contact info
  bragger kb add --type profile --category contact --source "cv-import" \
    --data '{"name":"John Doe","email":"john@example.com","location":"New York"}'

  # Add work experience
  bragger kb add --type profile --category experience --source "cv-import" \
    --data '{"company":"Acme Corp","role":"Senior Engineer","start_date":"2020-01","end_date":"present"}'

  # Add contextual information
  bragger kb add --type context --category achievement --source "user" \
    --content "Led migration to microservices, reducing latency by 40%"

  bragger kb update kb-a1b2c3d4 --content "Updated achievement description"
  bragger kb remove kb-a1b2c3d4`)
}

// kbFlags holds flags for kb add/update commands
type kbFlags struct {
	entryType string
	category  string
	data      string
	content   string
	source    string
}

func registerKBFlags(fs *flag.FlagSet) *kbFlags {
	f := &kbFlags{}
	fs.StringVar(&f.entryType, "type", "", "Entry type: profile or context")
	fs.StringVar(&f.category, "category", "", "Category (e.g., contact, experience, skills, achievement)")
	fs.StringVar(&f.data, "data", "", "JSON data for profile entries")
	fs.StringVar(&f.content, "content", "", "Text content for context entries")
	fs.StringVar(&f.source, "source", "", "Source of information")
	return f
}

func (f *kbFlags) hasAnyFlag() bool {
	return f.entryType != "" || f.category != "" || f.data != "" || f.content != "" || f.source != ""
}

func cmdKB(store *storage.KBStorage, subcommand string, args []string) {
	switch subcommand {
	case "show":
		cmdKBShow(store, args)
	case "add":
		cmdKBAdd(store, args)
	case "update":
		if len(args) < 1 {
			fmt.Println("Usage: bragger kb update <id> [flags]")
			os.Exit(1)
		}
		cmdKBUpdate(store, args[0], args[1:])
	case "remove":
		if len(args) < 1 {
			fmt.Println("Usage: bragger kb remove <id>")
			os.Exit(1)
		}
		cmdKBRemove(store, args[0])
	default:
		fmt.Printf("Unknown kb subcommand: %s\n", subcommand)
		printKBUsage()
		os.Exit(1)
	}
}

func cmdKBShow(store *storage.KBStorage, args []string) {
	fs := flag.NewFlagSet("kb show", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print entries as JSON")
	filter, err := parseOptionalPositional(fs, args)
	if err != nil {
		os.Exit(1)
	}

	all, err := store.Load()
	if err != nil {
		if *asJSON {
			fmt.Fprintf(os.Stderr, "Error loading knowledge base: %v\n", err)
		} else {
			fmt.Printf("Error loading knowledge base: %v\n", err)
		}
		os.Exit(1)
	}

	entries := []*models.KBEntry{}
	for _, e := range all {
		if filter == "" || string(e.Type) == filter || e.Category == filter {
			entries = append(entries, e)
		}
	}

	if *asJSON {
		exitOnJSONError(printJSON(entries))
		return
	}

	if len(entries) == 0 {
		fmt.Println("No entries.")
		return
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tTYPE\tCATEGORY\tSUMMARY")
	for _, e := range entries {
		summary := e.Content
		if e.Type == models.KBTypeProfile {
			data, _ := json.Marshal(e.Data)
			summary = string(data)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", e.ID, e.Type, e.Category, truncate(summary, 60))
	}
	w.Flush()
	fmt.Printf("\n%d entries\n", len(entries))
}

func cmdKBAdd(store *storage.KBStorage, args []string) {
	fs := flag.NewFlagSet("kb add", flag.ExitOnError)
	flags := registerKBFlags(fs)
	fs.Parse(args)

	if !flags.hasAnyFlag() {
		fmt.Println("Error: flags required. Use --type, --category, and --data or --content")
		printKBUsage()
		os.Exit(1)
	}

	// Validate type
	if flags.entryType == "" {
		fmt.Println("Error: --type is required (profile or context)")
		os.Exit(1)
	}

	entryType := models.KBEntryType(flags.entryType)
	if !entryType.IsValid() {
		fmt.Println("Error: --type must be 'profile' or 'context'")
		os.Exit(1)
	}

	// Validate category
	if flags.category == "" {
		fmt.Println("Error: --category is required")
		os.Exit(1)
	}

	var entry *models.KBEntry

	if entryType == models.KBTypeProfile {
		// Validate profile category
		cat := models.ProfileCategory(flags.category)
		if !cat.IsValid() {
			fmt.Println("Error: invalid profile category. Must be one of: contact, experience, education, skills, certifications, languages")
			os.Exit(1)
		}

		if flags.data == "" {
			fmt.Println("Error: --data is required for profile entries")
			os.Exit(1)
		}

		// Parse and validate data based on category
		data, err := parseAndValidateProfileData(cat, flags.data)
		if err != nil {
			fmt.Printf("Error: %v\n", err)
			os.Exit(1)
		}

		entry = models.NewProfileEntry(cat, data, flags.source)
	} else {
		// Context entry
		if flags.content == "" {
			fmt.Println("Error: --content is required for context entries")
			os.Exit(1)
		}

		entry = models.NewContextEntry(flags.category, flags.content, flags.source)
	}

	if err := store.Add(entry); err != nil {
		fmt.Printf("Error adding entry: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Entry added successfully!")
	fmt.Printf("ID: %s\n", entry.ID)
	fmt.Printf("Type: %s\n", entry.Type)
	fmt.Printf("Category: %s\n", entry.Category)
}

func parseAndValidateProfileData(category models.ProfileCategory, jsonData string) (any, error) {
	switch category {
	case models.CategoryContact:
		var data models.ContactData
		if err := json.Unmarshal([]byte(jsonData), &data); err != nil {
			return nil, fmt.Errorf("invalid JSON for contact: %v", err)
		}
		if err := data.Validate(); err != nil {
			return nil, err
		}
		return data, nil

	case models.CategoryExperience:
		var data models.ExperienceEntry
		if err := json.Unmarshal([]byte(jsonData), &data); err != nil {
			return nil, fmt.Errorf("invalid JSON for experience: %v", err)
		}
		if err := data.Validate(); err != nil {
			return nil, err
		}
		return data, nil

	case models.CategoryEducation:
		var data models.EducationEntry
		if err := json.Unmarshal([]byte(jsonData), &data); err != nil {
			return nil, fmt.Errorf("invalid JSON for education: %v", err)
		}
		if err := data.Validate(); err != nil {
			return nil, err
		}
		return data, nil

	case models.CategorySkills:
		var data models.SkillsData
		if err := json.Unmarshal([]byte(jsonData), &data); err != nil {
			return nil, fmt.Errorf("invalid JSON for skills: %v", err)
		}
		if err := data.Validate(); err != nil {
			return nil, err
		}
		return data, nil

	case models.CategoryCertifications:
		var data models.CertificationEntry
		if err := json.Unmarshal([]byte(jsonData), &data); err != nil {
			return nil, fmt.Errorf("invalid JSON for certification: %v", err)
		}
		if err := data.Validate(); err != nil {
			return nil, err
		}
		return data, nil

	case models.CategoryLanguages:
		var data models.LanguageEntry
		if err := json.Unmarshal([]byte(jsonData), &data); err != nil {
			return nil, fmt.Errorf("invalid JSON for language: %v", err)
		}
		if err := data.Validate(); err != nil {
			return nil, err
		}
		return data, nil

	default:
		return nil, fmt.Errorf("unknown category: %s", category)
	}
}

func cmdKBUpdate(store *storage.KBStorage, id string, args []string) {
	entry, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Printf("Entry not found: %s\n", id)
		os.Exit(1)
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	fs := flag.NewFlagSet("kb update", flag.ExitOnError)
	flags := registerKBFlags(fs)
	fs.Parse(args)

	if !flags.hasAnyFlag() {
		fmt.Println("Error: at least one flag required for update")
		os.Exit(1)
	}

	// Update fields based on entry type
	if entry.Type == models.KBTypeProfile {
		if flags.data != "" {
			cat := models.ProfileCategory(entry.Category)
			data, err := parseAndValidateProfileData(cat, flags.data)
			if err != nil {
				fmt.Printf("Error: %v\n", err)
				os.Exit(1)
			}
			entry.Data = data
		}
	} else {
		if flags.content != "" {
			entry.Content = flags.content
		}
	}

	if flags.category != "" {
		entry.Category = flags.category
	}
	if flags.source != "" {
		entry.Source = flags.source
	}

	err = store.Update(id, func(e *models.KBEntry) {
		e.Category = entry.Category
		e.Data = entry.Data
		e.Content = entry.Content
		e.Source = entry.Source
	})
	if err != nil {
		fmt.Printf("Error updating entry: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Entry updated successfully!")
	fmt.Printf("ID: %s\n", entry.ID)
	fmt.Printf("Type: %s\n", entry.Type)
	fmt.Printf("Category: %s\n", entry.Category)
}

func cmdKBRemove(store *storage.KBStorage, id string) {
	entry, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		fmt.Printf("Entry not found: %s\n", id)
		os.Exit(1)
	}
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	// Show what will be deleted
	if !confirm(fmt.Sprintf("Remove entry %s (%s/%s)?", entry.ID, entry.Type, entry.Category)) {
		fmt.Println("Cancelled.")
		return
	}

	if err := store.Remove(id); err != nil {
		fmt.Printf("Error removing entry: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("Entry removed.")
}
