package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/ewurch/bragger/internal/models"
	"github.com/ewurch/bragger/internal/storage"
)

// profileCategories fixes the order of the help text; the field table is a map.
var profileCategories = []string{"contact", "experience", "education", "skills", "certifications", "languages"}

func profileFieldLines() string {
	var b strings.Builder
	for _, c := range profileCategories {
		spec := models.ProfileFields[c]
		required := "none"
		if len(spec.Required) > 0 {
			required = strings.Join(spec.Required, ", ")
		}
		fmt.Fprintf(&b, "  %-15s required: %s; optional: %s", c+":", required, strings.Join(spec.Optional, ", "))
		if len(spec.Lists) > 0 {
			fmt.Fprintf(&b, "; lists of strings: %s", strings.Join(spec.Lists, ", "))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func kbUsage() string {
	return strings.Replace(`Candidate Knowledge Base - Manage your profile and contextual information

Usage:
  bragger kb <subcommand> [arguments]

Subcommands:
  show [filter]            Show knowledge base entries (all, or those whose type or category matches)
                           Add --json for machine-readable output
  add                      Add a new KB entry
  update <id>              Update an existing KB entry
  remove <id>              Remove a KB entry

Flags for add/update:
  --category     Category (required for add). A profile category (below) makes a profile entry
                 that takes --data; any other category makes a context entry that takes --content
  --data         JSON object for profile entries (e.g., '{"name":"Jane Roe","email":"jane@example.com"}')
                 On update, --data replaces the whole object: send every field, not just the changed ones
  --content      Text for context entries
  --source       Where the fact came from (free text)

Profile categories and fields:
@FIELDS@
Examples:
  bragger kb show                                    # Show all KB entries
  bragger kb show profile                            # Show profile entries only
  bragger kb show context                            # Show context entries only

  # Add contact info
  bragger kb add --category contact --source "cv" \
    --data '{"name":"Jane Roe","email":"jane@example.com","location":"New York"}'

  # Add work experience
  bragger kb add --category experience --source "cv" \
    --data '{"company":"Acme Corp","role":"Senior Engineer","start_date":"2020-01","end_date":"present"}'

  # Add contextual information
  bragger kb add --category achievement --source "user" \
    --content "Led migration to microservices, reducing latency by 40%"

  bragger kb update kb-a1b2c3d4 --content "Updated achievement description"
  bragger kb remove kb-a1b2c3d4
`, "@FIELDS@\n", profileFieldLines()+"\n", 1)
}

// kbFlags holds flags for kb add/update commands
type kbFlags struct {
	category string
	data     string
	content  string
	source   string
}

func registerKBFlags(fs *flag.FlagSet) *kbFlags {
	f := &kbFlags{}
	fs.StringVar(&f.category, "category", "", "Category (a profile category, or any name for a context entry)")
	fs.StringVar(&f.data, "data", "", "JSON object for profile entries")
	fs.StringVar(&f.content, "content", "", "Text for context entries")
	fs.StringVar(&f.source, "source", "", "Where the fact came from (free text)")
	return f
}

func cmdKB(store *storage.KBStorage, args []string) {
	if len(args) == 0 {
		fmt.Print(kbUsage())
		return
	}
	subcommand, args := args[0], args[1:]
	switch subcommand {
	case "help", "-h", "--help":
		fmt.Print(kbUsage())
	case "show":
		cmdKBShow(store, args)
	case "add":
		cmdKBAdd(store, args)
	case "update":
		cmdKBUpdate(store, args)
	case "remove":
		cmdKBRemove(store, args)
	default:
		log.Fatalf("Unknown kb subcommand: %s\n%s", subcommand, kbUsage())
	}
}

func cmdKBShow(store *storage.KBStorage, args []string) {
	fs := flag.NewFlagSet("kb show", flag.ExitOnError)
	asJSON := fs.Bool("json", false, "Print entries as JSON")
	filter := parseOptionalPositional(fs, args)

	all, err := store.Load()
	if err != nil {
		log.Fatalf("Error loading knowledge base: %v", err)
	}

	entries := []*models.KBEntry{}
	for _, e := range all {
		if filter == "" || string(e.Type) == filter || e.Category == filter {
			entries = append(entries, e)
		}
	}

	if *asJSON {
		printJSON(entries)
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
			var b strings.Builder
			enc := json.NewEncoder(&b)
			enc.SetEscapeHTML(false)
			enc.Encode(e.Data)
			summary = strings.TrimSuffix(b.String(), "\n")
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
	noStrayArgs(fs)

	if flags.category == "" {
		log.Fatal("Error: --category is required")
	}

	var entry *models.KBEntry
	if models.IsProfileCategory(flags.category) {
		if flags.content != "" {
			log.Fatalf("Error: --content is for context entries; %s is a profile category, use --data", flags.category)
		}
		if flags.data == "" {
			log.Fatalf("Error: --data is required for the %s category", flags.category)
		}
		data, err := models.CheckProfileData(flags.category, flags.data)
		if err != nil {
			log.Fatalf("Error: %v", err)
		}
		entry = models.NewProfileEntry(flags.category, data, flags.source)
	} else {
		if flags.data != "" {
			log.Fatalf("Error: --data is only for profile categories (%s); %s is a context category, use --content", strings.Join(profileCategories, ", "), flags.category)
		}
		if flags.content == "" {
			log.Fatalf("Error: --content is required for the %s category", flags.category)
		}
		entry = models.NewContextEntry(flags.category, flags.content, flags.source)
	}

	if err := store.Add(entry); err != nil {
		log.Fatalf("Error adding entry: %v", err)
	}

	fmt.Println("Entry added successfully!")
	fmt.Printf("ID: %s\n", entry.ID)
	fmt.Printf("Type: %s\n", entry.Type)
	fmt.Printf("Category: %s\n", entry.Category)
}

func cmdKBUpdate(store *storage.KBStorage, args []string) {
	fs := flag.NewFlagSet("kb update", flag.ExitOnError)
	flags := registerKBFlags(fs)
	id, args := idArg(fs, "Usage: bragger kb update <id> [flags]", args)
	fs.Parse(args)
	noStrayArgs(fs)

	entry, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		log.Fatalf("Entry not found: %s", id)
	}
	if err != nil {
		log.Fatal(err)
	}

	if fs.NFlag() == 0 {
		log.Fatal("Error: at least one flag required for update")
	}

	// The stored type decides what may change, whatever the category implies today.
	var data map[string]any
	if entry.Type == models.KBTypeProfile {
		if flags.content != "" {
			log.Fatalf("Error: --content is for context entries; entry %s holds --data", id)
		}
		if flags.category != "" {
			log.Fatal("Error: --category cannot change on a profile entry")
		}
		if flags.data != "" {
			if models.IsProfileCategory(entry.Category) {
				data, err = models.CheckProfileData(entry.Category, flags.data)
			} else {
				// Stored as a profile entry under a category with no field table.
				data, err = models.DecodeDataObject(flags.data)
			}
			if err != nil {
				log.Fatalf("Error: %v", err)
			}
		}
	} else {
		if flags.data != "" {
			log.Fatalf("Error: --data is only for profile entries; entry %s holds --content", id)
		}
		if models.IsProfileCategory(flags.category) {
			log.Fatalf("Error: --category %s is a profile category; a context entry cannot take it", flags.category)
		}
	}

	err = store.Update(id, func(e *models.KBEntry) {
		if data != nil {
			e.Data = data
		}
		if flags.content != "" {
			e.Content = flags.content
		}
		if flags.category != "" {
			e.Category = flags.category
		}
		if flags.source != "" {
			e.Source = flags.source
		}
		entry = e
	})
	if err != nil {
		log.Fatalf("Error updating entry: %v", err)
	}

	fmt.Println("Entry updated successfully!")
	fmt.Printf("ID: %s\n", entry.ID)
	fmt.Printf("Type: %s\n", entry.Type)
	fmt.Printf("Category: %s\n", entry.Category)
}

func cmdKBRemove(store *storage.KBStorage, args []string) {
	fs := flag.NewFlagSet("kb remove", flag.ExitOnError)
	id, args := idArg(fs, "Usage: bragger kb remove <id>", args)
	fs.Parse(args)
	noStrayArgs(fs)

	entry, err := store.Get(id)
	if errors.Is(err, os.ErrNotExist) {
		log.Fatalf("Entry not found: %s", id)
	}
	if err != nil {
		log.Fatal(err)
	}

	// Show what will be deleted
	if !confirm(fmt.Sprintf("Remove entry %s (%s/%s)?", entry.ID, entry.Type, entry.Category)) {
		log.Fatal("Cancelled.")
	}

	if err := store.Remove(id); err != nil {
		log.Fatalf("Error removing entry: %v", err)
	}

	fmt.Println("Entry removed.")
}
