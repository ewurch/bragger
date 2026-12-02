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

func TestKBStorageNew(t *testing.T) {
	t.Run("default path", func(t *testing.T) {
		store := NewKBStorage("")
		if store.filePath != DefaultKBFilePath {
			t.Errorf("expected default path %q, got %q", DefaultKBFilePath, store.filePath)
		}
	})

	t.Run("custom path", func(t *testing.T) {
		customPath := "/tmp/custom-kb.jsonl"
		store := NewKBStorage(customPath)
		if store.filePath != customPath {
			t.Errorf("expected path %q, got %q", customPath, store.filePath)
		}
	})
}

func TestKBStorageAddAndLoad(t *testing.T) {
	store, _, cleanup := setupKBTestStorage(t)
	defer cleanup()

	entry := models.NewProfileEntry(models.CategoryContact, models.ContactData{
		Name:  "John Doe",
		Email: "john@example.com",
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
	if loaded.Category != string(models.CategoryContact) {
		t.Errorf("expected category contact, got %q", loaded.Category)
	}
}

func TestKBStorageLoadEmpty(t *testing.T) {
	store, _, cleanup := setupKBTestStorage(t)
	defer cleanup()

	entries, err := store.Load()
	if err != nil {
		t.Fatalf("failed to load from non-existent file: %v", err)
	}

	if len(entries) != 0 {
		t.Errorf("expected 0 entries, got %d", len(entries))
	}
}

func TestKBStorageGet(t *testing.T) {
	store, _, cleanup := setupKBTestStorage(t)
	defer cleanup()

	entry := models.NewContextEntry("achievement", "Led a team", "user")
	store.Add(entry)

	t.Run("existing ID", func(t *testing.T) {
		found, err := store.Get(entry.ID)
		if err != nil {
			t.Fatalf("failed to get entry: %v", err)
		}
		if found.Content != "Led a team" {
			t.Errorf("expected content 'Led a team', got %q", found.Content)
		}
	})

	t.Run("non-existing ID", func(t *testing.T) {
		_, err := store.Get("kb-nonexistent")
		if err == nil {
			t.Error("expected error for non-existent ID")
		}
	})
}

func TestKBStorageUpdate(t *testing.T) {
	store, _, cleanup := setupKBTestStorage(t)
	defer cleanup()

	entry := models.NewContextEntry("achievement", "Original content", "user")
	store.Add(entry)

	t.Run("update content", func(t *testing.T) {
		err := store.Update(entry.ID, func(e *models.KBEntry) {
			e.Content = "Updated content"
		})
		if err != nil {
			t.Fatalf("failed to update: %v", err)
		}

		updated, _ := store.Get(entry.ID)
		if updated.Content != "Updated content" {
			t.Errorf("expected content 'Updated content', got %q", updated.Content)
		}
	})

	t.Run("update non-existing ID", func(t *testing.T) {
		err := store.Update("kb-nonexistent", func(e *models.KBEntry) {
			e.Content = "test"
		})
		if err == nil {
			t.Error("expected error for non-existent ID")
		}
	})
}

func TestKBStorageRemove(t *testing.T) {
	store, _, cleanup := setupKBTestStorage(t)
	defer cleanup()

	entry1 := models.NewContextEntry("achievement", "First", "user")
	entry2 := models.NewContextEntry("achievement", "Second", "user")
	store.Add(entry1)
	store.Add(entry2)

	t.Run("remove existing", func(t *testing.T) {
		err := store.Remove(entry1.ID)
		if err != nil {
			t.Fatalf("failed to remove: %v", err)
		}

		entries, _ := store.Load()
		if len(entries) != 1 {
			t.Errorf("expected 1 entry, got %d", len(entries))
		}
		if entries[0].ID != entry2.ID {
			t.Errorf("expected remaining entry to be entry2")
		}
	})

	t.Run("remove non-existing", func(t *testing.T) {
		err := store.Remove("kb-nonexistent")
		if err == nil {
			t.Error("expected error for non-existent ID")
		}
	})
}
