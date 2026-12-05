package model

import (
	"database/sql"
	"testing"
)

func TestContainsName(t *testing.T) {
	existing := []string{"Jane Doe", "John Smith"}

	tests := []struct {
		name string
		want bool
	}{
		{"Jane Doe", true},
		{"jane doe", true},
		{"  Jane   Doe ", true},
		{"JOHN SMITH", true},
		{"Jane", false},
		{"Jane Doe Jr", false},
		{"Janet Doe", false},
	}
	for _, tt := range tests {
		if got := containsName(existing, tt.name); got != tt.want {
			t.Errorf("containsName(%q) = %v, want %v", tt.name, got, tt.want)
		}
	}

	if containsName(nil, "Jane Doe") {
		t.Error("containsName with no existing names should be false")
	}
}

func TestDedupeApplies(t *testing.T) {
	tests := []struct {
		campaign string
		want     bool
	}{
		{"duck", true},
		{"factoryfarmwatch", true},
		{"testimony", true},
		{"", false},
		{"test", false},
		{"test:duck", false},
	}
	for _, tt := range tests {
		if got := dedupeApplies(tt.campaign); got != tt.want {
			t.Errorf("dedupeApplies(%q) = %v, want %v", tt.campaign, got, tt.want)
		}
	}
}

func msg(campaign, email, name string) Message {
	return Message{
		Campaign: sql.NullString{String: campaign, Valid: campaign != ""},
		Email:    email,
		Name:     name,
	}
}

// These cases never reach the database, so the tracker runs without one.
func TestDuplicateTrackerWithinBatch(t *testing.T) {
	tracker := NewDuplicateTracker(nil)
	tracker.MarkSent(msg("duck", "jane@x.com", "Jane Doe"))

	dup, err := tracker.IsDuplicate(msg("duck", "JANE@x.com", " jane  DOE "))
	if err != nil || !dup {
		t.Errorf("repeat within batch: got (%v, %v), want (true, nil)", dup, err)
	}

	tracker.MarkSent(msg("test:duck", "t@x.com", "Tess"))
	dup, err = tracker.IsDuplicate(msg("test:duck", "t@x.com", "Tess"))
	if err != nil || dup {
		t.Errorf("test campaign: got (%v, %v), want (false, nil)", dup, err)
	}
}
