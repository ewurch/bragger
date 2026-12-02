package models

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"time"
)

type Status string

const (
	StatusApplied      Status = "applied"
	StatusInterviewing Status = "interviewing"
	StatusRejected     Status = "rejected"
	StatusOffer        Status = "offer"
)

func (s Status) IsValid() bool {
	switch s {
	case StatusApplied, StatusInterviewing, StatusRejected, StatusOffer:
		return true
	}
	return false
}

// Event is one entry in an application's timeline: a status change or a note.
type Event struct {
	At     time.Time `json:"at"`
	Status Status    `json:"status,omitempty"`
	Auto   bool      `json:"auto,omitempty"`
	Note   string    `json:"note,omitempty"`
}

type Application struct {
	ID          string  `json:"id"`
	Company     string  `json:"company"`
	Role        string  `json:"role"`
	Status      Status  `json:"status"`
	DateApplied string  `json:"date_applied"`
	JDURL       string  `json:"jd_url,omitempty"`
	JDContent   string  `json:"jd_content,omitempty"`
	ResumePath  string  `json:"resume_path,omitempty"`
	CompanyURL  string  `json:"company_url,omitempty"`
	History     []Event `json:"history,omitempty"`
	// Notes is the legacy free-text field, read only so it can be migrated into History.
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func GenerateID() string {
	bytes := make([]byte, 4)
	rand.Read(bytes)
	return "app-" + hex.EncodeToString(bytes)
}

func NewApplication(company, role string) *Application {
	now := time.Now()
	return &Application{
		ID:          GenerateID(),
		Company:     company,
		Role:        role,
		Status:      StatusApplied,
		DateApplied: now.Format("2006-01-02"),
		CreatedAt:   now,
		UpdatedAt:   now,
	}
}

// SetStatus records a status change in the timeline. Setting the current
// status again is a no-op.
func (a *Application) SetStatus(s Status, at time.Time, auto bool) {
	if s == a.Status {
		return
	}
	a.History = append(a.History, Event{At: at, Status: s, Auto: auto})
	a.Status = s
}

// AddNote appends a note to the timeline.
func (a *Application) AddNote(text string, at time.Time) {
	a.History = append(a.History, Event{At: at, Note: text})
}

// Validate reports data that cannot be trusted: a legacy notes field, or a
// status that disagrees with the timeline.
func (a *Application) Validate() error {
	if a.Notes != "" {
		return fmt.Errorf("old \"notes\" field. Run 'bragger upgrade' to move notes into the timeline.")
	}
	last := a.timelineStatus()
	if a.Status != last {
		return fmt.Errorf("status %q does not match the timeline (last status: %q). Fix that line by hand.", a.Status, last)
	}
	return nil
}

// timelineStatus is the status the timeline ends on: the last status event,
// or applied when it has none.
func (a *Application) timelineStatus() Status {
	last := StatusApplied
	for _, e := range a.History {
		if e.Status != "" {
			last = e.Status
		}
	}
	return last
}

// MigrateLegacy moves a v0.4 record into the timeline: its notes become a
// note event and a status the timeline lacks becomes a status event, both
// stamped with UpdatedAt, which stays as it was. It reports whether anything
// changed.
func (a *Application) MigrateLegacy() bool {
	changed := false
	if a.Notes != "" {
		a.AddNote(a.Notes, a.UpdatedAt)
		a.Notes = ""
		changed = true
	}
	if last := a.timelineStatus(); a.Status != last {
		a.History = append(a.History, Event{At: a.UpdatedAt, Status: a.Status})
		changed = true
	}
	return changed
}
