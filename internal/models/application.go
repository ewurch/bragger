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
	StatusWithdrawn    Status = "withdrawn"
	StatusNoResponse   Status = "no-response"
)

// AllStatuses lists every valid status, in display order.
var AllStatuses = []Status{StatusApplied, StatusInterviewing, StatusRejected, StatusOffer, StatusWithdrawn, StatusNoResponse}

// QuietAfter is how long an application can go without a change before
// bragger treats it as quiet.
const QuietAfter = 30 * 24 * time.Hour

func (s Status) IsValid() bool {
	for _, v := range AllStatuses {
		if s == v {
			return true
		}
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
// stamped with lastChange (UpdatedAt when nothing better is known). An empty
// status becomes applied. It reports whether anything changed.
func (a *Application) MigrateLegacy() bool {
	at := a.UpdatedAt
	if t, ok := a.lastChange(); ok {
		at = t
	}
	changed := false
	if a.Status == "" {
		a.Status = StatusApplied
		changed = true
	}
	if a.Notes != "" {
		a.AddNote(a.Notes, at)
		a.Notes = ""
		changed = true
	}
	if last := a.timelineStatus(); a.Status != last {
		a.History = append(a.History, Event{At: at, Status: a.Status})
		changed = true
	}
	return changed
}

// lastChange is when the application last changed: UpdatedAt, or the applied
// date when UpdatedAt is unset. It reports false when neither is usable.
func (a *Application) lastChange() (time.Time, bool) {
	if !a.UpdatedAt.IsZero() {
		return a.UpdatedAt, true
	}
	t, err := time.ParseInLocation("2006-01-02", a.DateApplied, time.Local)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// AutoClose marks applied applications with no change for QuietAfter as
// no-response, recorded as an automatic timeline event. It returns the closed
// applications in input order.
func AutoClose(apps []*Application, now time.Time) []*Application {
	var closed []*Application
	for _, a := range apps {
		if a.Status != StatusApplied {
			continue
		}
		if last, ok := a.lastChange(); ok && now.Sub(last) >= QuietAfter {
			a.SetStatus(StatusNoResponse, now, true)
			a.UpdatedAt = now
			closed = append(closed, a)
		}
	}
	return closed
}

// QuietDays is the whole days since the last change of an interviewing
// application that has been quiet for QuietAfter or more, and 0 otherwise.
func (a *Application) QuietDays(now time.Time) int {
	if a.Status != StatusInterviewing {
		return 0
	}
	last, ok := a.lastChange()
	if !ok || now.Sub(last) < QuietAfter {
		return 0
	}
	return int(now.Sub(last) / (24 * time.Hour))
}
