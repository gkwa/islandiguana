package internal

import (
	"testing"
)

func TestMutateEmpty(t *testing.T) {
	fm := ""
	expr := ".tags = [\"breadflour\"]"
	newFM, err := Mutate(fm, expr)
	if err != nil {
		t.Fatalf("Mutate failed: %v", err)
	}
	// yqlib returns indented block style by default
	expected := "tags:\n  - breadflour"
	if newFM != expected {
		t.Errorf("expected %q, got %q", expected, newFM)
	}
}

func TestShouldSkipUpdate(t *testing.T) {
	tests := []struct {
		name      string
		currentFM string
		newFM     string
		want      bool
	}{
		{"identical content", "tags:\n  - a", "tags:\n  - a", true},
		{"both empty", "", "", true},
		{"empty becomes empty mapping", "", "{}", true},
		{"empty becomes empty mapping with whitespace", "", "  {}\n", true},
		{"content changed", "tags:\n  - a", "tags:\n  - a\n  - b", false},
		{"empty becomes real frontmatter", "", "tags:\n  - a", false},
		{"existing frontmatter normalized to empty", "tags:\n  - a", "{}", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ShouldSkipUpdate(tt.currentFM, tt.newFM)
			if got != tt.want {
				t.Errorf("ShouldSkipUpdate(%q, %q) = %v, want %v", tt.currentFM, tt.newFM, got, tt.want)
			}
		})
	}
}

func TestMutateAppendTagIdempotent(t *testing.T) {
	// The append-tag idiom should be a no-op on a file that already has the tag.
	expr := `.tags = ((.tags // []) + ["breadflour"] | unique)`
	fm := "tags:\n  - breadflour"

	newFM, err := Mutate(fm, expr)
	if err != nil {
		t.Fatalf("Mutate failed: %v", err)
	}
	if !ShouldSkipUpdate(fm, newFM) {
		t.Errorf("expected idempotent append to be skippable; got newFM=%q (current=%q)", newFM, fm)
	}
}

func TestEvaluateEmpty(t *testing.T) {
	eval := NewEvaluator()
	
	// Test if .author == null matches empty frontmatter
	matched, err := eval.Evaluate("", ".author == null")
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if !matched {
		t.Error("expected .author == null to match empty frontmatter")
	}

	// Test if true matches empty frontmatter
	matched, err = eval.Evaluate("", "true")
	if err != nil {
		t.Fatalf("Evaluate failed: %v", err)
	}
	if !matched {
		t.Error("expected 'true' to match empty frontmatter")
	}
}
