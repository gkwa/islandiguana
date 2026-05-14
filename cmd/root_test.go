package cmd

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gkwa/islandiguana/internal"
)

func TestMergePaths(t *testing.T) {
	tests := []struct {
		name string
		a    []string
		b    []string
		want []string
	}{
		{
			name: "no overlap",
			a:    []string{"/a.md", "/b.md"},
			b:    []string{"/c.md"},
			want: []string{"/a.md", "/b.md", "/c.md"},
		},
		{
			name: "full overlap",
			a:    []string{"/a.md", "/b.md"},
			b:    []string{"/a.md", "/b.md"},
			want: []string{"/a.md", "/b.md"},
		},
		{
			name: "partial overlap",
			a:    []string{"/a.md", "/b.md"},
			b:    []string{"/b.md", "/c.md"},
			want: []string{"/a.md", "/b.md", "/c.md"},
		},
		{
			name: "empty a",
			a:    nil,
			b:    []string{"/a.md"},
			want: []string{"/a.md"},
		},
		{
			name: "empty b",
			a:    []string{"/a.md"},
			b:    nil,
			want: []string{"/a.md"},
		},
		{
			name: "both empty",
			a:    nil,
			b:    nil,
			want: []string{},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mergePaths(tt.a, tt.b)
			if len(got) != len(tt.want) {
				t.Fatalf("mergePaths() len = %d, want %d; got %v", len(got), len(tt.want), got)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Errorf("mergePaths()[%d] = %q, want %q", i, got[i], tt.want[i])
				}
			}
		})
	}
}

func TestCollectDirPaths(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "islandiguana-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// tmpDir/a.md
	// tmpDir/b.txt   (excluded: not .md)
	// tmpDir/sub/c.md
	// tmpDir/sub/deep/d.md
	files := []string{
		"a.md",
		"b.txt",
		filepath.Join("sub", "c.md"),
		filepath.Join("sub", "deep", "d.md"),
	}
	for _, f := range files {
		p := filepath.Join(tmpDir, f)
		if err := os.MkdirAll(filepath.Dir(p), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("---\ntags: []\n---\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("unlimited depth collects all md files", func(t *testing.T) {
		paths, err := collectDirPaths(tmpDir, -1)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != 3 {
			t.Errorf("expected 3 paths, got %d: %v", len(paths), paths)
		}
	})

	t.Run("max depth 0 collects only root md files", func(t *testing.T) {
		paths, err := collectDirPaths(tmpDir, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != 1 {
			t.Errorf("expected 1 path, got %d: %v", len(paths), paths)
		}
	})

	t.Run("max depth 1 collects root and one level deep", func(t *testing.T) {
		paths, err := collectDirPaths(tmpDir, 1)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != 2 {
			t.Errorf("expected 2 paths, got %d: %v", len(paths), paths)
		}
	})

	t.Run("returns absolute paths", func(t *testing.T) {
		paths, err := collectDirPaths(tmpDir, -1)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			if !filepath.IsAbs(p) {
				t.Errorf("expected absolute path, got %q", p)
			}
		}
	})

	t.Run("excludes non-md files", func(t *testing.T) {
		paths, err := collectDirPaths(tmpDir, -1)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			if filepath.Ext(p) != ".md" {
				t.Errorf("expected only .md files, got %q", p)
			}
		}
	})
}

func TestCollectStdinPaths(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "islandiguana-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	fileA := filepath.Join(tmpDir, "a.md")
	fileB := filepath.Join(tmpDir, "b.md")
	for _, f := range []string{fileA, fileB} {
		if err := os.WriteFile(f, []byte(""), 0644); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("newline delimited", func(t *testing.T) {
		input := fileA + "\n" + fileB + "\n"
		paths, err := collectStdinPaths(strings.NewReader(input), false)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != 2 {
			t.Fatalf("expected 2 paths, got %d: %v", len(paths), paths)
		}
		if paths[0] != fileA || paths[1] != fileB {
			t.Errorf("expected [%q, %q], got %v", fileA, fileB, paths)
		}
	})

	t.Run("null delimited", func(t *testing.T) {
		input := fileA + "\x00" + fileB + "\x00"
		paths, err := collectStdinPaths(strings.NewReader(input), true)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != 2 {
			t.Fatalf("expected 2 paths, got %d: %v", len(paths), paths)
		}
		if paths[0] != fileA || paths[1] != fileB {
			t.Errorf("expected [%q, %q], got %v", fileA, fileB, paths)
		}
	})

	t.Run("empty lines skipped", func(t *testing.T) {
		input := fileA + "\n\n" + fileB + "\n"
		paths, err := collectStdinPaths(strings.NewReader(input), false)
		if err != nil {
			t.Fatal(err)
		}
		if len(paths) != 2 {
			t.Fatalf("expected 2 paths, got %d: %v", len(paths), paths)
		}
	})

	t.Run("returns absolute paths", func(t *testing.T) {
		input := fileA + "\n"
		paths, err := collectStdinPaths(strings.NewReader(input), false)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			if !filepath.IsAbs(p) {
				t.Errorf("expected absolute path, got %q", p)
			}
		}
	})
}

// captureStdout redirects os.Stdout for the duration of fn and returns what was written.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	old := os.Stdout
	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old
	var buf bytes.Buffer
	io.Copy(&buf, r)
	return buf.String()
}

func TestDefaultExpressionMatchesAll(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "islandiguana-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	files := []string{"a.md", "b.md", "c.md"}
	for _, name := range files {
		p := filepath.Join(tmpDir, name)
		if err := os.WriteFile(p, []byte("---\ntags: []\n---\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	cache := internal.NewNoCache()
	eval := internal.NewEvaluator()

	out := captureStdout(t, func() {
		if err := search(tmpDir, "true", "", "\n", -1, cache, eval); err != nil {
			t.Fatal(err)
		}
	})

	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != len(files) {
		t.Fatalf("expected %d matches with default expr, got %d: %v", len(files), len(lines), lines)
	}
}

func TestSearchMergedDeduplication(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "islandiguana-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	// shared.md appears in both the directory walk and stdin.
	// stdin.md appears only in stdin.
	shared := filepath.Join(tmpDir, "shared.md")
	stdinOnly := filepath.Join(tmpDir, "stdin.md")
	for _, f := range []string{shared, stdinOnly} {
		if err := os.WriteFile(f, []byte("---\ntags: []\n---\n"), 0644); err != nil {
			t.Fatal(err)
		}
	}

	stdinInput := strings.NewReader(shared + "\n" + stdinOnly + "\n")
	cache := internal.NewNoCache()
	eval := internal.NewEvaluator()

	out := captureStdout(t, func() {
		if err := searchMerged(tmpDir, stdinInput, "true", "", "\n", false, -1, cache, eval); err != nil {
			t.Fatal(err)
		}
	})

	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 output lines (shared + stdin-only), got %d:\n%s", len(lines), out)
	}

	counts := make(map[string]int)
	for _, l := range lines {
		counts[l]++
	}
	if counts[shared] != 1 {
		t.Errorf("shared.md appeared %d times, want 1", counts[shared])
	}
	if counts[stdinOnly] != 1 {
		t.Errorf("stdin.md appeared %d times, want 1", counts[stdinOnly])
	}
}
