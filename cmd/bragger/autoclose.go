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
// It takes the lock only when a first, unlocked read finds something to close.
func runAutoClose(store *storage.Storage, now time.Time, skipID string) error {
	apps, err := store.Load()
	if err != nil {
		return err
	}
	if len(closeQuiet(apps, now, skipID)) == 0 {
		return nil
	}
	var closed []*models.Application
	err = store.Modify(func(apps []*models.Application) ([]*models.Application, error) {
		if closed = closeQuiet(apps, now, skipID); len(closed) == 0 {
			return nil, nil
		}
		return apps, nil
	})
	if err != nil || len(closed) == 0 {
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

// closeQuiet auto-closes the quiet applications in apps other than skipID and
// returns them.
func closeQuiet(apps []*models.Application, now time.Time, skipID string) []*models.Application {
	var candidates []*models.Application
	for _, a := range apps {
		if a.ID != skipID {
			candidates = append(candidates, a)
		}
	}
	return models.AutoClose(candidates, now)
}
