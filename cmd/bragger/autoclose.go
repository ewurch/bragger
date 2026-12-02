package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/ewurch/bragger/internal/models"
	"github.com/ewurch/bragger/internal/storage"
)

// runAutoClose closes quiet applied applications as no-response, saves once if
// any closed, and tells the user on stderr so stdout stays clean for --json.
// The application skipID, the one the running command targets, is left alone.
func runAutoClose(store *storage.Storage, now time.Time, skipID string) error {
	apps, err := store.Load()
	if err != nil {
		return err
	}
	var candidates []*models.Application
	for _, a := range apps {
		if a.ID != skipID {
			candidates = append(candidates, a)
		}
	}
	closed := models.AutoClose(candidates, now)
	if len(closed) == 0 {
		return nil
	}
	if err := store.Save(apps); err != nil {
		return err
	}

	ids := make([]string, len(closed))
	for i, a := range closed {
		ids[i] = a.ID
	}
	noun := "applications"
	if len(closed) == 1 {
		noun = "application"
	}
	fmt.Fprintf(os.Stderr, "Closed %d %s as no-response (no change in 30+ days): %s\n", len(closed), noun, strings.Join(ids, ", "))
	fmt.Fprintf(os.Stderr, "  Got a late reply? bragger update <id> --status interviewing\n")
	return nil
}
