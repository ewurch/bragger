package storage

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ewurch/bragger/internal/models"
)

func setupKBTestStorage(t *testing.T) (*KBStorage, string, func()) {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "kb-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	filePath := filepath.Join(tmpDir, "test-kb.jsonl")
	store := NewKBStorage(filePath)

	cleanup := func() {
		os.RemoveAll(tmpDir)
	}

	return store, filePath, cleanup
}

func TestKBStorageAddAndLoad(t *testing.T) {
	store, _, cleanup := setupKBTestStorage(t)
	defer cleanup()

	entry := models.NewProfileEntry("contact", map[string]any{
		"name":  "John Doe",
		"email": "john@example.com",
	}, "test")

	// Add entry
	if err := store.Add(entry); err != nil {
		t.Fatalf("failed to add entry: %v", err)
	}

	// Load and verify
	entries, err := store.Load()
	if err != nil {
		t.Fatalf("failed to load entries: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf("expected 1 entry, got %d", len(entries))
	}

	loaded := entries[0]
	if loaded.ID != entry.ID {
		t.Errorf("expected ID %q, got %q", entry.ID, loaded.ID)
	}
	if loaded.Type != models.KBTypeProfile {
		t.Errorf("expected type profile, got %q", loaded.Type)
	}
	if loaded.Category != "contact" {
		t.Errorf("expected category contact, got %q", loaded.Category)
	}
}
