package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ewurch/bragger/internal/models"
	"github.com/ewurch/bragger/templates"
	"time"
)

var binaryPath string

func TestMain(m *testing.M) {
	// Build the binary for integration tests
	tmpDir, err := os.MkdirTemp("", "app-integration-test-*")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmpDir)

	binaryPath = filepath.Join(tmpDir, "app")
	cmd := exec.Command("go", "build", "-o", binaryPath, ".")
	cmd.Dir = "."
	if err := cmd.Run(); err != nil {
		panic("failed to build binary: " + err.Error())
	}

	os.Exit(m.Run())
}

func setupIntegrationTest(t *testing.T) (string, func()) {
	t.Helper()

	tmpDir, err := os.MkdirTemp("", "app-test-*")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}

	// Create empty applications.jsonl
	jsonlPath := filepath.Join(tmpDir, "applications.jsonl")
	os.WriteFile(jsonlPath, []byte{}, 0644)

	cleanup := func() {
		os.RemoveAll(tmpDir)
	}

	return tmpDir, cleanup
}

func runApp(t *testing.T, workDir string, args ...string) (string, error) {
	t.Helper()

	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = workDir
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func TestCLIAddWithFlags(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	t.Run("minimal flags", func(t *testing.T) {
		output, err := runApp(t, workDir, "add", "--company", "TestCorp", "--role", "Engineer")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
		if !strings.Contains(output, "TestCorp") {
			t.Errorf("expected company in output, got: %s", output)
		}
	})

	t.Run("with jd-url", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "URLCorp",
			"--role", "Developer",
			"--jd-url", "https://example.com/job")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
	})

	t.Run("with jd-content inline", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "InlineCorp",
			"--role", "Designer",
			"--jd-content", "Looking for a creative designer")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
	})

	t.Run("with jd-file", func(t *testing.T) {
		// Create temp JD file
		jdPath := filepath.Join(workDir, "jd.txt")
		jdContent := "Senior Engineer\n\nRequirements:\n- 5+ years\n- Go expertise"
		os.WriteFile(jdPath, []byte(jdContent), 0644)

		output, err := runApp(t, workDir, "add",
			"--company", "FileCorp",
			"--role", "Senior Engineer",
			"--jd-file", jdPath)
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
	})

	t.Run("with all optional flags", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "FullCorp",
			"--role", "Staff Engineer",
			"--jd-url", "https://example.com/job",
			"--jd-content", "Full stack role",
			"--company-url", "https://fullcorp.com",
			"--resume-path", "outputs/resume.html",
			"--notes", "Referral from John")
		// This should fail because both jd-content and jd-file logic
		// Wait, jd-content and jd-url can coexist, only jd-content and jd-file conflict
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
	})

	t.Run("with custom status", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "StatusCorp",
			"--role", "Engineer",
			"--status", "interviewing")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
		if !strings.Contains(output, "interviewing") {
			t.Errorf("expected status in output, got: %s", output)
		}
	})

	t.Run("with custom date", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "DateCorp",
			"--role", "Developer",
			"--date", "2025-01-15")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
		if !strings.Contains(output, "2025-01-15") {
			t.Errorf("expected date in output, got: %s", output)
		}
	})

	t.Run("with status and date for backfill", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "OldCorp",
			"--role", "Senior Dev",
			"--status", "offer",
			"--date", "2024-12-01")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "offer") {
			t.Errorf("expected status in output, got: %s", output)
		}
		if !strings.Contains(output, "2024-12-01") {
			t.Errorf("expected date in output, got: %s", output)
		}
	})
}

func TestCLIAddErrors(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	t.Run("missing role", func(t *testing.T) {
		output, err := runApp(t, workDir, "add", "--company", "TestCorp")
		if err == nil {
			t.Error("expected error when role is missing")
		}
		if !strings.Contains(output, "--company and --role are required") {
			t.Errorf("expected error message about required flags, got: %s", output)
		}
	})

	t.Run("missing company", func(t *testing.T) {
		output, err := runApp(t, workDir, "add", "--role", "Engineer")
		if err == nil {
			t.Error("expected error when company is missing")
		}
		if !strings.Contains(output, "--company and --role are required") {
			t.Errorf("expected error message about required flags, got: %s", output)
		}
	})

	t.Run("both jd-content and jd-file", func(t *testing.T) {
		jdPath := filepath.Join(workDir, "jd.txt")
		os.WriteFile(jdPath, []byte("test"), 0644)

		output, err := runApp(t, workDir, "add",
			"--company", "TestCorp",
			"--role", "Engineer",
			"--jd-content", "inline content",
			"--jd-file", jdPath)
		if err == nil {
			t.Error("expected error when both jd-content and jd-file provided")
		}
		if !strings.Contains(output, "--jd-content and --jd-file cannot be used together") {
			t.Errorf("expected conflict error message, got: %s", output)
		}
	})

	t.Run("jd-file not found", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "TestCorp",
			"--role", "Engineer",
			"--jd-file", "/nonexistent/path/jd.txt")
		if err == nil {
			t.Error("expected error when jd-file not found")
		}
		if !strings.Contains(output, "Error reading JD file") {
			t.Errorf("expected file read error message, got: %s", output)
		}
	})

	t.Run("invalid status", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "TestCorp",
			"--role", "Engineer",
			"--status", "invalid-status")
		if err == nil {
			t.Error("expected error for invalid status")
		}
		if !strings.Contains(output, "--status must be one of") {
			t.Errorf("expected status error message, got: %s", output)
		}
	})

	t.Run("invalid date format", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "TestCorp",
			"--role", "Engineer",
			"--date", "15-01-2025")
		if err == nil {
			t.Error("expected error for invalid date format")
		}
		if !strings.Contains(output, "--date must be in YYYY-MM-DD format") {
			t.Errorf("expected date format error message, got: %s", output)
		}
	})

	t.Run("invalid date value", func(t *testing.T) {
		output, err := runApp(t, workDir, "add",
			"--company", "TestCorp",
			"--role", "Engineer",
			"--date", "not-a-date")
		if err == nil {
			t.Error("expected error for invalid date")
		}
		if !strings.Contains(output, "--date must be in YYYY-MM-DD format") {
			t.Errorf("expected date format error message, got: %s", output)
		}
	})
}

