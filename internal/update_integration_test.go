package internal

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUpdateAddingFrontMatter(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "islandiguana-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	testFile := filepath.Join(tmpDir, "test.md")
	content := "Hello world\nThis is a test."
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	newFM := "tags:\n  - breadflour"
	if err := Update(testFile, newFM); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	newData, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatal(err)
	}

	expected := "---\ntags:\n  - breadflour\n---\nHello world\nThis is a test."
	if string(newData) != expected {
		t.Errorf("expected:\n%q\ngot:\n%q", expected, string(newData))
	}
}

func TestUpdateExistingFrontMatter(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "islandiguana-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	testFile := filepath.Join(tmpDir, "test.md")
	content := "---\nold: yaml\n---\nBody"
	if err := os.WriteFile(testFile, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}

	newFM := "new: yaml"
	if err := Update(testFile, newFM); err != nil {
		t.Fatalf("Update failed: %v", err)
	}

	newData, err := os.ReadFile(testFile)
	if err != nil {
		t.Fatal(err)
	}

	expected := "---\nnew: yaml\n---\nBody"
	if string(newData) != expected {
		t.Errorf("expected:\n%q\ngot:\n%q", expected, string(newData))
	}
}
