package model

import "testing"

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