func TestCLIList(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	t.Run("empty list", func(t *testing.T) {
		output, err := runApp(t, workDir, "list")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "No applications found") {
			t.Errorf("expected empty message, got: %s", output)
		}
	})

	t.Run("list after adding", func(t *testing.T) {
		runApp(t, workDir, "add", "--company", "Corp1", "--role", "Role1")
		runApp(t, workDir, "add", "--company", "Corp2", "--role", "Role2")

		output, err := runApp(t, workDir, "list")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Corp1") || !strings.Contains(output, "Corp2") {
			t.Errorf("expected both companies in list, got: %s", output)
		}
		if !strings.Contains(output, "Total: 2 applications") {
			t.Errorf("expected total count, got: %s", output)
		}
	})
}

// Helper to extract app ID from add command output
func extractAppID(output string) string {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "ID:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "ID:"))
		}
	}
	return ""
}

func TestCLIUpdateWithFlags(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	// Create an application to update
	addOutput, _ := runApp(t, workDir, "add", "--company", "UpdateCorp", "--role", "Engineer")
	appID := extractAppID(addOutput)
	if appID == "" {
		t.Fatal("could not extract app ID")
	}

	t.Run("update status only", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", appID, "--status", "interviewing")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application updated successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
		if !strings.Contains(output, "interviewing") {
			t.Errorf("expected new status in output, got: %s", output)
		}

		// Verify with show
		showOutput, _ := runApp(t, workDir, "show", appID)
		if !strings.Contains(showOutput, "interviewing") {
			t.Errorf("status not persisted, got: %s", showOutput)
		}
	})

	t.Run("update notes only", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", appID, "--notes", "Had first interview")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application updated successfully") {
			t.Errorf("expected success message, got: %s", output)
		}

		// Verify with show
		showOutput, _ := runApp(t, workDir, "show", appID)
		if !strings.Contains(showOutput, "Had first interview") {
			t.Errorf("notes not persisted, got: %s", showOutput)
		}
	})

	t.Run("update multiple fields", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", appID,
			"--status", "offer",
			"--notes", "Got the offer!",
			"--jd-url", "https://example.com/job")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "offer") {
			t.Errorf("expected new status in output, got: %s", output)
		}

		// Verify with show
		showOutput, _ := runApp(t, workDir, "show", appID)
		if !strings.Contains(showOutput, "offer") {
			t.Errorf("status not persisted, got: %s", showOutput)
		}
		if !strings.Contains(showOutput, "Got the offer!") {
			t.Errorf("notes not persisted, got: %s", showOutput)
		}
		if !strings.Contains(showOutput, "https://example.com/job") {
			t.Errorf("jd-url not persisted, got: %s", showOutput)
		}
	})

	t.Run("update with jd-file", func(t *testing.T) {
		jdPath := filepath.Join(workDir, "updated-jd.txt")
		os.WriteFile(jdPath, []byte("Updated job description content"), 0644)

		output, err := runApp(t, workDir, "update", appID, "--jd-file", jdPath)
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}

		// Verify with show
		showOutput, _ := runApp(t, workDir, "show", appID)
		if !strings.Contains(showOutput, "Updated job description content") {
			t.Errorf("jd content not persisted, got: %s", showOutput)
		}
	})

	t.Run("update company and role", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", appID,
			"--company", "NewCompany",
			"--role", "Senior Engineer")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "NewCompany") {
			t.Errorf("expected new company in output, got: %s", output)
		}
		if !strings.Contains(output, "Senior Engineer") {
			t.Errorf("expected new role in output, got: %s", output)
		}
	})

	t.Run("update date", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", appID, "--date", "2025-01-01")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "2025-01-01") {
			t.Errorf("expected new date in output, got: %s", output)
		}
	})
}

func TestCLIUpdateErrors(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	// Create an application
	addOutput, _ := runApp(t, workDir, "add", "--company", "ErrorCorp", "--role", "Dev")
	appID := extractAppID(addOutput)

	t.Run("update non-existent app", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", "app-nonexistent", "--status", "offer")
		if err == nil {
			t.Error("expected error for non-existent app")
		}
		if !strings.Contains(output, "Application not found") {
			t.Errorf("expected not found message, got: %s", output)
		}
	})

	t.Run("update with invalid status", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", appID, "--status", "invalid")
		if err == nil {
			t.Error("expected error for invalid status")
		}
		if !strings.Contains(output, "--status must be one of") {
			t.Errorf("expected status error, got: %s", output)
		}
	})

	t.Run("update with invalid date", func(t *testing.T) {
		output, err := runApp(t, workDir, "update", appID, "--date", "not-a-date")
		if err == nil {
			t.Error("expected error for invalid date")
		}
		if !strings.Contains(output, "--date must be in YYYY-MM-DD format") {
			t.Errorf("expected date error, got: %s", output)
		}
	})

	t.Run("update with both jd-content and jd-file", func(t *testing.T) {
		jdPath := filepath.Join(workDir, "jd.txt")
		os.WriteFile(jdPath, []byte("test"), 0644)

		output, err := runApp(t, workDir, "update", appID,
			"--jd-content", "inline",
			"--jd-file", jdPath)
		if err == nil {
			t.Error("expected error for conflicting jd flags")
		}
		if !strings.Contains(output, "--jd-content and --jd-file cannot be used together") {
			t.Errorf("expected conflict error, got: %s", output)
		}
	})
}

