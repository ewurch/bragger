package models

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"
)

// KBEntryType distinguishes between profile and contextual entries
type KBEntryType string

const (
	KBTypeProfile KBEntryType = "profile"
	KBTypeContext KBEntryType = "context"
)

// FieldSpec describes the keys a profile category accepts. Every value is a
// string, except the keys in Lists, which are lists of strings.
type FieldSpec struct {
	Required, Optional, Lists []string
}

// ProfileFields maps each profile category to its fields. A category outside
// this map is a context category.
var ProfileFields = map[string]FieldSpec{
	"contact":        {Required: []string{"name", "email"}, Optional: []string{"phone", "location", "linkedin", "github", "website"}},
	"experience":     {Required: []string{"company", "role", "start_date"}, Optional: []string{"end_date", "location", "description", "highlights"}, Lists: []string{"highlights"}},
	"education":      {Required: []string{"institution", "degree"}, Optional: []string{"field", "start_date", "end_date", "gpa"}},
	"skills":         {Optional: []string{"languages", "frameworks", "tools", "databases", "cloud", "other"}, Lists: []string{"languages", "frameworks", "tools", "databases", "cloud", "other"}},
	"certifications": {Required: []string{"name"}, Optional: []string{"issuer", "date", "expiry_date", "credential_id"}},
	"languages":      {Required: []string{"language"}, Optional: []string{"proficiency"}},
}

// IsProfileCategory reports whether entries of this category hold structured data.
func IsProfileCategory(category string) bool {
	_, ok := ProfileFields[category]
	return ok
}

// DecodeDataObject parses data as one JSON object, refusing anything else.
func DecodeDataObject(data string) (map[string]any, error) {
	var v any
	if err := json.Unmarshal([]byte(data), &v); err != nil {
		return nil, fmt.Errorf("invalid JSON: %v", err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("--data must be a JSON object")
	}
	return m, nil
}

// CheckProfileData parses data as a JSON object and checks it against the
// category's field table.
func CheckProfileData(category, data string) (map[string]any, error) {
	spec, ok := ProfileFields[category]
	if !ok {
		return nil, fmt.Errorf("unknown category %q", category)
	}
	m, err := DecodeDataObject(data)
	if err != nil {
		return nil, err
	}

	allowed := append(append([]string{}, spec.Required...), spec.Optional...)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !slices.Contains(allowed, k) {
			return nil, fmt.Errorf("unknown field %q for %s (allowed: %s)", k, category, strings.Join(allowed, ", "))
		}
		if slices.Contains(spec.Lists, k) {
			list, ok := m[k].([]any)
			if !ok {
				return nil, fmt.Errorf("%s must be a list of strings", k)
			}
			for _, item := range list {
				if _, ok := item.(string); !ok {
					return nil, fmt.Errorf("%s must be a list of strings", k)
				}
			}
		} else if _, ok := m[k].(string); !ok {
			return nil, fmt.Errorf("%s must be a string", k)
		}
	}
	for _, k := range spec.Required {
		if v, _ := m[k].(string); v == "" {
			return nil, fmt.Errorf("%s is required", k)
		}
	}
	return m, nil
}

// KBEntry is the unified wrapper for all knowledge base entries
type KBEntry struct {
	ID        string      `json:"id"`
	Type      KBEntryType `json:"type"`
	Category  string      `json:"category"`
	Data      any         `json:"data,omitempty"`    // For profile entries (fields per ProfileFields)
	Content   string      `json:"content,omitempty"` // For context entries (free text)
	Source    string      `json:"source,omitempty"`  // Where the fact came from (free text)
	CreatedAt time.Time   `json:"created_at"`
	UpdatedAt time.Time   `json:"updated_at"`
}

// GenerateKBID generates a unique ID for KB entries
func GenerateKBID() string {
	bytes := make([]byte, 4)
	rand.Read(bytes)
	return "kb-" + hex.EncodeToString(bytes)
}

// NewProfileEntry creates a new profile KB entry
func NewProfileEntry(category string, data map[string]any, source string) *KBEntry {
	now := time.Now()
	return &KBEntry{
		ID:        GenerateKBID(),
		Type:      KBTypeProfile,
		Category:  category,
		Data:      data,
		Source:    source,
		CreatedAt: now,
		UpdatedAt: now,
	}
}

// NewContextEntry creates a new contextual KB entry
func NewContextEntry(category string, content string, source string) *KBEntry {
	now := time.Now()
	return &KBEntry{
		ID:        GenerateKBID(),
		Type:      KBTypeContext,
		Category:  category,
		Content:   content,
		Source:    source,
		CreatedAt: now,
		UpdatedAt: now,
	}
}
