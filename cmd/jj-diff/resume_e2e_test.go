package main_test

import (
	"strings"
	"syscall"
	"testing"
)

// TestResume_RedrawsAfterAnExternalStopAndContinue pins the terminal being reset while the program is
// stopped, as a shell does when something else pauses it and types fg.
func TestResume_RedrawsAfterAnExternalStopAndContinue(t *testing.T) {
	t.Parallel()

	env := isolated(t)
	dir := changedRepo(t, env, 5)
	sz := size{100, 24}

	sc := open(t, sz, dir, env)
	sc.awaitFrame("the file list", func(f []string) bool {
		return strings.Contains(strings.Join(f, "\n"), "file01.go")
	})

	if err := sc.cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}

	sc.resize(sz, "")

	if err := sc.cmd.Process.Signal(syscall.SIGCONT); err != nil {
		t.Fatal(err)
	}

	sc.awaitFrame("the page redrawn after the continue", func(f []string) bool {
		return strings.Contains(strings.Join(f, "\n"), "file01.go")
	})

	sc.quit()
}
