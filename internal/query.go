package internal

import (
	"strings"

	"github.com/mikefarah/yq/v4/pkg/yqlib"
	logging "gopkg.in/op/go-logging.v1"
)

func init() {
	logging.SetLevel(logging.ERROR, "")
}

// Evaluator evaluates a yq expression against YAML front matter.
type Evaluator interface {
	Evaluate(yamlContent, expression string) (bool, error)
}

type yqEvaluator struct{}

// NewEvaluator returns an Evaluator backed by the yq library.
func NewEvaluator() Evaluator {
	return yqEvaluator{}
}

// Evaluate runs a yq expression against yamlContent and returns true if any
// result node is the boolean value true. Empty input is treated as an empty
// mapping so selectors like `.author == null` match files with no frontmatter.
func (yqEvaluator) Evaluate(yamlContent, expression string) (bool, error) {
	if yamlContent == "" {
		yamlContent = "{}"
	}
	prefs := yqlib.NewDefaultYamlPreferences()
	prefs.UnwrapScalar = true

	evaluator := yqlib.NewStringEvaluator()
	result, err := evaluator.EvaluateAll(
		expression,
		yamlContent,
		yqlib.NewYamlEncoder(prefs),
		yqlib.NewYamlDecoder(yqlib.NewDefaultYamlPreferences()),
	)
	if err != nil {
		return false, err
	}

	for _, line := range strings.Split(strings.TrimSpace(result), "\n") {
		if strings.TrimSpace(line) == "true" {
			return true, nil
		}
	}
	return false, nil
}