func TestCLIShowAndVerifyJDContent(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	// Add with JD content from file
	jdContent := "Senior Software Engineer\n\nRequirements:\n- 5+ years experience\n- Go expertise"
	jdPath := filepath.Join(workDir, "jd.txt")
	os.WriteFile(jdPath, []byte(jdContent), 0644)

	output, _ := runApp(t, workDir, "add",
		"--company", "TestCorp",
		"--role", "Senior Engineer",
		"--jd-file", jdPath)

	appID := extractAppID(output)
	if appID == "" {
		t.Fatal("could not extract app ID from output")
	}

	// Show and verify JD content is preserved
	showOutput, err := runApp(t, workDir, "show", appID)
	if err != nil {
		t.Fatalf("show command failed: %v\nOutput: %s", err, showOutput)
	}

	if !strings.Contains(showOutput, "Senior Software Engineer") {
		t.Errorf("expected JD title in show output, got: %s", showOutput)
	}
	if !strings.Contains(showOutput, "5+ years experience") {
		t.Errorf("expected JD requirements in show output, got: %s", showOutput)
	}
	if !strings.Contains(showOutput, "Go expertise") {
		t.Errorf("expected JD skills in show output, got: %s", showOutput)
	}
}

func TestCLIHelp(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	output, err := runApp(t, workDir, "help")
	if err != nil {
		t.Fatalf("command failed: %v\nOutput: %s", err, output)
	}

	// Check that new flags are documented
	expectedFlags := []string{
		"--company",
		"--role",
		"--status",
		"--date",
		"--jd-url",
		"--jd-content",
		"--jd-file",
		"--company-url",
		"--resume-path",
		"--notes",
	}

	for _, flag := range expectedFlags {
		if !strings.Contains(output, flag) {
			t.Errorf("expected help to contain %q, got: %s", flag, output)
		}
	}

	// Check that update command examples are documented
	if !strings.Contains(output, "update app-a1b2c3d4 --status") {
		t.Errorf("expected update flag example in help, got: %s", output)
	}

	// Check that kb command is documented
	if !strings.Contains(output, "kb <subcommand>") {
		t.Errorf("expected kb command in help, got: %s", output)
	}
}

// Helper to extract kb ID from add command output
func extractKBID(output string) string {
	lines := strings.Split(output, "\n")
	for _, line := range lines {
		if strings.HasPrefix(line, "ID:") {
			return strings.TrimSpace(strings.TrimPrefix(line, "ID:"))
		}
	}
	return ""
}

func TestKBHelp(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	output, _ := runApp(t, workDir, "kb")
	// Should show help when no subcommand

	expectedStrings := []string{
		"bragger kb <subcommand>",
		"--type",
		"--category",
		"--data",
		"--content",
	}

	for _, s := range expectedStrings {
		if !strings.Contains(output, s) {
			t.Errorf("expected kb help to contain %q", s)
		}
	}
}

func TestKBAddProfile(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	// Create KB file
	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	t.Run("add contact", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--category", "contact",
			"--source", "test",
			"--data", `{"name":"John Doe","email":"john@example.com"}`)
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Entry added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
		if !strings.Contains(output, "kb-") {
			t.Errorf("expected kb ID in output, got: %s", output)
		}
	})

	t.Run("add experience", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--category", "experience",
			"--source", "cv-import",
			"--data", `{"company":"Acme Corp","role":"Senior Engineer","start_date":"2020-01"}`)
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Entry added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
	})

	t.Run("add skills", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--category", "skills",
			"--data", `{"languages":["Go","Python"],"frameworks":["React"]}`)
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Entry added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
	})
}

func TestKBAddContext(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	t.Run("add achievement", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "context",
			"--category", "achievement",
			"--source", "user",
			"--content", "Led migration to microservices, reducing latency by 40%")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Entry added successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
		if !strings.Contains(output, "context") {
			t.Errorf("expected type context in output, got: %s", output)
		}
	})
}

func TestKBAddErrors(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	t.Run("missing type", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--category", "contact",
			"--data", `{"name":"John","email":"j@e.com"}`)
		if err == nil {
			t.Error("expected error when type is missing")
		}
		if !strings.Contains(output, "--type is required") {
			t.Errorf("expected type error, got: %s", output)
		}
	})

	t.Run("invalid type", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "invalid",
			"--category", "contact",
			"--data", `{"name":"John"}`)
		if err == nil {
			t.Error("expected error for invalid type")
		}
		if !strings.Contains(output, "--type must be") {
			t.Errorf("expected type error, got: %s", output)
		}
	})

	t.Run("missing category", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--data", `{"name":"John"}`)
		if err == nil {
			t.Error("expected error when category is missing")
		}
		if !strings.Contains(output, "--category is required") {
			t.Errorf("expected category error, got: %s", output)
		}
	})

	t.Run("invalid profile category", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--category", "invalid-category",
			"--data", `{"name":"John"}`)
		if err == nil {
			t.Error("expected error for invalid category")
		}
		if !strings.Contains(output, "invalid profile category") {
			t.Errorf("expected category error, got: %s", output)
		}
	})

	t.Run("missing data for profile", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--category", "contact")
		if err == nil {
			t.Error("expected error when data is missing")
		}
		if !strings.Contains(output, "--data is required") {
			t.Errorf("expected data error, got: %s", output)
		}
	})

	t.Run("missing content for context", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "context",
			"--category", "achievement")
		if err == nil {
			t.Error("expected error when content is missing")
		}
		if !strings.Contains(output, "--content is required") {
			t.Errorf("expected content error, got: %s", output)
		}
	})

	t.Run("invalid JSON data", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--category", "contact",
			"--data", `{invalid json}`)
		if err == nil {
			t.Error("expected error for invalid JSON")
		}
		if !strings.Contains(output, "invalid JSON") {
			t.Errorf("expected JSON error, got: %s", output)
		}
	})

	t.Run("contact missing required field", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
			"--type", "profile",
			"--category", "contact",
			"--data", `{"name":"John"}`) // missing email
		if err == nil {
			t.Error("expected error for missing email")
		}
		if !strings.Contains(output, "email is required") {
			t.Errorf("expected email required error, got: %s", output)
		}
	})
}

