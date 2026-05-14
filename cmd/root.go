package cmd

import (
	"bufio"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gkwa/islandiguana/internal"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"
)

const defaultEvictAfter = 365 * 24 * time.Hour

var rootCmd = &cobra.Command{
	Use:   "islandiguana [flags] [directory] [expression]",
	Short: "Recursively query and optionally mutate Markdown files by their YAML front matter",
	Long: `Recursively searches a directory for Markdown files and selects them based
on their YAML front matter. The expression is a yq filter; a file is printed
if the filter produces any 'true' result against that file's front matter.

If --mutate is provided, matched files are updated in place using the given
yq mutation expression rather than printed. The cache is bypassed in mutation
mode to ensure files are always read fresh.

If stdin is a pipe and no directory argument is given, paths are read from
stdin only. No extension filter is applied in this mode — any file with
parseable front matter is a candidate. Use --null-input to read
null-delimited paths. The expression defaults to 'true', which matches
every file, so it can be omitted when stdin already constrains which
files to act on.

If stdin is a pipe AND a directory argument is given, paths from both
sources are merged and deduplicated before processing. This lets you combine
a ripgrep search with a full directory scan in a single invocation.

The directory argument is optional and defaults to the current directory.

--max-depth controls how many levels deep the search descends. Depth 0 is the
starting directory, depth 1 is its immediate children, and so on. The default
is -1, meaning unlimited depth, matching the behaviour of find with no
-maxdepth argument.

Configuration is read from config.yaml in the platform config directory:
  macOS: ~/Library/Application Support/islandiguana/config.yaml
  Linux: $XDG_CONFIG_HOME/islandiguana/config.yaml

Expression examples:
  .tags[] == "python"                         array contains value
  (.tags[] == "python") or (.tags[] == "go")  OR across values
  .status == "draft"                          scalar equality
  .priority > 3                               numeric comparison
  .title | test("(?i)kubernetes")             regex match
  .author == null                             missing field

Full yq expression reference: https://mikefarah.gitbook.io/yq`,
	Example: `  # search current directory for files tagged "python"
  islandiguana '.tags[] == "python"'

  # search a specific directory
  islandiguana ./notes '.tags[] == "python"'

  # delete a front matter key from matched files
  islandiguana ./notes '.filetype == "product"' --mutate 'del(.filetype)'

  # append a tag idempotently to matched files
  islandiguana ./notes 'true' --mutate '.tags = ((.tags // []) + ["python"] | unique)'

  # limit search depth to one level below the directory
  islandiguana --max-depth 1 ./notes '.tags[] == "python"'

  # output null-delimited paths for use with xargs
  islandiguana -0 ./notes '.tags[] == "python"' | xargs -0 grep -l TODO

  # skip the disk cache and read every file fresh
  islandiguana --no-cache ./notes '.author == null'

  # pipe paths from find (stdin only, no directory walk)
  find ./notes -name "*.md" | islandiguana '.tags[] == "python"'

  # pipe null-delimited paths from find
  find ./notes -print0 | islandiguana --null-input '.tags[] == "python"'

  # pipe ripgrep matches and also walk the directory (merged)
  rg -l 'pattern' ./notes --null | islandiguana ./notes 'true' --null-input --mutate '.tags = ((.tags // []) + ["python"] | unique)'`,
	Args: cobra.RangeArgs(0, 2),
	RunE: run,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.Flags().BoolP("null", "0", false, "delimit output paths with null bytes instead of newlines")
	rootCmd.Flags().Bool("null-input", false, "read null-delimited paths from stdin")
	rootCmd.Flags().Bool("no-cache", false, "disable disk cache; parse every file fresh")
	rootCmd.Flags().Int("max-depth", -1, "maximum directory depth to descend (-1 for unlimited)")
	rootCmd.Flags().Duration("evict-after", defaultEvictAfter, "remove cache entries not accessed within this duration")
	rootCmd.Flags().String("mutate", "", "yq mutation expression to apply to matched files in place")

	viper.BindPFlag("evict_after", rootCmd.Flags().Lookup("evict-after"))
}

func initConfig() {
	cfgDir, err := os.UserConfigDir()
	if err == nil {
		viper.AddConfigPath(filepath.Join(cfgDir, "islandiguana"))
	}
	viper.SetConfigName("config")
	viper.SetConfigType("yaml")
	viper.ReadInConfig()
}

func pathDepth(root, path string) int {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." {
		return 0
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}

func stdinIsPipe() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && (fi.Mode()&os.ModeCharDevice) == 0
}

