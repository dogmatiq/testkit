package report_test

import (
	"strings"
	"testing"

	. "github.com/dogmatiq/testkit/internal/report"
	"github.com/dogmatiq/testkit/internal/x/xtesting"
)

func TestWriteDiff(t *testing.T) {
	cases := []struct {
		Name string
		A, B string
		Want string
	}{
		{
			"it produces a word-diff of the input",
			"foo bar baz",
			"foo qux baz",
			"foo [-bar-]{+qux+} baz",
		},
		{
			"it does not interleave the characters of identifiers",
			`OperatorId: "SKP78TRKQN4K15KB53H3V07P1W"`,
			`OperatorId: "KYYQ8N18GS24H7AT183ZY3YT6M"`,
			`OperatorId: "[-SKP78TRKQN4K15KB53H3V07P1W-]{+KYYQ8N18GS24H7AT183ZY3YT6M+}"`,
		},
		{
			"it diffs whole words",
			`"Monthly subscription for March 2026"`,
			`"Monthly subscription for April 2026"`,
			`"Monthly subscription for [-March-]{+April+} 2026"`,
		},
		{
			"it diffs whole numbers",
			`Amount: 4900`,
			`Amount: 4950`,
			`Amount: [-4900-]{+4950+}`,
		},
		{
			"it treats punctuation as separate tokens",
			`"<different>"`,
			`"<content>"`,
			`"<[-different-]{+content+}>"`,
		},
		{
			"it merges small equalities into the surrounding changes",
			`"0193c6a2-7e41-7c3b-8f2a-5b1d9e0c4a77"`,
			`"0193c6a2-7e41-7c3b-9d10-aa62f3b18e05"`,
			`"0193c6a2-7e41-7c3b-[-8f2a-5b1d9e0c4a77-]{+9d10-aa62f3b18e05+}"`,
		},
		{
			"it does not mark unchanged lines",
			"{\n    A: 1\n    B: 2\n    C: 3\n}",
			"{\n    A: 1\n    B: 20\n    C: 3\n}",
			"{\n    A: 1\n    B: [-2-]{+20+}\n    C: 3\n}",
		},
		{
			"it diffs each pair of changed lines separately",
			"{\n    A: 1\n    B: 2\n}",
			"{\n    A: 10\n    B: 20\n}",
			"{\n    A: [-1-]{+10+}\n    B: [-2-]{+20+}\n}",
		},
		{
			"it marks deleted lines as a whole, excluding indentation",
			"[\n    1\n    2\n    3\n]",
			"[\n    1\n    3\n]",
			"[\n    1\n    [-2-]\n    3\n]",
		},
		{
			"it marks inserted lines as a whole, excluding indentation",
			"[\n    1\n    3\n]",
			"[\n    1\n    2\n    3\n]",
			"[\n    1\n    {+2+}\n    3\n]",
		},
		{
			"it marks excess changed lines as a whole",
			"[\n    1\n    2\n]",
			"[\n    10\n    20\n    30\n]",
			"[\n    [-1-]{+10+}\n    [-2-]{+20+}\n    {+30+}\n]",
		},
	}

	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			var w strings.Builder

			WriteDiff(&w, c.A, c.B)

			xtesting.Expect(
				t,
				"unexpected diff",
				w.String(),
				c.Want,
			)
		})
	}
}
