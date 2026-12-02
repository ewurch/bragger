package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ewurch/bragger/internal/models"
)

func setupTestStorage(t *testing.T) (*Storage, string) {
	t.Helper()

	filePath := filepath.Join(t.TempDir(), "test-applications.jsonl")
	return New(filePath), filePath
}

func TestStorageAddAndLoad(t *testing.T) {
	store, _ := setupTestStorage(t)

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

func TestStorageGet(t *testing.T) {
	store, _ := setupTestStorage(t)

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
	store, _ := setupTestStorage(t)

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
	store, _ := setupTestStorage(t)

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

func TestStorageLoadRefusesStatusMismatch(t *testing.T) {
	store, path := setupTestStorage(t)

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
	store, path := setupTestStorage(t)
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
