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
		if store.filePath != DefaultFilePath {
			t.Errorf("expected default path %q, got %q", DefaultFilePath, store.filePath)
		}
	})

	t.Run("custom path", func(t *testing.T) {
		customPath := "/tmp/custom.jsonl"
		store := New(customPath)
		if store.filePath != customPath {
			t.Errorf("expected path %q, got %q", customPath, store.filePath)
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

const legacyLines = `{"id":"app-aaaa0001","company":"Acme","role":"Dev","status":"interviewing","date_applied":"2026-01-02","notes":"Referral\nsaid \"great\" — ok ✓","created_at":"2026-01-02T09:00:00Z","updated_at":"2026-02-03T10:00:00Z"}
{"id":"app-aaaa0002","company":"Beta","role":"Dev","status":"applied","date_applied":"2026-01-05","created_at":"2026-01-05T09:00:00Z","updated_at":"2026-01-05T09:00:00Z"}
{"id":"app-aaaa0003","company":"Gamma","role":"Dev","status":"rejected","date_applied":"2026-01-06","created_at":"2026-01-06T09:00:00Z","updated_at":"2026-01-07T09:00:00Z"}
`

func TestMigrateToTimelineBackup(t *testing.T) {
	store, path, cleanup := setupTestStorage(t)
	defer cleanup()
	os.WriteFile(path, []byte(legacyLines), 0644)
	backup := filepath.Join(filepath.Dir(path), "bk", "0.4.0", "applications.jsonl")

	n, _, err := store.MigrateToTimeline(backup)
	if err != nil || n != 2 {
		t.Fatalf("got %d, %v; want 2, nil", n, err)
	}
	got, _ := os.ReadFile(backup)
	if string(got) != legacyLines {
		t.Errorf("backup differs from original:\n%s", got)
	}
	apps, err := store.Load()
	if err != nil {
		t.Fatalf("Load after migration: %v", err)
	}
	if apps[0].History[0].Note != "Referral\nsaid \"great\" — ok ✓" {
		t.Errorf("note changed: %q", apps[0].History[0].Note)
	}
	if !apps[0].UpdatedAt.Equal(time.Date(2026, 2, 3, 10, 0, 0, 0, time.UTC)) {
		t.Errorf("updated_at changed: %v", apps[0].UpdatedAt)
	}
}

func TestMigrateToTimelineNoop(t *testing.T) {
	store, path, cleanup := setupTestStorage(t)
	defer cleanup()
	os.WriteFile(path, []byte(legacyLines), 0644)
	dir := filepath.Dir(path)
	if _, _, err := store.MigrateToTimeline(filepath.Join(dir, "first.jsonl")); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	os.Chtimes(path, old, old)

	backup := filepath.Join(dir, "second", "applications.jsonl")
	n, _, err := store.MigrateToTimeline(backup)
	if err != nil || n != 0 {
		t.Fatalf("got %d, %v; want 0, nil", n, err)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Error("backup should not exist")
	}
	info, _ := os.Stat(path)
	if info.ModTime().After(old.Add(time.Second)) {
		t.Error("file was rewritten")
	}
}

func TestMigrateToTimelineBackupFailureLeavesFile(t *testing.T) {
	store, path, cleanup := setupTestStorage(t)
	defer cleanup()
	os.WriteFile(path, []byte(legacyLines), 0644)
	blocker := filepath.Join(filepath.Dir(path), "blocker")
	os.WriteFile(blocker, []byte("x"), 0644)

	if _, _, err := store.MigrateToTimeline(filepath.Join(blocker, "applications.jsonl")); err == nil {
		t.Fatal("expected an error")
	}
	got, _ := os.ReadFile(path)
	if string(got) != legacyLines {
		t.Error("applications.jsonl was modified")
	}
}

func TestMigrateToTimelineKeepsExistingBackup(t *testing.T) {
	store, path, cleanup := setupTestStorage(t)
	defer cleanup()
	os.WriteFile(path, []byte(legacyLines), 0644)
	backup := filepath.Join(filepath.Dir(path), "bk", "applications.jsonl")
	os.MkdirAll(filepath.Dir(backup), 0755)
	os.WriteFile(backup, []byte("older backup"), 0644)

	n, used, err := store.MigrateToTimeline(backup)
	if err != nil || n != 2 {
		t.Fatalf("got %d, %v; want 2, nil", n, err)
	}
	if used == backup {
		t.Fatal("existing backup was reused")
	}
	if got, _ := os.ReadFile(backup); string(got) != "older backup" {
		t.Errorf("existing backup changed: %q", got)
	}
	if got, _ := os.ReadFile(used); string(got) != legacyLines {
		t.Errorf("new backup differs from original")
	}
}

func TestMigrateToTimelineRefusesInvalidStatus(t *testing.T) {
	store, path, cleanup := setupTestStorage(t)
	defer cleanup()
	content := legacyLines + `{"id":"app-aaaa0004","company":"Globex","role":"Dev","status":"phone-screen","date_applied":"2026-01-06","created_at":"2026-01-06T09:00:00Z","updated_at":"2026-01-07T09:00:00Z"}` + "\n"
	os.WriteFile(path, []byte(content), 0644)
	backup := filepath.Join(filepath.Dir(path), "bk", "applications.jsonl")

	_, _, err := store.MigrateToTimeline(backup)
	want := `applications.jsonl: app-aaaa0004: unknown status "phone-screen". Fix that line by hand, then run 'bragger upgrade' again; nothing was changed.`
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v, want %q", err, want)
	}
	if got, _ := os.ReadFile(path); string(got) != content {
		t.Error("applications.jsonl was modified")
	}
	if _, err := os.Stat(filepath.Dir(backup)); !os.IsNotExist(err) {
		t.Error("backup should not exist")
	}
}
