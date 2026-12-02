package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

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

func setupIntegrationTest(t *testing.T) string {
	t.Helper()
	return t.TempDir()
}

func runApp(t *testing.T, workDir string, args ...string) (string, error) {
	t.Helper()

	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = workDir
	output, err := cmd.CombinedOutput()
	return string(output), err
}

func TestCLIAddWithFlags(t *testing.T) {
	workDir := setupIntegrationTest(t)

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
	workDir := setupIntegrationTest(t)

	t.Run("missing role", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "add", "--company", "TestCorp")
		if err == nil {
			t.Error("expected error when role is missing")
		}
		if !strings.Contains(output, "--company and --role are required") {
			t.Errorf("expected error message about required flags, got: %s", output)
		}
	})

	t.Run("missing company", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "add", "--role", "Engineer")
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

		_, output, err := runAppSplit(t, workDir, "add",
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
		_, output, err := runAppSplit(t, workDir, "add",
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
		_, output, err := runAppSplit(t, workDir, "add",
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
		_, output, err := runAppSplit(t, workDir, "add",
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
		_, output, err := runAppSplit(t, workDir, "add",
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
	workDir := setupIntegrationTest(t)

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
	workDir := setupIntegrationTest(t)

	// Create an application to update
	addOutput, _ := runApp(t, workDir, "add", "--company", "UpdateCorp", "--role", "Engineer")
	appID := extractAppID(addOutput)
	if appID == "" {
		t.Fatal("could not extract app ID")
	}

	t.Run("update every field", func(t *testing.T) {
		jdPath := filepath.Join(workDir, "updated-jd.txt")
		os.WriteFile(jdPath, []byte("Updated job description content"), 0644)

		output, err := runApp(t, workDir, "update", appID,
			"--status", "offer",
			"--notes", "Got the offer!",
			"--jd-url", "https://example.com/job",
			"--jd-file", jdPath,
			"--company", "NewCompany",
			"--role", "Senior Engineer",
			"--date", "2025-01-01")
		if err != nil {
			t.Fatalf("command failed: %v\nOutput: %s", err, output)
		}
		if !strings.Contains(output, "Application updated successfully") {
			t.Errorf("expected success message, got: %s", output)
		}

		showOutput, _ := runApp(t, workDir, "show", appID)
		for _, want := range []string{"offer", "Got the offer!", "https://example.com/job", "Updated job description content", "NewCompany", "Senior Engineer", "2025-01-01"} {
			if !strings.Contains(showOutput, want) {
				t.Errorf("%q not persisted, got: %s", want, showOutput)
			}
		}
	})
}

func TestCLIUpdateErrors(t *testing.T) {
	workDir := setupIntegrationTest(t)

	// Create an application
	addOutput, _ := runApp(t, workDir, "add", "--company", "ErrorCorp", "--role", "Dev")
	appID := extractAppID(addOutput)

	t.Run("update non-existent app", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "update", "app-nonexistent", "--status", "offer")
		if err == nil {
			t.Error("expected error for non-existent app")
		}
		if !strings.Contains(output, "Application not found") {
			t.Errorf("expected not found message, got: %s", output)
		}
	})

	t.Run("update with invalid status", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "update", appID, "--status", "invalid")
		if err == nil {
			t.Error("expected error for invalid status")
		}
		if !strings.Contains(output, "--status must be one of") {
			t.Errorf("expected status error, got: %s", output)
		}
	})

	t.Run("update with both jd-content and jd-file", func(t *testing.T) {
		jdPath := filepath.Join(workDir, "jd.txt")
		os.WriteFile(jdPath, []byte("test"), 0644)

		_, output, err := runAppSplit(t, workDir, "update", appID,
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
	workDir := setupIntegrationTest(t)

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
	workDir := setupIntegrationTest(t)

	output, err := runApp(t, workDir, "help")
	if err != nil {
		t.Fatalf("command failed: %v\nOutput: %s", err, output)
	}

	for _, cmd := range strings.Fields("init add list show update remove stats kb version help") {
		if !strings.Contains(output, cmd) {
			t.Errorf("expected help to contain %q, got: %s", cmd, output)
		}
	}
	for _, gone := range []string{"note <id>", "upgrade", "interactive"} {
		if strings.Contains(output, gone) {
			t.Errorf("help should not contain %q, got: %s", gone, output)
		}
	}
	if want := "applied, interviewing, rejected, offer, withdrawn, no-response"; !strings.Contains(output, want) {
		t.Errorf("expected help to list statuses %q, got: %s", want, output)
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
	workDir := setupIntegrationTest(t)

	output, _ := runApp(t, workDir, "kb")
	// Should show help when no subcommand

	expectedStrings := []string{
		"bragger kb <subcommand>",
		"--category",
		"--data",
		"--content",
		"--data replaces the whole object",
	}
	for category := range models.ProfileFields {
		expectedStrings = append(expectedStrings, category+":")
	}

	for _, s := range expectedStrings {
		if !strings.Contains(output, s) {
			t.Errorf("expected kb help to contain %q", s)
		}
	}
	if strings.Contains(output, "--type") {
		t.Error("kb help should not mention --type")
	}
}

func TestKBAddProfile(t *testing.T) {
	workDir := setupIntegrationTest(t)

	// Create KB file
	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	t.Run("add contact", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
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
	workDir := setupIntegrationTest(t)

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	t.Run("add achievement", func(t *testing.T) {
		output, err := runApp(t, workDir, "kb", "add",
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
	workDir := setupIntegrationTest(t)

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	t.Run("missing category", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "kb", "add",
			"--data", `{"name":"John"}`)
		if err == nil {
			t.Error("expected error when category is missing")
		}
		if !strings.Contains(output, "--category is required") {
			t.Errorf("expected category error, got: %s", output)
		}
	})

	t.Run("missing data for profile", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "kb", "add",
			"--category", "contact")
		if err == nil {
			t.Error("expected error when data is missing")
		}
		if !strings.Contains(output, "--data is required") {
			t.Errorf("expected data error, got: %s", output)
		}
	})

	t.Run("missing content for context", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "kb", "add",
			"--category", "achievement")
		if err == nil {
			t.Error("expected error when content is missing")
		}
		if !strings.Contains(output, "--content is required") {
			t.Errorf("expected content error, got: %s", output)
		}
	})

	t.Run("invalid JSON data", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "kb", "add",
			"--category", "contact",
			"--data", `{invalid json}`)
		if err == nil {
			t.Error("expected error for invalid JSON")
		}
		if !strings.Contains(output, "invalid JSON") {
			t.Errorf("expected JSON error, got: %s", output)
		}
	})

	t.Run("data with a context category names the profile categories", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "kb", "add",
			"--category", "certification", "--data", `{"name":"Cert"}`)
		if err == nil {
			t.Error("expected error")
		}
		if !strings.Contains(output, "contact, experience, education, skills, certifications, languages") {
			t.Errorf("expected the profile categories, got: %s", output)
		}
	})

	t.Run("contact missing required field", func(t *testing.T) {
		_, output, err := runAppSplit(t, workDir, "kb", "add",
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

func exitCode(err error) int {
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return 0
}

func TestKBAddCategoryDecidesType(t *testing.T) {
	workDir := setupIntegrationTest(t)

	if out, err := runApp(t, workDir, "kb", "add", "--category", "experience",
		"--data", `{"company":"Acme","role":"Engineer","start_date":"2020-01"}`); err != nil {
		t.Fatalf("add experience failed: %v\n%s", err, out)
	}
	if out, err := runApp(t, workDir, "kb", "add", "--category", "skill-detail", "--content", "Go"); err != nil {
		t.Fatalf("add context failed: %v\n%s", err, out)
	}
	stdout, _, err := runAppSplit(t, workDir, "kb", "show", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var entries []models.KBEntry
	mustJSON(t, stdout, &entries)
	if len(entries) != 2 || entries[0].Type != models.KBTypeProfile || entries[1].Type != models.KBTypeContext {
		t.Errorf("unexpected entries: %+v", entries)
	}

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"profile with content", []string{"--category", "experience", "--content", "x"}, "--data"},
		{"context with data", []string{"--category", "skill-detail", "--data", "{}"}, "--content"},
		{"profile with nothing", []string{"--category", "experience"}, "--data"},
		{"context with nothing", []string{"--category", "skill-detail"}, "--content"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, stderr, err := runAppSplit(t, workDir, append([]string{"kb", "add"}, tc.args...)...)
			if exitCode(err) != 1 {
				t.Fatalf("expected exit 1, got %v", err)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Errorf("stderr should name %s: %s", tc.want, stderr)
			}
		})
	}

	_, _, err = runAppSplit(t, workDir, "kb", "add", "--type", "profile", "--category", "contact")
	if exitCode(err) != 2 {
		t.Errorf("--type should be an unknown flag (exit 2), got %v", err)
	}
}

func TestKBUpdateRefusals(t *testing.T) {
	workDir := setupIntegrationTest(t)

	exp, err := runApp(t, workDir, "kb", "add", "--category", "experience",
		"--data", `{"company":"Acme","role":"Engineer","start_date":"2020-01"}`)
	if err != nil {
		t.Fatalf("%v\n%s", err, exp)
	}
	ctx, err := runApp(t, workDir, "kb", "add", "--category", "skill-detail", "--content", "Go")
	if err != nil {
		t.Fatalf("%v\n%s", err, ctx)
	}
	expID, ctxID := extractKBID(exp), extractKBID(ctx)
	path := filepath.Join(workDir, "candidate-kb.jsonl")
	before, _ := os.ReadFile(path)

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"content on profile", []string{expID, "--content", "x"}, "--content"},
		{"data on context", []string{ctxID, "--data", `{"name":"Jane Roe"}`}, "--data"},
		{"category on profile", []string{expID, "--category", "education"}, "--category"},
		{"profile category on context", []string{ctxID, "--category", "experience"}, "--category"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, stderr, err := runAppSplit(t, workDir, append([]string{"kb", "update"}, tc.args...)...)
			if exitCode(err) != 1 {
				t.Fatalf("expected exit 1, got %v", err)
			}
			if !strings.Contains(stderr, tc.want) {
				t.Errorf("stderr should name %s: %s", tc.want, stderr)
			}
			after, _ := os.ReadFile(path)
			if !bytes.Equal(before, after) {
				t.Errorf("file changed")
			}
		})
	}

	if out, err := runApp(t, workDir, "kb", "update", ctxID, "--category", "skill-gap"); err != nil {
		t.Fatalf("renaming a context category should work: %v\n%s", err, out)
	}
	if out, err := runApp(t, workDir, "kb", "update", expID, "--data", `{"company":"Globex","role":"Engineer","start_date":"2021-01"}`); err != nil {
		t.Fatalf("updating profile data should work: %v\n%s", err, out)
	}
}

