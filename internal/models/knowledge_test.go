package models

import (
	"strings"
	"testing"
)

func TestCheckProfileData(t *testing.T) {
	tests := []struct {
		name     string
		category string
		data     string
		wantErr  string // empty means accepted
	}{
		{"contact", "contact", `{"name":"Jane Roe","email":"jane@example.com"}`, ""},
		{"experience with highlights", "experience", `{"company":"Acme","role":"Engineer","start_date":"2020-01","highlights":["a","b"]}`, ""},
		{"skills empty", "skills", `{}`, ""},
		{"skills empty list", "skills", `{"languages":[]}`, ""},
		{"certification", "certifications", `{"name":"Cert","credential_id":"X1"}`, ""},
		{"null", "contact", `null`, "--data must be a JSON object"},
		{"array", "contact", `[]`, "must be a JSON object"},
		{"string", "contact", `"x"`, "must be a JSON object"},
		{"trailing text", "contact", `{"name":"Jane"} oops`, "invalid JSON"},
		{"unknown key", "experience", `{"company":"Acme","role":"E","start_date":"2020-01","highlight":["a"]}`, `unknown field "highlight" for experience (allowed: company, role, start_date, end_date, location, description, highlights)`},
		{"missing email", "contact", `{"name":"Jane"}`, "email is required"},
		{"empty email", "contact", `{"name":"Jane","email":""}`, "email is required"},
		{"highlights not list", "experience", `{"company":"Acme","role":"E","start_date":"2020-01","highlights":"a"}`, "highlights must be a list of strings"},
		{"highlights bad item", "experience", `{"company":"Acme","role":"E","start_date":"2020-01","highlights":[1]}`, "highlights must be a list of strings"},
		{"location number", "experience", `{"company":"Acme","role":"E","start_date":"2020-01","location":42}`, "location must be a string"},
		{"skills object list", "skills", `{"languages":{"a":1}}`, "languages must be a list of strings"},
		{"unknown category", "nosuch", `{}`, "unknown category"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CheckProfileData(tt.category, tt.data)
			if tt.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got == nil {
					t.Fatal("expected a map")
				}
				return
			}
			if err == nil {
				t.Fatalf("expected error containing %q", tt.wantErr)
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err, tt.wantErr)
			}
		})
	}

	if !IsProfileCategory("experience") || IsProfileCategory("skill-detail") {
		t.Error("IsProfileCategory misclassified")
	}
}

func TestGenerateKBID(t *testing.T) {
	id1 := GenerateKBID()
	id2 := GenerateKBID()

	if id1 == id2 {
		t.Error("expected unique IDs, got duplicates")
	}
	if !strings.HasPrefix(id1, "kb-") {
		t.Errorf("expected ID to start with 'kb-', got %q", id1)
	}
	if len(id1) != 11 { // "kb-" + 8 hex chars
		t.Errorf("expected ID length 11, got %d", len(id1))
	}
}

func TestNewProfileEntry(t *testing.T) {
	data := map[string]any{"name": "John", "email": "j@e.com"}
	entry := NewProfileEntry("contact", data, "test-source")

	if entry.Type != KBTypeProfile {
		t.Errorf("expected type %q, got %q", KBTypeProfile, entry.Type)
	}
	if entry.Category != "contact" {
		t.Errorf("expected category %q, got %q", "contact", entry.Category)
	}
	if entry.Source != "test-source" {
		t.Errorf("expected source 'test-source', got %q", entry.Source)
	}
	if !strings.HasPrefix(entry.ID, "kb-") {
		t.Errorf("expected ID to start with 'kb-', got %q", entry.ID)
	}
}

func TestNewContextEntry(t *testing.T) {
	entry := NewContextEntry("achievement", "Led a team", "user")

	if entry.Type != KBTypeContext {
		t.Errorf("expected type %q, got %q", KBTypeContext, entry.Type)
	}
	if entry.Category != "achievement" {
		t.Errorf("expected category 'achievement', got %q", entry.Category)
	}
	if entry.Content != "Led a team" {
		t.Errorf("expected content 'Led a team', got %q", entry.Content)
	}
}
