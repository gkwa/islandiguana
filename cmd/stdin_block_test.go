package cmd

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// subprocEnv carries unit-separator-delimited argv to a re-executed copy of this test
// binary, which runs the real cobra command instead of the test suite. The
// bug under test is about the process-level stdin file descriptor, so it can
// only be reproduced from a genuine child process.
const subprocEnv = "ISLANDIGUANA_TEST_ARGS"

func TestMain(m *testing.M) {
	if raw, ok := os.LookupEnv(subprocEnv); ok {
		os.Args = append([]string{"islandiguana"}, strings.Split(raw, "\x1f")...)
		Execute()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// TestDirectorySearchCompletesWithSilentStdin pins the hang seen on the full
// vault walk: islandiguana chooses its input mode from stdinIsPipe, which
// reports only that fd 0 is a pipe, never that anything will arrive on it.
//
// An agent harness, a shell job, or any parent that hands down an idle pipe
// therefore pushes the command into merged mode, where collectStdinPaths
// blocks in scanner.Scan waiting for a byte or an EOF that never comes. The
// directory walk has already finished by then, so the process sits at 0% CPU
// forever and prints nothing, despite the user having named a directory
// explicitly on the command line.
func TestDirectorySearchCompletesWithSilentStdin(t *testing.T) {
	tmpDir := t.TempDir()
	note := filepath.Join(tmpDir, "a.md")
	if err := os.WriteFile(note, []byte("---\ntags: [x]\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// A pipe held open for writing but never written to and never closed.
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	args := []string{"--no-cache", tmpDir, "true"}
	cmd := exec.CommandContext(ctx, os.Args[0])
	cmd.Env = append(os.Environ(), subprocEnv+"="+strings.Join(args, "\x1f"))
	cmd.Stdin = r

	out, err := cmd.Output()

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		t.Fatalf("islandiguana blocked on an idle stdin pipe instead of searching %s; "+
			"an explicit directory argument must not be gated on stdin delivering EOF", tmpDir)
	}
	if err != nil {
		t.Fatalf("islandiguana exited with error: %v", err)
	}

	got := strings.TrimSpace(string(out))
	if got != note {
		t.Errorf("expected the directory walk to print %q, got %q", note, got)
	}
}
