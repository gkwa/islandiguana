package internal

import (
	"strings"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
)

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