func TestKBShow(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	// Add some entries
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "contact",
		"--data", `{"name":"John","email":"j@e.com"}`)
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "experience",
		"--data", `{"company":"Acme","role":"Dev","start_date":"2020-01"}`)
	runApp(t, workDir, "kb", "add", "--type", "context", "--category", "achievement",
		"--content", "Built something great")

	t.Run("show all", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "show")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Profile Entries") {
			t.Errorf("expected profile section, got: %s", output)
		}
		if !strings.Contains(output, "Context Entries") {
			t.Errorf("expected context section, got: %s", output)
		}
		if !strings.Contains(output, "John") {
			t.Errorf("expected contact name, got: %s", output)
		}
	})

	t.Run("show profile only", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "show", "profile")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Profile Entries") {
			t.Errorf("expected profile section, got: %s", output)
		}
		if strings.Contains(output, "Context Entries") {
			t.Errorf("should not contain context section, got: %s", output)
		}
	})

	t.Run("show context only", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "show", "context")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if strings.Contains(output, "Profile Entries") {
			t.Errorf("should not contain profile section, got: %s", output)
		}
		if !strings.Contains(output, "Context Entries") {
			t.Errorf("expected context section, got: %s", output)
		}
	})
}

func TestKBUpdate(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	// Add an entry to update
	addOutput, _ := runApp(t, workDir, "kb", "add",
		"--type", "context",
		"--category", "achievement",
		"--content", "Original content")
	kbID := extractKBID(addOutput)

	t.Run("update content", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "update", kbID,
			"--content", "Updated content")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Entry updated successfully") {
			t.Errorf("expected success message, got: %s", output)
		}
	})

	t.Run("update non-existent", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "update", "kb-nonexistent",
			"--content", "test")
		if err == nil {
			t.Error("expected error for non-existent entry")
		}
		if !strings.Contains(output, "Entry not found") {
			t.Errorf("expected not found error, got: %s", output)
		}
	})
}

func TestKBContext(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	t.Run("empty KB", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "context")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "# Candidate Knowledge Base") {
			t.Errorf("expected markdown header, got: %s", output)
		}
		if !strings.Contains(output, "No entries found") {
			t.Errorf("expected empty message, got: %s", output)
		}
	})

	// Add sample data
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "contact",
		"--data", `{"name":"Jane Smith","email":"jane@example.com","location":"Berlin","linkedin":"linkedin.com/in/jane"}`)
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "experience",
		"--data", `{"company":"TechCorp","role":"Senior Engineer","start_date":"2020-01","end_date":"present","highlights":["Led team of 5","Reduced latency by 40%"]}`)
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "education",
		"--data", `{"institution":"MIT","degree":"BS Computer Science","field":"Computer Science","end_date":"2019"}`)
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "skills",
		"--data", `{"languages":["Go","Python","TypeScript"],"frameworks":["React","FastAPI"],"databases":["PostgreSQL","Redis"]}`)
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "certifications",
		"--data", `{"name":"AWS Solutions Architect","issuer":"Amazon","date":"2023-06"}`)
	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "languages",
		"--data", `{"language":"German","proficiency":"fluent"}`)
	runApp(t, workDir, "kb", "add", "--type", "context", "--category", "achievement",
		"--source", "user", "--content", "Built real-time notification system handling 10k msgs/sec")
	runApp(t, workDir, "kb", "add", "--type", "context", "--category", "preference",
		"--source", "user", "--content", "Prefer remote-first companies")

	t.Run("full context output", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "context")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}

		// Check markdown structure
		if !strings.Contains(output, "# Candidate Knowledge Base") {
			t.Errorf("expected main header, got: %s", output)
		}

		// Check contact section
		if !strings.Contains(output, "## Contact") {
			t.Errorf("expected Contact section, got: %s", output)
		}
		if !strings.Contains(output, "**Name:** Jane Smith") {
			t.Errorf("expected name in contact, got: %s", output)
		}
		if !strings.Contains(output, "**Email:** jane@example.com") {
			t.Errorf("expected email in contact, got: %s", output)
		}
		if !strings.Contains(output, "**LinkedIn:** linkedin.com/in/jane") {
			t.Errorf("expected linkedin in contact, got: %s", output)
		}

		// Check experience section
		if !strings.Contains(output, "## Experience") {
			t.Errorf("expected Experience section, got: %s", output)
		}
		if !strings.Contains(output, "### Senior Engineer @ TechCorp") {
			t.Errorf("expected experience header, got: %s", output)
		}
		if !strings.Contains(output, "Led team of 5") {
			t.Errorf("expected highlight, got: %s", output)
		}

		// Check education section
		if !strings.Contains(output, "## Education") {
			t.Errorf("expected Education section, got: %s", output)
		}
		if !strings.Contains(output, "BS Computer Science") {
			t.Errorf("expected degree, got: %s", output)
		}

		// Check skills section
		if !strings.Contains(output, "## Skills") {
			t.Errorf("expected Skills section, got: %s", output)
		}
		if !strings.Contains(output, "**Programming Languages:** Go, Python, TypeScript") {
			t.Errorf("expected languages in skills, got: %s", output)
		}

		// Check certifications section
		if !strings.Contains(output, "## Certifications") {
			t.Errorf("expected Certifications section, got: %s", output)
		}
		if !strings.Contains(output, "AWS Solutions Architect") {
			t.Errorf("expected certification, got: %s", output)
		}

		// Check languages section
		if !strings.Contains(output, "## Languages") {
			t.Errorf("expected Languages section, got: %s", output)
		}
		if !strings.Contains(output, "**German** - fluent") {
			t.Errorf("expected language entry, got: %s", output)
		}

		// Check context entries section
		if !strings.Contains(output, "## Context Entries") {
			t.Errorf("expected Context Entries section, got: %s", output)
		}
		if !strings.Contains(output, "### Achievement") {
			t.Errorf("expected Achievement category, got: %s", output)
		}
		if !strings.Contains(output, "10k msgs/sec") {
			t.Errorf("expected achievement content, got: %s", output)
		}

		// Check entry IDs are included
		if !strings.Contains(output, "Entry ID: kb-") {
			t.Errorf("expected entry IDs in output, got: %s", output)
		}
		if !strings.Contains(output, "ID: kb-") {
			t.Errorf("expected IDs for context entries, got: %s", output)
		}
	})
}

