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

func TestAutoClose(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	mk := func(id string, s Status, age time.Duration) *Application {
		a := &Application{ID: id, Status: s, UpdatedAt: now.Add(-age)}
		if s != StatusApplied {
			a.History = []Event{{At: a.UpdatedAt, Status: s}}
		}
		return a
	}
	quiet := mk("a", StatusApplied, 30*day)
	fresh := mk("b", StatusApplied, 29*day)
	interviewing := mk("c", StatusInterviewing, 60*day)
	rejected := mk("d", StatusRejected, 60*day)

	closed := AutoClose([]*Application{quiet, fresh, interviewing, rejected}, now)

	if len(closed) != 1 || closed[0] != quiet {
		t.Fatalf("expected only the quiet application closed, got %v", closed)
	}
	if quiet.Status != StatusNoResponse {
		t.Errorf("status = %q, want no-response", quiet.Status)
	}
	last := quiet.History[len(quiet.History)-1]
	if last != (Event{At: now, Status: StatusNoResponse, Auto: true}) {
		t.Errorf("last event = %+v", last)
	}
	if !quiet.UpdatedAt.Equal(now) {
		t.Errorf("UpdatedAt = %v, want %v", quiet.UpdatedAt, now)
	}
	if fresh.Status != StatusApplied || len(fresh.History) != 0 {
		t.Errorf("fresh application changed: %+v", fresh)
	}
	if interviewing.Status != StatusInterviewing || rejected.Status != StatusRejected {
		t.Errorf("non-applied applications changed")
	}
}

func TestAutoCloseZeroUpdatedAt(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.Local)
	old := &Application{ID: "a", Status: StatusApplied, DateApplied: now.AddDate(0, 0, -60).Format("2006-01-02")}
	bad := &Application{ID: "b", Status: StatusApplied, DateApplied: "bad"}

	closed := AutoClose([]*Application{old, bad}, now)

	if len(closed) != 1 || closed[0] != old {
		t.Fatalf("expected only the dated application closed, got %v", closed)
	}
	if bad.Status != StatusApplied {
		t.Errorf("application with unparseable date changed: %+v", bad)
	}
}

func TestQuietDays(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	tests := []struct {
		status Status
		age    time.Duration
		want   int
	}{
		{StatusInterviewing, 45 * day, 45},
		{StatusInterviewing, 10 * day, 0},
		{StatusApplied, 45 * day, 0},
	}
	for _, tt := range tests {
		a := &Application{Status: tt.status, UpdatedAt: now.Add(-tt.age)}
		if got := a.QuietDays(now); got != tt.want {
			t.Errorf("%s at %v: QuietDays = %d, want %d", tt.status, tt.age, got, tt.want)
		}
	}
}

func TestStatusIsValidNew(t *testing.T) {
	for _, s := range []Status{"withdrawn", "no-response"} {
		if !s.IsValid() {
			t.Errorf("%q should be valid", s)
		}
	}
	if Status("ghosted").IsValid() {
		t.Error("ghosted should be invalid")
	}
}

func TestMigrateLegacyEmptyStatusBecomesApplied(t *testing.T) {
	app := &Application{ID: "app-1", UpdatedAt: time.Now()}
	if !app.MigrateLegacy() {
		t.Fatal("expected a change")
	}
	if app.Status != StatusApplied {
		t.Errorf("status = %q, want applied", app.Status)
	}
	for _, e := range app.History {
		if e.Status == "" && e.Note == "" {
			t.Errorf("empty event appended: %+v", e)
		}
	}
	if err := app.Validate(); err != nil {
		t.Errorf("Validate: %v", err)
	}
}

func TestMigrateLegacyStampsWithLastChange(t *testing.T) {
	app := &Application{ID: "app-1", Status: StatusApplied, DateApplied: "2025-03-10", Notes: "Referral"}
	app.MigrateLegacy()
	if len(app.History) != 1 || app.History[0].At.Format("2006-01-02") != "2025-03-10" {
		t.Errorf("history = %+v, want note dated 2025-03-10", app.History)
	}
}
