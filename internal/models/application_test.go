package models

import (
	"strings"
	"testing"
	"time"
)

func TestNewApplication(t *testing.T) {
	company := "Test Corp"
	role := "Software Engineer"

	app := NewApplication(company, role)

	if app.Company != company {
		t.Errorf("expected company %q, got %q", company, app.Company)
	}
	if app.Role != role {
		t.Errorf("expected role %q, got %q", role, app.Role)
	}
	if app.Status != StatusApplied {
		t.Errorf("expected status %q, got %q", StatusApplied, app.Status)
	}
	if app.DateApplied != time.Now().Format("2006-01-02") {
		t.Errorf("expected date_applied to be today, got %q", app.DateApplied)
	}
	if !strings.HasPrefix(app.ID, "app-") {
		t.Errorf("expected ID to start with 'app-', got %q", app.ID)
	}
	if len(app.ID) != 12 { // "app-" + 8 hex chars
		t.Errorf("expected ID length 12, got %d", len(app.ID))
	}
}

func TestGenerateID(t *testing.T) {
	id1 := GenerateID()
	id2 := GenerateID()

	if id1 == id2 {
		t.Error("expected unique IDs, got duplicates")
	}
	if !strings.HasPrefix(id1, "app-") {
		t.Errorf("expected ID to start with 'app-', got %q", id1)
	}
}

func TestStatusIsValid(t *testing.T) {
	tests := []struct {
		status Status
		valid  bool
	}{
		{StatusApplied, true},
		{StatusInterviewing, true},
		{StatusRejected, true},
		{StatusOffer, true},
		{Status("invalid"), false},
		{Status(""), false},
		{Status("APPLIED"), false}, // case sensitive
	}

	for _, tt := range tests {
		t.Run(string(tt.status), func(t *testing.T) {
			if got := tt.status.IsValid(); got != tt.valid {
				t.Errorf("Status(%q).IsValid() = %v, want %v", tt.status, got, tt.valid)
			}
		})
	}
}

func TestApplicationFields(t *testing.T) {
	app := NewApplication("Company", "Role")

	// Test setting optional fields
	app.JDURL = "https://example.com/job"
	app.JDContent = "This is a job description"
	app.CompanyURL = "https://example.com"
	app.ResumePath = "outputs/resume.html"
	app.Notes = "Applied via referral"

	if app.JDURL != "https://example.com/job" {
		t.Errorf("JDURL not set correctly")
	}
	if app.JDContent != "This is a job description" {
		t.Errorf("JDContent not set correctly")
	}
	if app.CompanyURL != "https://example.com" {
		t.Errorf("CompanyURL not set correctly")
	}
	if app.ResumePath != "outputs/resume.html" {
		t.Errorf("ResumePath not set correctly")
	}
	if app.Notes != "Applied via referral" {
		t.Errorf("Notes not set correctly")
	}
}

func TestSetStatusAppendsEvent(t *testing.T) {
	app := NewApplication("Company", "Role")
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)

	app.SetStatus(StatusInterviewing, at, false)

	if app.Status != StatusInterviewing {
		t.Errorf("Status = %q, want interviewing", app.Status)
	}
	want := []Event{{At: at, Status: StatusInterviewing}}
	if len(app.History) != 1 || app.History[0] != want[0] {
		t.Errorf("History = %+v, want %+v", app.History, want)
	}
}

func TestSetStatusSameStatusNoEvent(t *testing.T) {
	app := NewApplication("Company", "Role")

	app.SetStatus(StatusApplied, time.Now(), false)

	if len(app.History) != 0 {
		t.Errorf("History = %+v, want empty", app.History)
	}
}

func TestAddNote(t *testing.T) {
	app := NewApplication("Company", "Role")
	t1 := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	t2 := t1.Add(24 * time.Hour)

	app.AddNote("first", t1)
	app.AddNote("second", t2)

	want := []Event{{At: t1, Note: "first"}, {At: t2, Note: "second"}}
	if len(app.History) != 2 || app.History[0] != want[0] || app.History[1] != want[1] {
		t.Errorf("History = %+v, want %+v", app.History, want)
	}
}

func TestValidate(t *testing.T) {
	at := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		app     Application
		wantErr string
	}{
		{"no history, applied", Application{Status: StatusApplied}, ""},
		{"history matches status", Application{
			Status:  StatusInterviewing,
			History: []Event{{At: at, Status: StatusInterviewing}, {At: at, Note: "x"}},
		}, ""},
		{"no history, offer", Application{Status: StatusOffer}, `does not match the timeline`},
		{"stale status", Application{
			Status:  StatusApplied,
			History: []Event{{At: at, Status: StatusRejected}},
		}, `last status: "rejected"`},
		{"legacy notes", Application{Status: StatusApplied, Notes: "x"}, `old "notes" field`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.app.Validate()
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want containing %q", err, tt.wantErr)
			}
		})
	}

	err := (&Application{Status: StatusApplied, Notes: "x"}).Validate()
	if !strings.Contains(err.Error(), "bragger upgrade") {
		t.Errorf("legacy notes error should mention bragger upgrade: %v", err)
	}
}

func TestMigrateLegacy(t *testing.T) {
	at := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	app := &Application{ID: "app-1", Status: StatusOffer, Notes: "Referral", UpdatedAt: at}

	if !app.MigrateLegacy() {
		t.Fatal("expected a change")
	}
	want := []Event{{At: at, Note: "Referral"}, {At: at, Status: StatusOffer}}
	if len(app.History) != 2 || app.History[0] != want[0] || app.History[1] != want[1] {
		t.Errorf("history = %+v, want %+v", app.History, want)
	}
	if app.Notes != "" || !app.UpdatedAt.Equal(at) {
		t.Errorf("notes %q, updated_at %v", app.Notes, app.UpdatedAt)
	}
	if err := app.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
	if app.MigrateLegacy() {
		t.Error("second call should change nothing")
	}
}

func TestMigrateLegacyNothingToDo(t *testing.T) {
	app := &Application{ID: "app-1", Status: StatusApplied, UpdatedAt: time.Now()}
	if app.MigrateLegacy() || len(app.History) != 0 {
		t.Errorf("expected no change, history %+v", app.History)
	}
}

func TestMigrateLegacyPreservesText(t *testing.T) {
	text := "line one\nsaid \"great\" — ok ✓"
	app := &Application{ID: "app-1", Status: StatusApplied, Notes: text, UpdatedAt: time.Now()}
	app.MigrateLegacy()
	if len(app.History) != 1 || app.History[0].Note != text {
		t.Errorf("history = %+v, want note %q", app.History, text)
	}
}