func TestKBRemove(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	// Add an entry to remove
	addOutput, _ := runApp(t, workDir, "kb", "add",
		"--type", "context",
		"--category", "test",
		"--content", "To be removed")
	kbID := extractKBID(addOutput)

	t.Run("remove with confirmation", func(t *testing.T) {
		// Use stdin to provide "y" confirmation
		cmd := exec.Command(binaryPath, "kb", "remove", kbID)
		cmd.Dir = workDir
		cmd.Stdin = strings.NewReader("y\n")
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, string(output))
		}
		if !strings.Contains(string(output), "Entry removed") {
			t.Errorf("expected removed message, got: %s", string(output))
		}
	})

	t.Run("remove non-existent", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "remove", "kb-nonexistent")
		if err == nil {
			t.Error("expected error for non-existent entry")
		}
		if !strings.Contains(output, "Entry not found") {
			t.Errorf("expected not found error, got: %s", output)
		}
	})
}

func TestCLIRefusesMalformedLine(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	var firstID string
	for _, company := range []string{"AlphaCorp", "BetaCorp"} {
		out, err := runApp(t, workDir, "add", "--company", company, "--role", "Engineer")
		if err != nil {
			t.Fatalf("add failed: %v\n%s", err, out)
		}
		if firstID == "" {
			firstID = extractAppID(out)
		}
	}

	path := filepath.Join(workDir, "applications.jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString(`{"id":"app-hand0001","company":"Hand","role":"Z","status":"applied",}` + "\n")
	f.Close()
	before, _ := os.ReadFile(path)

	for _, args := range [][]string{
		{"list"},
		{"show", firstID},
		{"update", firstID, "--status", "interviewing"},
	} {
		out, err := runApp(t, workDir, args...)
		if err == nil {
			t.Errorf("%v: expected non-zero exit", args)
		}
		if !strings.Contains(out, "line 3") {
			t.Errorf("%v: expected 'line 3' in output, got: %s", args, out)
		}
		if strings.Contains(out, "not found") {
			t.Errorf("%v: should not say not found: %s", args, out)
		}
	}

	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Errorf("file changed:\n%s\n->\n%s", before, after)
	}
}

// runAppSplit runs the binary and returns stdout and stderr separately.
func runAppSplit(t *testing.T, workDir string, args ...string) (stdout, stderr string, err error) {
	t.Helper()

	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = workDir
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	err = cmd.Run()
	return out.String(), errOut.String(), err
}

func mustJSON(t *testing.T, stdout string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(stdout), v); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}
}

func TestCLIJSONEmpty(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	stdout, _, err := runAppSplit(t, workDir, "list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	if stdout != "[]\n" {
		t.Errorf("list --json stdout = %q, want %q", stdout, "[]\n")
	}

	stdout, _, err = runAppSplit(t, workDir, "stats", "--json")
	if err != nil {
		t.Fatalf("stats --json failed: %v", err)
	}
	var st map[string]any
	mustJSON(t, stdout, &st)
	if st["total"] != float64(0) || st["response_rate"] != float64(0) {
		t.Errorf("unexpected empty stats: %v", st)
	}
	if m, ok := st["by_month"].(map[string]any); !ok || len(m) != 0 {
		t.Errorf("by_month should be an empty object, got %v", st["by_month"])
	}
}

func TestCLIListJSON(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	var ids []string
	for _, c := range []string{"Corp1", "Corp2"} {
		out, _ := runApp(t, workDir, "add", "--company", c, "--role", "Engineer")
		ids = append(ids, extractAppID(out))
	}

	stdout, _, err := runAppSplit(t, workDir, "list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v", err)
	}
	var apps []models.Application
	mustJSON(t, stdout, &apps)
	if len(apps) != 2 {
		t.Fatalf("got %d apps, want 2", len(apps))
	}
	for i, a := range apps {
		if a.ID != ids[i] {
			t.Errorf("app %d id = %q, want %q", i, a.ID, ids[i])
		}
	}
}

func TestCLIShowJSONFlagOrder(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	out, _ := runApp(t, workDir, "add", "--company", "Corp1", "--role", "Engineer")
	id := extractAppID(out)

	for _, args := range [][]string{{"show", id, "--json"}, {"show", "--json", id}} {
		stdout, _, err := runAppSplit(t, workDir, args...)
		if err != nil {
			t.Fatalf("%v failed: %v", args, err)
		}
		var app models.Application
		mustJSON(t, stdout, &app)
		if app.ID != id {
			t.Errorf("%v: id = %q, want %q", args, app.ID, id)
		}
	}

	stdout, stderr, err := runAppSplit(t, workDir, "show", "app-missing", "--json")
	if err == nil || stdout != "" || !strings.Contains(stderr, "not found") {
		t.Errorf("missing id in json mode: err=%v stdout=%q stderr=%q", err, stdout, stderr)
	}
}

func TestCLIShowJSONMissingID(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	stdout, stderr, err := runAppSplit(t, workDir, "show", "--json")
	if err == nil {
		t.Error("expected non-zero exit")
	}
	if stdout != "" {
		t.Errorf("stdout should be empty, got %q", stdout)
	}
	if !strings.Contains(stderr, "Usage: bragger show") {
		t.Errorf("stderr should carry the usage, got %q", stderr)
	}
}

func TestCLIStatsJSON(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	runApp(t, workDir, "add", "--company", "Corp1", "--role", "Engineer", "--status", "applied")
	runApp(t, workDir, "add", "--company", "Corp2", "--role", "Engineer", "--status", "interviewing")

	stdout, _, err := runAppSplit(t, workDir, "stats", "--json")
	if err != nil {
		t.Fatalf("stats --json failed: %v", err)
	}
	var st appStats
	mustJSON(t, stdout, &st)
	if st.Total != 2 || st.ByStatus["interviewing"] != 1 || st.ByStatus["offer"] != 0 || st.ResponseRate != 50 {
		t.Errorf("unexpected stats: %+v", st)
	}
}

