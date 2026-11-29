package integration_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/kyleking/jj-diff/internal/diff"
	"github.com/kyleking/jj-diff/internal/jj"
	"github.com/kyleking/jj-diff/tests/integration"
)

const lineSelectionPath = "f.txt"

// numbered returns "c01\nc02\n..." through "cNN\n".
func numbered(count int) string {
	var buf strings.Builder
	for i := 1; i <= count; i++ {
		fmt.Fprintf(&buf, "c%02d\n", i)
	}

	return buf.String()
}

// withReplacements edits a numbered file by line number: a nil replacement deletes the line.
func withReplacements(base string, edits map[string][]string) string {
	var buf strings.Builder
	for _, line := range strings.SplitAfter(base, "\n") {
		if line == "" {
			continue
		}

		replacement, ok := edits[strings.TrimSuffix(line, "\n")]
		if !ok {
			buf.WriteString(line)

			continue
		}

		for _, text := range replacement {
			buf.WriteString(text + "\n")
		}
	}

	return buf.String()
}

// pickedLines is the index of every addition or deletion in hunk whose "+text" or "-text" is in picks.
func pickedLines(hunk diff.Hunk, picks []string) []int {
	var idxs []int

	for idx, line := range hunk.Lines {
		if line.Type != diff.LineContext && slices.Contains(picks, line.Type.String()+line.Content) {
			idxs = append(idxs, idx)
		}
	}

	return idxs
}

// movedContent is the file base becomes when exactly the picked lines of hunk move: a picked addition
// arrives, a picked deletion goes, and every other line stays as the destination had it.
func movedContent(base string, hunk diff.Hunk, picked []int) string {
	baseLines := strings.SplitAfter(base, "\n")

	// The old side before the hunk is untouched. A pure insertion's OldStart names the line it
	// follows, so it keeps that line too.
	keepBefore := hunk.OldStart - 1
	if hunk.OldLines == 0 {
		keepBefore = hunk.OldStart
	}

	var want strings.Builder
	for _, line := range baseLines[:max(keepBefore, 0)] {
		want.WriteString(line)
	}

	for idx, line := range hunk.Lines {
		isPicked := slices.Contains(picked, idx)

		if line.Type == diff.LineContext || line.Type == diff.LineAddition == isPicked {
			want.WriteString(line.Content + "\n")
		}
	}

	for _, line := range baseLines[min(keepBefore+hunk.OldLines, len(baseLines)):] {
		want.WriteString(line)
	}

	return want.String()
}

type lineSelectionCase struct {
	name   string
	base   string
	edited string
	picks  []string
	delete bool
}

// A line-level move must apply for every shape of subset, because git apply anchors a hunk to the
// start or end of the file from its header and its trailing context.
func TestMoveChanges_LineSelectionAppliesForEverySubsetShape(t *testing.T) {
	t.Parallel()

	base := numbered(12)

	tests := []lineSelectionCase{
		{
			name:   "subset of added lines",
			base:   base,
			edited: withReplacements(base, map[string][]string{"c06": {"c06", "A1", "A2", "A3"}}),
			picks:  []string{"+A2"},
		},
		{
			name:   "subset of deleted lines",
			base:   base,
			edited: withReplacements(base, map[string][]string{"c05": nil, "c06": nil, "c07": nil}),
			picks:  []string{"-c06"},
		},
		{
			name: "mixed added and deleted lines across two change groups",
			base: base,
			edited: withReplacements(base, map[string][]string{
				"c05": {"A1", "A2"},
				"c06": nil,
				"c09": nil,
			}),
			picks: []string{"-c05", "+A2", "-c09"},
		},
		{
			name:   "first line of the hunk is the picked deletion",
			base:   base,
			edited: withReplacements(base, map[string][]string{"c01": {"A1"}}),
			picks:  []string{"-c01"},
		},
		{
			name:   "first line of the hunk is the picked addition",
			base:   base,
			edited: withReplacements(base, map[string][]string{"c01": {"A1"}}),
			picks:  []string{"+A1"},
		},
		{
			name:   "no trailing context, first of two added lines",
			base:   base,
			edited: base + "A1\nA2\n",
			picks:  []string{"+A1"},
		},
		{
			name:   "no trailing context, last added line",
			base:   base,
			edited: base + "A1\nA2\n",
			picks:  []string{"+A2"},
		},
		{
			name:   "no trailing context, last of two deleted lines",
			base:   base,
			edited: withReplacements(base, map[string][]string{"c11": nil, "c12": nil}),
			picks:  []string{"-c12"},
		},
		{
			name: "two picks far apart in one long hunk",
			base: numbered(40),
			edited: withReplacements(numbered(40), map[string][]string{
				"c05": nil, "c10": nil, "c15": nil, "c20": nil, "c25": nil,
			}),
			picks: []string{"-c05", "-c25"},
		},
		{
			name:   "new file keeps only the picked lines",
			base:   "",
			edited: "n1\nn2\nn3\nn4\n",
			picks:  []string{"+n2", "+n3"},
		},
		{
			name:   "deleted file with one picked line is an edit, not a deletion",
			base:   "d1\nd2\nd3\nd4\n",
			delete: true,
			picks:  []string{"-d2"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			moveLines(t, &tt)
		})
	}
}

func moveLines(t *testing.T, tt *lineSelectionCase) {
	t.Helper()

	repo := integration.NewTestRepo(t)

	repo.WriteFile("anchor.txt", "anchor\n")
	if tt.base != "" {
		repo.WriteFile(lineSelectionPath, tt.base)
	}

	repo.Commit("base")

	if tt.delete {
		if err := os.Remove(filepath.Join(repo.Dir, lineSelectionPath)); err != nil {
			t.Fatalf("removing the file: %v", err)
		}
	} else {
		repo.WriteFile(lineSelectionPath, tt.edited)
	}

	changes := diff.Parse(repo.GetDiff("@"))
	hunk := changes[0].Hunks[0]
	picked := pickedLines(hunk, tt.picks)
	pick := integration.Pick{Lines: map[string]map[int][]int{lineSelectionPath: {0: picked}}}
	patch := diff.GeneratePatch(changes, pick)

	if _, err := writer(t, repo).MoveChanges(patch, "@", "@-", jj.MoveOptions{}); err != nil {
		t.Fatalf("MoveChanges failed: %v\npatch:\n%s", err, patch)
	}

	want := movedContent(tt.base, hunk, picked)
	if got := repo.Show("@-", lineSelectionPath); got != want {
		t.Errorf("destination content mismatch\n got: %q\nwant: %q\npatch:\n%s", got, want, patch)
	}

	if !tt.delete {
		repo.AssertFileContent(lineSelectionPath, tt.edited)
	}
}