func run(cmd *cobra.Command, args []string) error {
	dir := "."
	expr := "true"
	dirExplicit := false
	switch len(args) {
	case 2:
		dir = args[0]
		expr = args[1]
		dirExplicit = true
	case 1:
		expr = args[0]
	}

	null, _ := cmd.Flags().GetBool("null")
	nullInput, _ := cmd.Flags().GetBool("null-input")
	noCache, _ := cmd.Flags().GetBool("no-cache")
	maxDepth, _ := cmd.Flags().GetInt("max-depth")
	evictAfter := viper.GetDuration("evict_after")
	mutateExpr, _ := cmd.Flags().GetString("mutate")

	outDelim := "\n"
	if null {
		outDelim = "\x00"
	}

	// Bypass cache when mutating: files change on disk after write.
	var cache internal.Cache
	if noCache || mutateExpr != "" {
		cache = internal.NewNoCache()
	} else {
		var err error
		cache, err = internal.LoadCache(evictAfter)
		if err != nil {
			fmt.Fprintf(os.Stderr, "warning: could not load cache: %v\n", err)
		}
	}
	defer cache.Save()

	eval := internal.NewEvaluator()

	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}

	useStdin := stdinIsPipe()

	if useStdin && dirExplicit {
		return searchMerged(absDir, os.Stdin, expr, mutateExpr, outDelim, nullInput, maxDepth, cache, eval)
	}
	if useStdin {
		return searchStdin(os.Stdin, expr, mutateExpr, outDelim, nullInput, cache, eval)
	}
	return search(absDir, expr, mutateExpr, outDelim, maxDepth, cache, eval)
}

func splitOnNull(data []byte, atEOF bool) (advance int, token []byte, err error) {
	if atEOF && len(data) == 0 {
		return 0, nil, nil
	}
	for i, b := range data {
		if b == 0 {
			return i + 1, data[:i], nil
		}
	}
	if atEOF {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func processMatched(path, mutateExpr, outDelim string, fm string) {
	if mutateExpr == "" {
		fmt.Print(path + outDelim)
		return
	}

	newFM, err := internal.Mutate(fm, mutateExpr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s: mutate: %v\n", path, err)
		return
	}
	if internal.ShouldSkipUpdate(fm, newFM) {
		return
	}
	if err := internal.Update(path, newFM); err != nil {
		fmt.Fprintf(os.Stderr, "error: %s: write: %v\n", path, err)
	}
}

func processOnePath(path, expr, mutateExpr, outDelim string, cache internal.Cache, eval internal.Evaluator) {
	abs, err := filepath.Abs(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s: %v\n", path, err)
		return
	}

	info, err := os.Stat(abs)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s: %v\n", abs, err)
		return
	}

	fm, err := cache.GetFrontMatter(abs, info.ModTime())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s: %v\n", abs, err)
		return
	}

	matched, err := eval.Evaluate(fm, expr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %s: %v\n", abs, err)
		return
	}

	if matched {
		processMatched(abs, mutateExpr, outDelim, fm)
	}
}

func collectDirPaths(dir string, maxDepth int) ([]string, error) {
	var paths []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", path, err)
			return nil
		}
		if d.IsDir() {
			if maxDepth >= 0 && pathDepth(dir, path) > maxDepth {
				return fs.SkipDir
			}
			return nil
		}
		if filepath.Ext(path) != ".md" {
			return nil
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", path, err)
			return nil
		}
		paths = append(paths, abs)
		return nil
	})
	return paths, err
}

func collectStdinPaths(r io.Reader, nullInput bool) ([]string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	if nullInput {
		scanner.Split(splitOnNull)
	}
	var paths []string
	for scanner.Scan() {
		path := scanner.Text()
		if path == "" {
			continue
		}
		abs, err := filepath.Abs(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %s: %v\n", path, err)
			continue
		}
		paths = append(paths, abs)
	}
	return paths, scanner.Err()
}

func mergePaths(a, b []string) []string {
	seen := make(map[string]bool, len(a)+len(b))
	merged := make([]string, 0, len(a)+len(b))
	for _, p := range a {
		if !seen[p] {
			seen[p] = true
			merged = append(merged, p)
		}
	}
	for _, p := range b {
		if !seen[p] {
			seen[p] = true
			merged = append(merged, p)
		}
	}
	return merged
}

func search(dir, expr, mutateExpr, delim string, maxDepth int, cache internal.Cache, eval internal.Evaluator) error {
	paths, err := collectDirPaths(dir, maxDepth)
	if err != nil {
		return err
	}
	for _, path := range paths {
		processOnePath(path, expr, mutateExpr, delim, cache, eval)
	}
	return nil
}

func searchStdin(r io.Reader, expr, mutateExpr, outDelim string, nullInput bool, cache internal.Cache, eval internal.Evaluator) error {
	paths, err := collectStdinPaths(r, nullInput)
	if err != nil {
		return err
	}
	for _, path := range paths {
		processOnePath(path, expr, mutateExpr, outDelim, cache, eval)
	}
	return nil
}

func searchMerged(dir string, r io.Reader, expr, mutateExpr, outDelim string, nullInput bool, maxDepth int, cache internal.Cache, eval internal.Evaluator) error {
	dirPaths, err := collectDirPaths(dir, maxDepth)
	if err != nil {
		return err
	}
	stdinPaths, err := collectStdinPaths(r, nullInput)
	if err != nil {
		return err
	}
	for _, path := range mergePaths(dirPaths, stdinPaths) {
		processOnePath(path, expr, mutateExpr, outDelim, cache, eval)
	}
	return nil
}