func TestCLIKBShowJSON(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	runApp(t, workDir, "kb", "add", "--type", "profile", "--category", "contact",
		"--data", `{"name":"Jane Roe","email":"jane@example.com"}`)
	runApp(t, workDir, "kb", "add", "--type", "context", "--category", "preference",
		"--content", "Prefers remote work")

	for _, tc := range []struct {
		args []string
		want int
	}{
		{[]string{"kb", "show", "--json"}, 2},
		{[]string{"kb", "show", "profile", "--json"}, 1},
		{[]string{"kb", "show", "--json", "profile"}, 1},
	} {
		stdout, _, err := runAppSplit(t, workDir, tc.args...)
		if err != nil {
			t.Fatalf("%v failed: %v", tc.args, err)
		}
		var entries []models.KBEntry
		mustJSON(t, stdout, &entries)
		if len(entries) != tc.want {
			t.Errorf("%v: got %d entries, want %d", tc.args, len(entries), tc.want)
		}
	}
}

func addTimelineApp(t *testing.T, workDir string, extra ...string) string {
	t.Helper()
	args := append([]string{"add", "--company", "TimelineCorp", "--role", "Engineer"}, extra...)
	out, err := runApp(t, workDir, args...)
	if err != nil {
		t.Fatalf("add failed: %v\n%s", err, out)
	}
	return extractAppID(out)
}

func TestCLINoteAppends(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	id := addTimelineApp(t, workDir)

	if out, err := runApp(t, workDir, "note", id, "First"); err != nil || !strings.Contains(out, "Note added to "+id+".") {
		t.Fatalf("note failed: %v\n%s", err, out)
	}
	if out, err := runApp(t, workDir, "note", id, "Second", "words", "here"); err != nil {
		t.Fatalf("note failed: %v\n%s", err, out)
	}
	if out, err := runApp(t, workDir, "note", id); err == nil {
		t.Errorf("empty note should fail, got: %s", out)
	}

	out, err := runApp(t, workDir, "show", id)
	if err != nil {
		t.Fatalf("show failed: %v\n%s", err, out)
	}
	first := strings.Index(out, "note: First")
	second := strings.Index(out, "note: Second words here")
	if !strings.Contains(out, "Timeline:") || first < 0 || second < first {
		t.Errorf("timeline wrong:\n%s", out)
	}
}

func TestCLINotesFlagAppends(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	id := addTimelineApp(t, workDir)

	for _, n := range []string{"A", "B"} {
		if out, err := runApp(t, workDir, "update", id, "--notes", n); err != nil {
			t.Fatalf("update failed: %v\n%s", err, out)
		}
	}
	out, _ := runApp(t, workDir, "show", id)
	if !strings.Contains(out, "note: A") || !strings.Contains(out, "note: B") {
		t.Errorf("both notes expected:\n%s", out)
	}
}

func TestCLIBackfillTimeline(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	id := addTimelineApp(t, workDir, "--date", "2025-01-15", "--status", "interviewing")

	out, _ := runApp(t, workDir, "show", id)
	applied := strings.Index(out, "2025-01-15  applied")
	today := strings.Index(out, time.Now().Format("2006-01-02")+"  interviewing")
	if applied < 0 || today < applied {
		t.Errorf("timeline wrong:\n%s", out)
	}

	stdout, _, err := runAppSplit(t, workDir, "show", id, "--json")
	if err != nil {
		t.Fatal(err)
	}
	var app struct {
		History []map[string]any `json:"history"`
	}
	mustJSON(t, stdout, &app)
	if len(app.History) != 1 {
		t.Errorf("history len = %d, want 1", len(app.History))
	}
}

func TestCLIUpdateDateNoEvent(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	id := addTimelineApp(t, workDir)

	if out, err := runApp(t, workDir, "update", id, "--date", "2025-02-01"); err != nil {
		t.Fatalf("update failed: %v\n%s", err, out)
	}
	stdout, _, _ := runAppSplit(t, workDir, "show", id, "--json")
	var app struct {
		DateApplied string           `json:"date_applied"`
		History     []map[string]any `json:"history"`
	}
	mustJSON(t, stdout, &app)
	if app.DateApplied != "2025-02-01" || len(app.History) != 0 {
		t.Errorf("got %+v", app)
	}
}

func TestCLIUpdateBadJDFileWritesNothing(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	id := addTimelineApp(t, workDir)
	path := filepath.Join(workDir, "applications.jsonl")
	before, _ := os.ReadFile(path)

	out, err := runApp(t, workDir, "update", id, "--jd-file", "/nonexistent", "--status", "interviewing")
	if err == nil {
		t.Errorf("expected non-zero exit, got: %s", out)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Errorf("file changed:\n%s\n->\n%s", before, after)
	}
}

const legacyWorkspaceJSONL = `{"id":"app-bbbb0001","company":"Acme","role":"Dev","status":"interviewing","date_applied":"2026-01-02","notes":"Referral\nsaid \"great\" — ok ✓","created_at":"2026-01-02T09:00:00Z","updated_at":"2026-02-03T10:00:00Z"}
{"id":"app-bbbb0002","company":"Beta","role":"Dev","status":"applied","date_applied":"2026-01-05","created_at":"2026-01-05T09:00:00Z","updated_at":"2026-01-05T09:00:00Z"}
{"id":"app-bbbb0003","company":"Gamma","role":"Dev","status":"rejected","date_applied":"2026-01-06","created_at":"2026-01-06T09:00:00Z","updated_at":"2026-01-07T09:00:00Z"}
`

func writeWorkspace(t *testing.T, dir, version, appsJSONL string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".bragger"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".bragger", "version"), []byte(version), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "applications.jsonl"), []byte(appsJSONL), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCLIVersionGate(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeWorkspace(t, workDir, "0.4.0", "")

	output, err := runApp(t, workDir, "list")
	if err == nil || !strings.Contains(output, "Run 'bragger upgrade' first") {
		t.Errorf("list should be refused, err=%v output=%s", err, output)
	}
	for _, cmd := range []string{"version", "help"} {
		if output, err := runApp(t, workDir, cmd); err != nil {
			t.Errorf("%s failed: %v\n%s", cmd, err, output)
		}
	}
}

