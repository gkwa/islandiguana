package internal

import (
	"os"
	"path/filepath"
	"strings"
)

func buildUpdatedContent(content, newFrontMatter string) string {
	if extractFromContent(content) == "" {
		return "---\n" + newFrontMatter + "\n---\n" + content
	}
	rest := content[3:]
	nl := strings.Index(rest, "\n")
	rest = rest[nl+1:]
	end := strings.Index(rest, "\n---")
	body := rest[end+4:]
	return "---\n" + newFrontMatter + "\n---" + body
}

// Extract reads a Markdown file and returns its YAML front matter.
// Returns an empty string if no front matter is present.
func Extract(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return extractFromContent(string(data)), nil
}

func extractFromContent(content string) string {
	if !strings.HasPrefix(content, "---") {
		return ""
	}
	rest := content[3:]
	nl := strings.Index(rest, "\n")
	if nl == -1 {
		return ""
	}
	rest = rest[nl+1:]

	end := strings.Index(rest, "\n---")
	if end == -1 {
		return ""
	}
	return rest[:end]
}

// Update rewrites the front matter of a Markdown file atomically.
// newFrontMatter should be the raw YAML content without delimiters.
// If the file has no parseable frontmatter, a new block is prepended.
func Update(path, newFrontMatter string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	content := string(data)
	newContent := buildUpdatedContent(content, newFrontMatter)

	tmp, err := os.CreateTemp(filepath.Dir(path), ".islandiguana-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() {
		tmp.Close()
		os.Remove(tmpName)
	}()

	if _, err := tmp.WriteString(newContent); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}
