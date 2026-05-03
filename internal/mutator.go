package internal

import (
	"strings"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
)

// ShouldSkipUpdate reports whether a mutation result should be written back.
// Skips when the result is byte-identical to the input, or when the result is
// an empty mapping that would only add a meaningless `---\n{}\n---` block to
// a file that previously had no frontmatter.
func ShouldSkipUpdate(currentFM, newFM string) bool {
	if newFM == currentFM {
		return true
	}
	if currentFM == "" && strings.TrimSpace(newFM) == "{}" {
		return true
	}
	return false
}

// Mutate applies a yq mutation expression to yamlContent and returns the
// resulting YAML without a trailing newline. Empty input is treated as an
// empty mapping so mutations can construct frontmatter from nothing.
func Mutate(yamlContent, expression string) (string, error) {
	if yamlContent == "" {
		yamlContent = "{}"
	}
	prefs := yqlib.NewDefaultYamlPreferences()

	evaluator := yqlib.NewStringEvaluator()
	result, err := evaluator.EvaluateAll(
		expression,
		yamlContent,
		yqlib.NewYamlEncoder(prefs),
		yqlib.NewYamlDecoder(yqlib.NewDefaultYamlPreferences()),
	)
	if err != nil {
		return "", err
	}

	return strings.TrimRight(result, "\n"), nil
}