func TestCLIUpgradeMigrates(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeWorkspace(t, workDir, "0.4.0", legacyWorkspaceJSONL)

	output, err := runApp(t, workDir, "upgrade")
	if err != nil {
		t.Fatalf("upgrade failed: %v\n%s", err, output)
	}
	backup := filepath.Join(workDir, ".bragger", "backup", "0.4.0", "applications.jsonl")
	if !strings.Contains(output, "2 application(s)") || !strings.Contains(output, backup) {
		t.Errorf("output should mention count and backup path: %s", output)
	}
	if got, _ := os.ReadFile(backup); string(got) != legacyWorkspaceJSONL {
		t.Errorf("backup differs from original")
	}
	if v, _ := os.ReadFile(filepath.Join(workDir, ".bragger", "version")); string(v) != templates.Version {
		t.Errorf("version = %q", v)
	}

	stdout, stderr, err := runAppSplit(t, workDir, "show", "app-bbbb0001", "--json")
	if err != nil {
		t.Fatalf("show failed: %v\n%s", err, stderr)
	}
	var app struct {
		UpdatedAt string `json:"updated_at"`
		History   []struct {
			Status string `json:"status"`
			Note   string `json:"note"`
		} `json:"history"`
	}
	mustJSON(t, stdout, &app)
	if app.UpdatedAt != "2026-02-03T10:00:00Z" {
		t.Errorf("updated_at = %q", app.UpdatedAt)
	}
	if len(app.History) != 2 || app.History[0].Note != "Referral\nsaid \"great\" — ok ✓" || app.History[1].Status != "interviewing" {
		t.Errorf("history = %+v", app.History)
	}
	if output, err := runApp(t, workDir, "list"); err != nil {
		t.Errorf("list failed: %v\n%s", err, output)
	}
}

func TestCLIUpgradeMigratesWhenVersionCurrent(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeWorkspace(t, workDir, templates.Version, legacyWorkspaceJSONL)

	output, err := runApp(t, workDir, "upgrade")
	if err != nil {
		t.Fatalf("upgrade failed: %v\n%s", err, output)
	}
	if !strings.Contains(output, "2 application(s)") || !strings.Contains(output, "already at version "+templates.Version) {
		t.Errorf("unexpected output: %s", output)
	}
}

func TestCLINewerWorkspaceRefused(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeWorkspace(t, workDir, "0.10.0", legacyWorkspaceJSONL)

	for _, cmd := range []string{"list", "upgrade"} {
		output, err := runApp(t, workDir, cmd)
		if err == nil || !strings.Contains(output, "newer than this bragger") || !strings.Contains(output, "Install bragger v0.10.0 or newer.") {
			t.Errorf("%s should be refused as newer, err=%v output=%s", cmd, err, output)
		}
	}
	if got, _ := os.ReadFile(filepath.Join(workDir, "applications.jsonl")); string(got) != legacyWorkspaceJSONL {
		t.Error("applications.jsonl was modified")
	}
	if v, _ := os.ReadFile(filepath.Join(workDir, ".bragger", "version")); string(v) != "0.10.0" {
		t.Errorf("version file changed to %q", v)
	}
}

func writeRawApps(t *testing.T, workDir string, lines ...string) {
	t.Helper()
	data := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(workDir, "applications.jsonl"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCLIAutoClose(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	now := time.Now().UTC()
	appliedAt := now.AddDate(0, 0, -40).Format(time.RFC3339)
	interviewAt := now.AddDate(0, 0, -45).Format(time.RFC3339)
	writeRawApps(t, workDir,
		`{"id":"app-aaaa0001","company":"Acme","role":"Dev","status":"applied","date_applied":"2026-01-01","created_at":"`+appliedAt+`","updated_at":"`+appliedAt+`"}`,
		`{"id":"app-bbbb0002","company":"Globex","role":"Dev","status":"interviewing","date_applied":"2026-01-01","history":[{"at":"`+interviewAt+`","status":"interviewing"}],"created_at":"`+interviewAt+`","updated_at":"`+interviewAt+`"}`,
	)

	stdout, stderr, err := runAppSplit(t, workDir, "list", "--json")
	if err != nil {
		t.Fatalf("list --json failed: %v\n%s", err, stderr)
	}
	for _, want := range []string{
		"Closed 1 application as no-response (no change in 30+ days): app-aaaa0001",
		"Got a late reply? bragger update <id> --status interviewing",
	} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr missing %q:\n%s", want, stderr)
		}
	}
	var apps []models.Application
	mustJSON(t, stdout, &apps)
	if len(apps) != 2 || apps[0].Status != models.StatusNoResponse || apps[1].Status != models.StatusInterviewing {
		t.Errorf("unexpected apps: %+v", apps)
	}

	out, stderr, err := runAppSplit(t, workDir, "list")
	if err != nil {
		t.Fatalf("list failed: %v", err)
	}
	if !strings.Contains(out, "interviewing (quiet 45d)") {
		t.Errorf("list missing quiet marker:\n%s", out)
	}
	if strings.Contains(stderr, "Closed") {
		t.Errorf("second list repeated the notice:\n%s", stderr)
	}

	if out, err := runApp(t, workDir, "update", "app-aaaa0001", "--status", "interviewing"); err != nil {
		t.Fatalf("update failed: %v\n%s", err, out)
	}
	out, err = runApp(t, workDir, "show", "app-aaaa0001")
	if err != nil {
		t.Fatalf("show failed: %v\n%s", err, out)
	}
	auto := strings.Index(out, "no-response (auto: no change in 30 days)")
	back := strings.LastIndex(out, "interviewing")
	if auto < 0 || back < auto {
		t.Errorf("show timeline missing auto-close then interviewing:\n%s", out)
	}

	out, err = runApp(t, workDir, "stats")
	if err != nil {
		t.Fatalf("stats failed: %v", err)
	}
	for _, want := range []string{"withdrawn:", "no-response:"} {
		if !strings.Contains(out, want) {
			t.Errorf("stats missing %q:\n%s", want, out)
		}
	}
}

