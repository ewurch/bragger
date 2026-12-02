package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ewurch/bragger/internal/models"
)

func setupTestStorage(t *testing.T) (*Storage, string, func()) {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "app-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	filePath := filepath.Join(tmpDir, "test-applications.jsonl")
	store := New(filePath)

	cleanup := func() {
		os.RemoveAll(tmpDir)
	}

	return store, filePath, cleanup
}

func TestStorageNew(t *testing.T) {
	t.Run("default path", func(t *testing.T) {
		store := New("")
		if store.path != DefaultFilePath {
			t.Errorf("expected default path %q, got %q", DefaultFilePath, store.path)
		}
	})

	t.Run("custom path", func(t *testing.T) {
		customPath := "/tmp/custom.jsonl"
		store := New(customPath)
		if store.path != customPath {
			t.Errorf("expected path %q, got %q", customPath, store.path)
		}
	})
}

func TestStorageAddAndLoad(t *testing.T) {
	store, _, cleanup := setupTestStorage(t)
	defer cleanup()

	app := models.NewApplication("TestCorp", "Engineer")
	app.JDURL = "https://example.com/job"
	app.JDContent = "Test job description"
	app.AddNote("Test notes", time.Now())

	// Add application
	if err := store.Add(app); err != nil {
		t.Fatalf("failed to add application: %v", err)
	}

	// Load and verify
	apps, err := store.Load()
	if err != nil {
		t.Fatalf("failed to load applications: %v", err)
	}

	if len(apps) != 1 {
		t.Fatalf("expected 1 application, got %d", len(apps))
	}

	loaded := apps[0]
	if loaded.Company != "TestCorp" {
		t.Errorf("expected company TestCorp, got %q", loaded.Company)
	}
	if loaded.Role != "Engineer" {
		t.Errorf("expected role Engineer, got %q", loaded.Role)
	}
	if loaded.JDURL != "https://example.com/job" {
		t.Errorf("expected JDURL, got %q", loaded.JDURL)
	}
	if loaded.JDContent != "Test job description" {
		t.Errorf("expected JDContent, got %q", loaded.JDContent)
	}
}

func TestStorageLoadEmpty(t *testing.T) {
	store, _, cleanup := setupTestStorage(t)
	defer cleanup()

	apps, err := store.Load()
	if err != nil {
		t.Fatalf("failed to load from non-existent file: %v", err)
	}

	if len(apps) != 0 {
		t.Errorf("expected 0 applications, got %d", len(apps))
	}
}

func TestStorageGet(t *testing.T) {
	store, _, cleanup := setupTestStorage(t)
	defer cleanup()

	app := models.NewApplication("TestCorp", "Engineer")
	store.Add(app)

	t.Run("existing ID", func(t *testing.T) {
		found, err := store.Get(app.ID)
		if err != nil {
			t.Fatalf("failed to get application: %v", err)
		}
		if found.Company != "TestCorp" {
			t.Errorf("expected company TestCorp, got %q", found.Company)
		}
	})

	t.Run("non-existing ID", func(t *testing.T) {
		_, err := store.Get("app-nonexistent")
		if err == nil {
			t.Error("expected error for non-existent ID")
		}
	})
}

func TestStorageUpdate(t *testing.T) {
	store, _, cleanup := setupTestStorage(t)
	defer cleanup()

	app := models.NewApplication("TestCorp", "Engineer")
	store.Add(app)

	t.Run("update status", func(t *testing.T) {
		err := store.Update(app.ID, func(a *models.Application) {
			a.SetStatus(models.StatusInterviewing, time.Now(), false)
		})
		if err != nil {
			t.Fatalf("failed to update: %v", err)
		}

		updated, _ := store.Get(app.ID)
		if updated.Status != models.StatusInterviewing {
			t.Errorf("expected status interviewing, got %q", updated.Status)
		}
	})

	t.Run("update notes", func(t *testing.T) {
		err := store.Update(app.ID, func(a *models.Application) {
			a.AddNote("Updated notes", time.Now())
		})
		if err != nil {
			t.Fatalf("failed to update: %v", err)
		}

		updated, _ := store.Get(app.ID)
		last := updated.History[len(updated.History)-1]
		if last.Note != "Updated notes" {
			t.Errorf("expected last note 'Updated notes', got %q", last.Note)
		}
	})

	t.Run("update non-existing ID", func(t *testing.T) {
		err := store.Update("app-nonexistent", func(a *models.Application) {
			a.AddNote("test", time.Now())
		})
		if err == nil {
			t.Error("expected error for non-existent ID")
		}
	})
}

func TestStorageRemove(t *testing.T) {
	store, _, cleanup := setupTestStorage(t)
	defer cleanup()

	app1 := models.NewApplication("Company1", "Role1")
	app2 := models.NewApplication("Company2", "Role2")
	store.Add(app1)
	store.Add(app2)

	t.Run("remove existing", func(t *testing.T) {
		err := store.Remove(app1.ID)
		if err != nil {
			t.Fatalf("failed to remove: %v", err)
		}

		apps, _ := store.Load()
		if len(apps) != 1 {
			t.Errorf("expected 1 application, got %d", len(apps))
		}
		if apps[0].ID != app2.ID {
			t.Errorf("expected remaining app to be app2")
		}
	})

	t.Run("remove non-existing", func(t *testing.T) {
		err := store.Remove("app-nonexistent")
		if err == nil {
			t.Error("expected error for non-existent ID")
		}
	})
}

func TestStorageMultilineJDContent(t *testing.T) {
	store, _, cleanup := setupTestStorage(t)
	defer cleanup()

	multilineJD := `Senior Software Engineer

About the Role:
We are looking for an experienced engineer.

Requirements:
- 5+ years experience
- Strong Go skills
- Experience with distributed systems`

	app := models.NewApplication("TestCorp", "Senior Engineer")
	app.JDContent = multilineJD

	if err := store.Add(app); err != nil {
		t.Fatalf("failed to add: %v", err)
	}

	loaded, err := store.Get(app.ID)
	if err != nil {
		t.Fatalf("failed to get: %v", err)
	}

	if loaded.JDContent != multilineJD {
		t.Errorf("multiline JD content not preserved.\nExpected:\n%s\n\nGot:\n%s", multilineJD, loaded.JDContent)
	}
}

func TestStorageLoadRefusesStatusMismatch(t *testing.T) {
	store, path, cleanup := setupTestStorage(t)
	defer cleanup()

	content := `{"id":"app-a","company":"B","role":"R","status":"applied","date_applied":"2026-01-01"}` + "\n" +
		`{"id":"app-b","company":"C","role":"R","status":"offer","date_applied":"2026-01-02"}` + "\n"
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	_, err := store.Load()
	if err == nil || !strings.Contains(err.Error(), "line 2") {
		t.Fatalf("expected error naming line 2, got %v", err)
	}
}

func TestStorageLoadValidateFailureHasOneSuffix(t *testing.T) {
	store, path, cleanup := setupTestStorage(t)
	defer cleanup()
	line := `{"id":"app-aaaa0001","company":"Acme","role":"Engineer","status":"bogus","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0644); err != nil {
		t.Fatal(err)
	}
	_, err := store.Load()
	if err == nil {
		t.Fatal("expected error")
	}
	const suffix = ". Fix or remove that line; bragger will not read or save the file until then."
	if !strings.Contains(err.Error(), "unknown status") || !strings.HasSuffix(err.Error(), suffix) || strings.Contains(err.Error(), "..") {
		t.Errorf("unexpected error: %q", err)
	}
}