func TestKBUpdateFollowsStoredType(t *testing.T) {
	workDir := setupIntegrationTest(t)

	path := filepath.Join(workDir, "candidate-kb.jsonl")
	line := `{"id":"kb-0000aaaa","type":"context","category":"skills","content":"soft skills","created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0644); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := runAppSplit(t, workDir, "kb", "show", "--json")
	if err != nil || !strings.Contains(stdout, "kb-0000aaaa") {
		t.Fatalf("legacy entry should show: %v\n%s", err, stdout)
	}
	if out, err := runApp(t, workDir, "kb", "update", "kb-0000aaaa", "--content", "new"); err != nil {
		t.Fatalf("update failed: %v\n%s", err, out)
	}
	stdout, _, _ = runAppSplit(t, workDir, "kb", "show", "--json")
	if !strings.Contains(stdout, `"content": "new"`) && !strings.Contains(stdout, `"content":"new"`) {
		t.Errorf("content not updated:\n%s", stdout)
	}
}

func TestKBShowFilters(t *testing.T) {
	workDir := setupIntegrationTest(t)

	exp, err := runApp(t, workDir, "kb", "add", "--category", "experience",
		"--data", `{"company":"Acme","role":"Dev","start_date":"2020-01"}`)
	if err != nil {
		t.Fatalf("add experience failed: %v\n%s", err, exp)
	}
	ctx, err := runApp(t, workDir, "kb", "add", "--category", "skill-detail",
		"--content", "Knows Go well")
	if err != nil {
		t.Fatalf("add context failed: %v\n%s", err, ctx)
	}
	idRe := regexp.MustCompile(`kb-[0-9a-f]+`)
	expID, ctxID := idRe.FindString(exp), idRe.FindString(ctx)
	if expID == "" || ctxID == "" || expID == ctxID {
		t.Fatalf("could not extract ids: %q %q", exp, ctx)
	}

	for _, tc := range []struct {
		args    []string
		want    []string
		notWant []string
		text    string
	}{
		{[]string{"kb", "show", "experience"}, []string{expID}, []string{ctxID}, "1 entries"},
		{[]string{"kb", "show", "skill-detail"}, []string{ctxID}, []string{expID}, "1 entries"},
		{[]string{"kb", "show", "profile"}, []string{expID}, []string{ctxID}, "1 entries"},
		{[]string{"kb", "show"}, []string{expID, ctxID}, nil, "2 entries"},
		{[]string{"kb", "show", "nosuch"}, nil, []string{expID, ctxID}, "No entries."},
	} {
		out, err := runApp(t, workDir, tc.args...)
		if err != nil {
			t.Fatalf("%v failed: %v\n%s", tc.args, err, out)
		}
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v: missing %s in:\n%s", tc.args, w, out)
			}
		}
		for _, w := range tc.notWant {
			if strings.Contains(out, w) {
				t.Errorf("%v: unexpected %s in:\n%s", tc.args, w, out)
			}
		}
		if !strings.Contains(out, tc.text) {
			t.Errorf("%v: missing %q in:\n%s", tc.args, tc.text, out)
		}
	}
}

func TestKBContextGone(t *testing.T) {
	workDir := setupIntegrationTest(t)

	_, out, err := runAppSplit(t, workDir, "kb", "context")
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
		t.Fatalf("expected exit 1, got %v\n%s", err, out)
	}
	if !strings.Contains(out, "Unknown kb subcommand: context") {
		t.Errorf("unexpected output: %s", out)
	}
}

func runAppStdin(t *testing.T, workDir, stdin string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(binaryPath, args...)
	cmd.Dir = workDir
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestCLIRemoveConfirm(t *testing.T) {
	workDir := setupIntegrationTest(t)

	out, err := runApp(t, workDir, "add", "--company", "Acme", "--role", "Engineer")
	if err != nil {
		t.Fatalf("add failed: %v\n%s", err, out)
	}
	appID := extractAppID(out)
	kbOut, err := runApp(t, workDir, "kb", "add", "--category", "note",
		"--content", "Jane Roe prefers remote")
	if err != nil {
		t.Fatalf("kb add failed: %v\n%s", err, kbOut)
	}
	kbID := regexp.MustCompile(`kb-[0-9a-f]+`).FindString(kbOut)

	for _, tc := range []struct {
		name string
		id   string
		file string
	}{
		{"remove", appID, "applications.jsonl"},
		{"kb remove", kbID, "candidate-kb.jsonl"},
	} {
		rm := append(strings.Fields(tc.name), tc.id)
		path := filepath.Join(workDir, tc.file)
		before, _ := os.ReadFile(path)
		for _, stdin := range []string{"n\n", ""} {
			o, err := runAppStdin(t, workDir, stdin, rm...)
			if exitCode(err) != 1 || !strings.Contains(o, "Cancelled.") {
				t.Errorf("%s with stdin %q: exit %d\n%s", tc.name, stdin, exitCode(err), o)
			}
			if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
				t.Errorf("%s with stdin %q changed %s", tc.name, stdin, tc.file)
			}
		}
		if o, err := runAppStdin(t, workDir, "YES\n", rm...); err != nil {
			t.Fatalf("%s YES failed: %v\n%s", tc.name, err, o)
		}
		if after, _ := os.ReadFile(path); bytes.Contains(after, []byte(tc.id)) {
			t.Errorf("%s: record should be gone after YES:\n%s", tc.name, after)
		}
	}
}

func TestKBUpdate(t *testing.T) {
	workDir := setupIntegrationTest(t)

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	// Add an entry to update
	addOutput, _ := runApp(t, workDir, "kb", "add",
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

func TestKBRemove(t *testing.T) {
	workDir := setupIntegrationTest(t)

	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")
	os.WriteFile(kbPath, []byte{}, 0644)

	// Add an entry to remove
	addOutput, _ := runApp(t, workDir, "kb", "add",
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
	workDir := setupIntegrationTest(t)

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
	workDir := setupIntegrationTest(t)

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
	if _, ok := st["by_month"]; ok {
		t.Errorf("stats --json should not have by_month: %v", st)
	}
}

func TestCLIListJSON(t *testing.T) {
	workDir := setupIntegrationTest(t)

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
	workDir := setupIntegrationTest(t)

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
	workDir := setupIntegrationTest(t)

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
	workDir := setupIntegrationTest(t)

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
	var raw map[string]json.RawMessage
	mustJSON(t, stdout, &raw)
	if _, ok := raw["by_month"]; ok {
		t.Errorf("stats --json should not have by_month: %s", stdout)
	}
	for _, key := range []string{"total", "by_status", "response_rate", "interview_rate", "offer_rate"} {
		if _, ok := raw[key]; !ok {
			t.Errorf("stats --json missing %q: %s", key, stdout)
		}
	}
}

func TestCLIStatsText(t *testing.T) {
	workDir := setupIntegrationTest(t)

	runApp(t, workDir, "add", "--company", "Acme", "--role", "Engineer", "--date", "2026-01-15")
	runApp(t, workDir, "add", "--company", "Globex", "--role", "Engineer", "--status", "rejected", "--date", "2026-02-15")

	out, err := runApp(t, workDir, "stats")
	if err != nil {
		t.Fatalf("stats failed: %v\n%s", err, out)
	}
	for _, want := range []string{"Total: 2", "Response rate"} {
		if !strings.Contains(out, want) {
			t.Errorf("stats missing %q:\n%s", want, out)
		}
	}
	for _, status := range []string{"applied", "rejected"} {
		if !regexp.MustCompile(status + `:\s+1\b`).MatchString(out) {
			t.Errorf("stats missing a count of 1 for %s:\n%s", status, out)
		}
	}
	if strings.Contains(out, "█") {
		t.Errorf("stats should not draw bars:\n%s", out)
	}
	if regexp.MustCompile(`20\d\d-\d\d`).MatchString(out) {
		t.Errorf("stats should not list months:\n%s", out)
	}
}

func TestCLIKBShowJSON(t *testing.T) {
	workDir := setupIntegrationTest(t)

	runApp(t, workDir, "kb", "add", "--category", "contact",
		"--data", `{"name":"Jane Roe","email":"jane@example.com"}`)
	runApp(t, workDir, "kb", "add", "--category", "preference",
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

func TestCLINotesFlagAppends(t *testing.T) {
	workDir := setupIntegrationTest(t)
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
	workDir := setupIntegrationTest(t)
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
	workDir := setupIntegrationTest(t)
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
	workDir := setupIntegrationTest(t)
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

func writeRawApps(t *testing.T, workDir string, lines ...string) {
	t.Helper()
	data := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(workDir, "applications.jsonl"), []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
}

func TestCLIAutoClose(t *testing.T) {
	workDir := setupIntegrationTest(t)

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
	if strings.Contains(out, "(quiet") {
		t.Errorf("list should not show a quiet marker:\n%s", out)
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
	workDir := setupIntegrationTest(t)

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

func quietAppLine(id, company string, daysAgo int) string {
	at := time.Now().UTC().AddDate(0, 0, -daysAgo).Format(time.RFC3339)
	return `{"id":"` + id + `","company":"` + company + `","role":"Dev","status":"applied","date_applied":"2026-01-01","created_at":"` + at + `","updated_at":"` + at + `"}`
}

func TestCLIAutoCloseSkipsTargetApplication(t *testing.T) {
	workDir := setupIntegrationTest(t)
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

func TestCLIShowIndentsMultilineNote(t *testing.T) {
	workDir := setupIntegrationTest(t)
	id := addTimelineApp(t, workDir)
	if out, err := runApp(t, workDir, "update", id, "--notes", "first line\nsecond line"); err != nil {
		t.Fatalf("update failed: %v\n%s", err, out)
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

func TestCLILoadErrorKeepsOwnWords(t *testing.T) {
	workDir := setupIntegrationTest(t)
	writeRawApps(t, workDir, `{"id":"app-aaaa0001",}`)
	_, stderr, err := runAppSplit(t, workDir, "list")
	if err == nil || !strings.HasPrefix(stderr, "Error: applications.jsonl line 1: ") || !strings.HasSuffix(strings.TrimSpace(stderr), ". Fix or remove that line; bragger will not read or save the file until then.") {
		t.Errorf("err=%v stderr=%s", err, stderr)
	}
}

func TestCLIInitWritesAgentsMD(t *testing.T) {
	workDir := setupIntegrationTest(t)
	out, err := runApp(t, workDir, "init")
	if err != nil {
		t.Fatalf("init failed: %v\n%s", err, out)
	}
	if got, _ := os.ReadFile(filepath.Join(workDir, "AGENTS.md")); !bytes.Equal(got, templates.AgentsMD) {
		t.Errorf("AGENTS.md = %q, want the embedded file", got)
	}
	if !strings.Contains(out, "Created AGENTS.md") {
		t.Errorf("output = %q", out)
	}
	for _, name := range []string{".bragger", ".claude", "scripts", "package.json", "outputs"} {
		if _, err := os.Stat(filepath.Join(workDir, name)); err == nil {
			t.Errorf("%s should not exist", name)
		}
	}
}

func TestCLIInitKeepsExistingAgentsMD(t *testing.T) {
	workDir := setupIntegrationTest(t)
	path := filepath.Join(workDir, "AGENTS.md")
	if err := os.WriteFile(path, []byte("# mine\n"), 0644); err != nil {
		t.Fatal(err)
	}

	out, err := runApp(t, workDir, "init")
	if err != nil {
		t.Fatalf("init failed: %v\n%s", err, out)
	}
	if got, _ := os.ReadFile(path); string(got) != "# mine\n" {
		t.Errorf("AGENTS.md = %q", got)
	}
	if !strings.Contains(out, "AGENTS.md already exists; left it unchanged") {
		t.Errorf("output = %q", out)
	}
}

func TestCLIIgnoresOldBraggerDir(t *testing.T) {
	workDir := setupIntegrationTest(t)
	if err := os.MkdirAll(filepath.Join(workDir, ".bragger"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, ".bragger", "version"), []byte("0.4.0"), 0644); err != nil {
		t.Fatal(err)
	}
	writeRawApps(t, workDir, quietAppLine("app-aaaa0001", "Acme", 1))

	if out, err := runApp(t, workDir, "list"); err != nil || !strings.Contains(out, "Acme") {
		t.Errorf("list: err=%v output=%s", err, out)
	}
	if out, err := runApp(t, workDir, "version"); err != nil {
		t.Errorf("version: err=%v output=%s", err, out)
	}
}

func TestCLIV04WorkspaceGetsUpgradeHint(t *testing.T) {
	notesLine := `{"id":"app-aaaa0001","company":"Acme","role":"Dev","status":"applied","date_applied":"2026-01-02","notes":"x","created_at":"2026-01-02T09:00:00Z","updated_at":"2026-01-02T09:00:00Z"}`
	untimedLine := `{"id":"app-aaaa0001","company":"Acme","role":"Dev","status":"interviewing","date_applied":"2026-01-02","created_at":"2026-01-02T09:00:00Z","updated_at":"2026-01-02T09:00:00Z"}`
	for _, tc := range []struct {
		name, version, line string
	}{
		{"notes and version file", "0.4.0", notesLine},
		{"notes only", "", notesLine},
		{"version file only", "0.4.0", untimedLine},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workDir := setupIntegrationTest(t)
			if tc.version != "" {
				os.MkdirAll(filepath.Join(workDir, ".bragger"), 0755)
				os.WriteFile(filepath.Join(workDir, ".bragger", "version"), []byte(tc.version+"\n"), 0644)
			}
			writeRawApps(t, workDir, tc.line)

			_, stderr, err := runAppSplit(t, workDir, "list")
			if exitCode(err) != 1 || !strings.Contains(stderr, "line 1") || !strings.Contains(stderr, "bragger upgrade") {
				t.Errorf("exit %d, stderr %s", exitCode(err), stderr)
			}
		})
	}
}

func TestCLIRefusesUnknownStatus(t *testing.T) {
	workDir := setupIntegrationTest(t)
	writeRawApps(t, workDir, `{"id":"app-aaaa0001","company":"Acme","role":"Dev","status":"phone-screen","date_applied":"2026-01-02","history":[{"at":"2025-01-01T00:00:00Z","status":"phone-screen"}],"created_at":"2026-01-02T09:00:00Z","updated_at":"2026-01-02T09:00:00Z"}`)

	_, stderr, err := runAppSplit(t, workDir, "list")
	if err == nil || !strings.Contains(stderr, "line 1") || !strings.Contains(stderr, "phone-screen") {
		t.Errorf("err=%v stderr=%s", err, stderr)
	}
}

func TestCLIVersion(t *testing.T) {
	workDir := setupIntegrationTest(t)
	out, err := runApp(t, workDir, "version")
	if err != nil || out != "bragger v"+templates.Version+"\n" {
		t.Errorf("err=%v output=%q", err, out)
	}
}

func TestCLIAddRequiresCompanyAndRole(t *testing.T) {
	for _, args := range [][]string{{"add"}, {"add", "--company", "Acme"}, {"add", "--role", "Engineer"}} {
		workDir := setupIntegrationTest(t)
		cmd := exec.Command(binaryPath, args...)
		cmd.Dir = workDir
		cmd.Stdin = strings.NewReader("Acme\nEngineer\n")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			t.Errorf("%v: want exit 1, got %v", args, err)
		}
		if !strings.Contains(stderr.String(), "--company") || !strings.Contains(stderr.String(), "--role") {
			t.Errorf("%v: stderr should name --company and --role:\n%s", args, stderr.String())
		}
		data, _ := os.ReadFile(filepath.Join(workDir, "applications.jsonl"))
		if len(data) != 0 {
			t.Errorf("%v: no application should be created, file has: %s", args, data)
		}
	}
}

func TestCLIUpdateNoFlagsPrintsUsage(t *testing.T) {
	workDir := setupIntegrationTest(t)
	id := addTimelineApp(t, workDir)
	path := filepath.Join(workDir, "applications.jsonl")
	before, _ := os.ReadFile(path)

	_, stderr, err := runAppSplit(t, workDir, "update", id)
	if err == nil {
		t.Fatal("update without flags should fail")
	}
	if !strings.Contains(stderr, "Usage: bragger update <id> [flags]") {
		t.Errorf("stderr should print usage:\n%s", stderr)
	}
	after, _ := os.ReadFile(path)
	if !bytes.Equal(before, after) {
		t.Errorf("file changed:\n%s\n%s", before, after)
	}
}

func TestCLINoteCommandGone(t *testing.T) {
	workDir := setupIntegrationTest(t)
	_, out, err := runAppSplit(t, workDir, "note", "app-aaaa0001", "hi")
	if err == nil || !strings.Contains(out, "Unknown command: note") {
		t.Errorf("err=%v output=%s", err, out)
	}
}

func TestCLIUpdateNotesSkipsAutoClose(t *testing.T) {
	workDir := setupIntegrationTest(t)
	writeRawApps(t, workDir, quietAppLine("app-aaaa0001", "Acme", 45), quietAppLine("app-aaaa0002", "Globex", 45))

	_, stderr, err := runAppSplit(t, workDir, "update", "app-aaaa0001", "--notes", "late reply")
	if err != nil {
		t.Fatalf("update failed: %v\n%s", err, stderr)
	}
	if !strings.Contains(stderr, "Closed 1 application as no-response (no change in 30+ days): app-aaaa0002") || strings.Contains(stderr, "app-aaaa0001") {
		t.Errorf("only the second app should close:\n%s", stderr)
	}
	stdout, _, _ := runAppSplit(t, workDir, "show", "app-aaaa0001", "--json")
	var app models.Application
	mustJSON(t, stdout, &app)
	if len(app.History) == 0 || app.History[len(app.History)-1].Note == "" {
		t.Errorf("history should end with a note event: %+v", app.History)
	}
	for _, ev := range app.History {
		if ev.Status == models.StatusNoResponse {
			t.Errorf("first app has a no-response event: %+v", app.History)
		}
	}
}

func TestKBUpdateProfileEntryInOtherCategory(t *testing.T) {
	workDir := setupIntegrationTest(t)

	path := filepath.Join(workDir, "candidate-kb.jsonl")
	line := `{"id":"kb-0000bbbb","type":"profile","category":"achievement","data":{"x":"y"},"created_at":"2026-01-01T00:00:00Z","updated_at":"2026-01-01T00:00:00Z"}` + "\n"
	if err := os.WriteFile(path, []byte(line), 0644); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := runAppSplit(t, workDir, "kb", "show", "--json")
	if err != nil || !strings.Contains(stdout, "kb-0000bbbb") {
		t.Fatalf("entry should show: %v\n%s", err, stdout)
	}

	before, _ := os.ReadFile(path)
	for _, bad := range []string{`null`, `[]`, `{"a":1} oops`} {
		_, _, err := runAppSplit(t, workDir, "kb", "update", "kb-0000bbbb", "--data", bad)
		if exitCode(err) != 1 {
			t.Errorf("--data %s: expected exit 1, got %v", bad, err)
		}
		if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
			t.Errorf("--data %s changed the file", bad)
		}
	}

	if out, err := runApp(t, workDir, "kb", "update", "kb-0000bbbb", "--data", `{"note":"new"}`); err != nil {
		t.Fatalf("update failed: %v\n%s", err, out)
	}
	stdout, _, _ = runAppSplit(t, workDir, "kb", "show", "--json")
	if !strings.Contains(stdout, `"note": "new"`) && !strings.Contains(stdout, `"note":"new"`) {
		t.Errorf("data not updated:\n%s", stdout)
	}
}

func TestCLIErrorsOnStderr(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		stdin string
		setup func(dir string)
	}{
		{name: "show missing", args: []string{"show", "nosuch"}},
		{name: "update missing", args: []string{"update", "nosuch", "--status", "rejected"}},
		{name: "remove missing", args: []string{"remove", "nosuch"}, stdin: "y\n"},
		{name: "kb update missing", args: []string{"kb", "update", "nosuch", "--content", "x"}},
		{name: "add without role", args: []string{"add", "--company", "Acme"}},
		{
			name: "list --json malformed file",
			args: []string{"list", "--json"},
			setup: func(dir string) {
				os.WriteFile(filepath.Join(dir, "applications.jsonl"), []byte("{not json\n"), 0644)
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			workDir := setupIntegrationTest(t)
			if tc.setup != nil {
				tc.setup(workDir)
			}
			cmd := exec.Command(binaryPath, tc.args...)
			cmd.Dir = workDir
			cmd.Stdin = strings.NewReader(tc.stdin)
			var out, errOut bytes.Buffer
			cmd.Stdout = &out
			cmd.Stderr = &errOut
			err := cmd.Run()
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
				t.Errorf("exit = %v, want exit status 1", err)
			}
			if out.Len() != 0 {
				t.Errorf("stdout = %q, want empty", out.String())
			}
			if errOut.Len() == 0 {
				t.Error("stderr is empty")
			}
		})
	}
}

func TestCLIHelpExitsZero(t *testing.T) {
	workDir := setupIntegrationTest(t)

	// Usage goes to stdout.
	for _, args := range [][]string{
		{"-h"}, {"--help"}, {"help"}, {"kb"}, {"kb", "-h"}, {"kb", "--help"}, {"kb", "help"},
	} {
		stdout, stderr, err := runAppSplit(t, workDir, args...)
		if err != nil || !strings.Contains(stdout, "Usage:") {
			t.Errorf("%v: err=%v stdout=%s stderr=%s", args, err, stdout, stderr)
		}
	}

	// Each command's own flags go to stderr (flag package).
	for _, args := range [][]string{
		{"init", "-h"}, {"add", "-h"}, {"list", "-h"}, {"show", "-h"},
		{"update", "-h"}, {"remove", "-h"}, {"stats", "-h"}, {"version", "-h"},
		{"kb", "add", "-h"}, {"kb", "show", "-h"}, {"kb", "update", "-h"}, {"kb", "remove", "-h"},
	} {
		_, stderr, err := runAppSplit(t, workDir, args...)
		if err != nil || strings.Contains(stderr, "not found") {
			t.Errorf("%v: err=%v stderr=%s", args, err, stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(workDir, "AGENTS.md")); err == nil {
		t.Error("init -h wrote AGENTS.md")
	}
}

func TestCLIBareBraggerStillFails(t *testing.T) {
	_, stderr, err := runAppSplit(t, setupIntegrationTest(t))
	if exitCode(err) != 1 || !strings.Contains(stderr, "Usage:") {
		t.Errorf("exit %d, stderr %s", exitCode(err), stderr)
	}
}

func TestCLIStrayArgumentsSaveNothing(t *testing.T) {
	workDir := setupIntegrationTest(t)
	appsPath := filepath.Join(workDir, "applications.jsonl")
	kbPath := filepath.Join(workDir, "candidate-kb.jsonl")

	_, stderr, err := runAppSplit(t, workDir, "add", "--company", "Acme", "--role", "Senior", "Engineer", "--status", "interviewing")
	if exitCode(err) != 1 || !strings.Contains(stderr, `"Engineer"`) {
		t.Errorf("add: exit %d, stderr %s", exitCode(err), stderr)
	}
	if _, err := os.Stat(appsPath); err == nil {
		t.Error("add saved something")
	}

	_, stderr, err = runAppSplit(t, workDir, "kb", "add", "--category", "achievement", "--content", "Led", "the", "migration", "--source", "user")
	if exitCode(err) != 1 || !strings.Contains(stderr, `"the"`) {
		t.Errorf("kb add: exit %d, stderr %s", exitCode(err), stderr)
	}
	if _, err := os.Stat(kbPath); err == nil {
		t.Error("kb add saved something")
	}

	out, err := runApp(t, workDir, "add", "--company", "Acme", "--role", "Engineer")
	if err != nil {
		t.Fatal(out)
	}
	id := regexp.MustCompile(`app-[0-9a-f]+`).FindString(out)
	out, err = runApp(t, workDir, "kb", "add", "--category", "achievement", "--content", "Led")
	if err != nil {
		t.Fatal(out)
	}
	kbID := regexp.MustCompile(`kb-[0-9a-f]+`).FindString(out)
	appsBefore, _ := os.ReadFile(appsPath)
	kbBefore, _ := os.ReadFile(kbPath)

	_, stderr, err = runAppSplit(t, workDir, "update", id, "--notes", "Phone", "screen")
	if exitCode(err) != 1 || !strings.Contains(stderr, `"screen"`) {
		t.Errorf("update: exit %d, stderr %s", exitCode(err), stderr)
	}
	_, stderr, err = runAppSplit(t, workDir, "kb", "update", kbID, "--content", "New", "text")
	if exitCode(err) != 1 || !strings.Contains(stderr, `"text"`) {
		t.Errorf("kb update: exit %d, stderr %s", exitCode(err), stderr)
	}
	if after, _ := os.ReadFile(appsPath); !bytes.Equal(appsBefore, after) {
		t.Error("update changed applications.jsonl")
	}
	if after, _ := os.ReadFile(kbPath); !bytes.Equal(kbBefore, after) {
		t.Error("kb update changed candidate-kb.jsonl")
	}
}

func TestCLIParallelWritesKeepEveryRecord(t *testing.T) {
	workDir := setupIntegrationTest(t)

	var wg sync.WaitGroup
	for i := range 20 {
		for _, args := range [][]string{
			{"kb", "add", "--category", "achievement", "--content", fmt.Sprintf("fact %d", i)},
			{"add", "--company", "Acme", "--role", fmt.Sprintf("Role %d", i)},
		} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if out, err := runApp(t, workDir, args...); err != nil {
					t.Errorf("%v: %v\n%s", args, err, out)
				}
			}()
		}
	}
	wg.Wait()

	stdout, stderr, err := runAppSplit(t, workDir, "kb", "show", "--json")
	if err != nil {
		t.Fatalf("kb show: %v\n%s", err, stderr)
	}
	var entries []models.KBEntry
	mustJSON(t, stdout, &entries)
	if len(entries) != 20 {
		t.Errorf("kb has %d entries, want 20", len(entries))
	}

	stdout, stderr, err = runAppSplit(t, workDir, "list", "--json")
	if err != nil {
		t.Fatalf("list: %v\n%s", err, stderr)
	}
	var apps []models.Application
	mustJSON(t, stdout, &apps)
	if len(apps) != 20 {
		t.Errorf("list has %d applications, want 20", len(apps))
	}

	if locks, _ := filepath.Glob(filepath.Join(workDir, "*.lock")); len(locks) > 0 {
		t.Errorf("lock files left behind: %v", locks)
	}
}

func TestCLIReadCommandsRefuseStrayArguments(t *testing.T) {
	workDir := setupIntegrationTest(t)
	writeRawApps(t, workDir, quietAppLine("app-aaaa0001", "Acme", 1))

	for _, tc := range []struct {
		args  []string
		stray string
	}{
		{[]string{"show", "app-aaaa0001", "extra", "--json"}, "extra"},
		{[]string{"kb", "show", "contact", "x", "--json"}, "x"},
		{[]string{"list", "foo", "--json"}, "foo"},
		{[]string{"stats", "foo"}, "foo"},
	} {
		stdout, stderr, err := runAppSplit(t, workDir, tc.args...)
		if exitCode(err) != 1 || stdout != "" || !strings.Contains(stderr, `"`+tc.stray+`"`) {
			t.Errorf("%v: exit %d, stdout %q, stderr %q", tc.args, exitCode(err), stdout, stderr)
		}
	}
}

func TestCLIRefusedCommandsTouchNoData(t *testing.T) {
	workDir := setupIntegrationTest(t)
	writeRawApps(t, workDir, "{not json")
	for _, cmd := range []string{"add", "list", "show", "stats"} {
		if _, stderr, err := runAppSplit(t, workDir, cmd, "-h"); err != nil {
			t.Errorf("%s -h with a malformed file: %v\n%s", cmd, err, stderr)
		}
	}

	// update targets app-bbbb0002 so auto-close would not skip the quiet one.
	path := filepath.Join(workDir, "applications.jsonl")
	for _, tc := range []struct {
		args   []string
		reason string
	}{
		{[]string{"add", "--company", "Acme", "--role", "Senior", "Engineer"}, `"Engineer"`},
		{[]string{"update", "app-bbbb0002", "--status", "bogus"}, "--status must be one of"},
	} {
		writeRawApps(t, workDir, quietAppLine("app-aaaa0001", "Acme", 45))
		before, _ := os.ReadFile(path)
		_, stderr, err := runAppSplit(t, workDir, tc.args...)
		if exitCode(err) != 1 || !strings.Contains(stderr, tc.reason) {
			t.Errorf("%v: exit %d, stderr %s", tc.args, exitCode(err), stderr)
		}
		if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
			t.Errorf("%v changed the file:\n%s", tc.args, after)
		}
	}
}

func TestTruncateKeepsUTF8(t *testing.T) {
	s := strings.Repeat("a", 56) + "é and more text"
	if got := truncate(s, 60); !utf8.ValidString(got) {
		t.Errorf("truncate split a character: %q", got)
	}
}

func TestKBShowKeepsHTMLCharacters(t *testing.T) {
	workDir := setupIntegrationTest(t)
	if out, err := runApp(t, workDir, "kb", "add", "--category", "experience",
		"--data", `{"company":"R&D <Labs>","role":"Engineer","start_date":"2020-01"}`); err != nil {
		t.Fatalf("kb add failed: %v\n%s", err, out)
	}
	if out, _ := runApp(t, workDir, "kb", "show"); !strings.Contains(out, "R&D <Labs>") {
		t.Errorf("summary escaped HTML:\n%s", out)
	}
}

func TestCLIReadOnlyWorkspaceStillReads(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	workDir := setupIntegrationTest(t)
	writeRawApps(t, workDir, quietAppLine("app-aaaa0001", "Acme", 1))
	if err := os.Chmod(workDir, 0555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(workDir, 0755) })
	if f, err := os.Create(filepath.Join(workDir, "probe")); err == nil {
		f.Close()
		t.Skip("this OS ignores read-only directories")
	}

	for _, args := range [][]string{
		{"list", "--json"}, {"show", "app-aaaa0001", "--json"}, {"stats", "--json"},
	} {
		stdout, stderr, err := runAppSplit(t, workDir, args...)
		if err != nil {
			t.Errorf("%v: %v\n%s", args, err, stderr)
			continue
		}
		var v any
		mustJSON(t, stdout, &v)
	}
}

func TestCLIShowLoneDashDoesNotCrash(t *testing.T) {
	workDir := setupIntegrationTest(t)
	for _, args := range [][]string{{"show", "-"}, {"kb", "show", "-"}} {
		_, stderr, err := runAppSplit(t, workDir, args...)
		if exitCode(err) > 1 || strings.Contains(stderr, "goroutine") || strings.Contains(stderr, "stack overflow") {
			t.Errorf("%v: exit %d, stderr %.300s", args, exitCode(err), stderr)
		}
	}
}