func TestCLIInvalidStatusListsAll(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()

	out, err := runApp(t, workDir, "add", "--company", "Acme", "--role", "Dev", "--status", "ghosted")
	if err == nil {
		t.Fatal("expected an error for an invalid status")
	}
	for _, s := range models.AllStatuses {
		if !strings.Contains(out, string(s)) {
			t.Errorf("output missing status %q:\n%s", s, out)
		}
	}
}

func TestCLIUpgradeRefusesInvalidStatus(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	bad := `{"id":"app-cccc0001","company":"Acme","role":"Dev","status":"phone-screen","date_applied":"2026-01-02","created_at":"2026-01-02T09:00:00Z","updated_at":"2026-01-02T09:00:00Z"}` + "\n"
	writeWorkspace(t, workDir, "0.4.0", bad)

	output, err := runApp(t, workDir, "upgrade")
	if err == nil || !strings.Contains(output, `unknown status "phone-screen"`) {
		t.Fatalf("upgrade should fail, err=%v output=%s", err, output)
	}
	if v, _ := os.ReadFile(filepath.Join(workDir, ".bragger", "version")); string(v) != "0.4.0" {
		t.Errorf("version = %q, want 0.4.0", v)
	}
	if got, _ := os.ReadFile(filepath.Join(workDir, "applications.jsonl")); string(got) != bad {
		t.Error("applications.jsonl was modified")
	}
}

func quietAppLine(id, company string, daysAgo int) string {
	at := time.Now().UTC().AddDate(0, 0, -daysAgo).Format(time.RFC3339)
	return `{"id":"` + id + `","company":"` + company + `","role":"Dev","status":"applied","date_applied":"2026-01-01","created_at":"` + at + `","updated_at":"` + at + `"}`
}

func TestCLIAutoCloseSkipsTargetApplication(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeRawApps(t, workDir, quietAppLine("app-aaaa0001", "Acme", 40), quietAppLine("app-aaaa0002", "Globex", 40))

	_, stderr, err := runAppSplit(t, workDir, "update", "app-aaaa0001", "--status", "interviewing")
	if err != nil {
		t.Fatalf("update failed: %v\n%s", err, stderr)
	}
	if strings.Contains(stderr, "app-aaaa0001") {
		t.Errorf("target was auto-closed:\n%s", stderr)
	}
	if !strings.Contains(stderr, "Closed 1 application as no-response (no change in 30+ days): app-aaaa0002") {
		t.Errorf("other quiet app should still close:\n%s", stderr)
	}

	stdout, _, _ := runAppSplit(t, workDir, "show", "app-aaaa0001", "--json")
	var app models.Application
	mustJSON(t, stdout, &app)
	if len(app.History) != 1 || app.History[0].Status != models.StatusInterviewing || app.History[0].Auto {
		t.Errorf("history = %+v, want one interviewing event", app.History)
	}
}

func TestCLIAutoCloseSkipsNoteTarget(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeRawApps(t, workDir, quietAppLine("app-aaaa0001", "Acme", 40))

	_, stderr, err := runAppSplit(t, workDir, "note", "app-aaaa0001", "- called the recruiter")
	if err != nil {
		t.Fatalf("note failed: %v\n%s", err, stderr)
	}
	if strings.Contains(stderr, "Closed") {
		t.Errorf("target was auto-closed:\n%s", stderr)
	}
	out, _ := runApp(t, workDir, "show", "app-aaaa0001")
	if !strings.Contains(out, "note: - called the recruiter") {
		t.Errorf("note missing:\n%s", out)
	}
}

func TestCLINoteUsage(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	for _, args := range [][]string{{"note"}, {"note", "-x", "text"}, {"note", "app-aaaa0001"}} {
		out, err := runApp(t, workDir, args...)
		if err == nil || !strings.Contains(out, "Usage: bragger note") {
			t.Errorf("%v: err=%v output=%s", args, err, out)
		}
	}
}

func TestCLIShowIndentsMultilineNote(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	id := addTimelineApp(t, workDir)
	if out, err := runApp(t, workDir, "note", id, "first line\nsecond line"); err != nil {
		t.Fatalf("note failed: %v\n%s", err, out)
	}
	out, _ := runApp(t, workDir, "show", id)
	var lines []string
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "note: first line") || strings.Contains(l, "second line") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 2 || strings.Index(lines[0], "first line") != strings.Index(lines[1], "second line") {
		t.Errorf("continuation not aligned: %q", lines)
	}
}

func TestCLIVersionNewerWorkspace(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeWorkspace(t, workDir, "0.10.0", "")
	out, err := runApp(t, workDir, "version")
	if err != nil {
		t.Fatalf("version failed: %v\n%s", err, out)
	}
	if !strings.Contains(out, "Install bragger v0.10.0 or newer.") || strings.Contains(out, "outdated") {
		t.Errorf("unexpected output: %s", out)
	}
}

func TestCLIGateSkipsNonWorkspaceCommands(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeWorkspace(t, workDir, "0.4.0", "")
	for _, cmd := range []string{"--help", "-h", "bogus"} {
		out, _ := runApp(t, workDir, cmd)
		if strings.Contains(out, "bragger upgrade' first") {
			t.Errorf("%s printed the upgrade message: %s", cmd, out)
		}
	}
	if out, err := runApp(t, workDir, "kb", "list"); err == nil || !strings.Contains(out, "bragger upgrade' first") {
		t.Errorf("kb should be gated, err=%v output=%s", err, out)
	}
}

func TestCLILoadErrorKeepsOwnWords(t *testing.T) {
	workDir, cleanup := setupIntegrationTest(t)
	defer cleanup()
	writeRawApps(t, workDir, `{"id":"app-aaaa0001",}`)
	_, stderr, err := runAppSplit(t, workDir, "list")
	if err == nil || !strings.HasPrefix(stderr, "Error: applications.jsonl line 1: invalid JSON") || strings.Contains(stderr, "closing quiet") {
		t.Errorf("err=%v stderr=%s", err, stderr)
	}
}
