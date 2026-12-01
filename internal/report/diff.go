package report

import (
	"io"
	"strings"
	"unicode"

	"github.com/dogmatiq/iago/must"
	"github.com/sergi/go-diff/diffmatchpatch"
)

// WriteDiff renders a human-readable diff of two strings.
//
// The strings are first compared line by line, such that no part of the diff
// spans a line boundary. Each changed line is then compared token by token,
// where a token is a word, a run of whitespace or a single punctuation
// character.
func WriteDiff(w io.Writer, a, b string) {
	d := diffmatchpatch.New()

	a, b, lines := d.DiffLinesToChars(a, b)
	diffs := d.DiffMain(a, b, false)
	diffs = d.DiffCharsToLines(diffs, lines)

	var deleted, inserted []string

	for _, diff := range diffs {
		switch diff.Type {
		case diffmatchpatch.DiffDelete:
			deleted = append(deleted, splitLines(diff.Text)...)
		case diffmatchpatch.DiffInsert:
			inserted = append(inserted, splitLines(diff.Text)...)
		case diffmatchpatch.DiffEqual:
			writeChangedLines(w, d, deleted, inserted)
			deleted, inserted = nil, nil
			must.WriteString(w, diff.Text)
		}
	}

	writeChangedLines(w, d, deleted, inserted)
}

// writeChangedLines renders a block of consecutive changed lines.
//
// Deleted and inserted lines are paired in order and each pair is rendered as
// a single line with a token-level diff. Any remaining lines are rendered as
// wholly deleted or inserted.
func writeChangedLines(
	w io.Writer,
	d *diffmatchpatch.DiffMatchPatch,
	deleted, inserted []string,
) {
	n := min(len(deleted), len(inserted))

	for i := range n {
		writeChangedLine(w, d, deleted[i], inserted[i])
	}

	for _, line := range deleted[n:] {
		writeWholeLine(w, "[-", "-]", line)
	}

	for _, line := range inserted[n:] {
		writeWholeLine(w, "{+", "+}", line)
	}
}

// writeChangedLine renders a token-level diff of two lines.
func writeChangedLine(w io.Writer, d *diffmatchpatch.DiffMatchPatch, a, b string) {
	a, aEOL := strings.CutSuffix(a, "\n")
	b, bEOL := strings.CutSuffix(b, "\n")

	// Place each token on its own "line" so that the line-mode helpers of
	// diffmatchpatch can be used to map each distinct token to a single
	// character. The lines themselves contain no line breaks, so the
	// separators are removed again after the diff is computed.
	a, b, tokens := d.DiffLinesToChars(tokenize(a), tokenize(b))
	diffs := d.DiffMain(a, b, false)
	diffs = d.DiffCleanupSemantic(diffs)
	diffs = d.DiffCharsToLines(diffs, tokens)

	for _, diff := range diffs {
		text := strings.ReplaceAll(diff.Text, "\n", "")

		switch diff.Type {
		case diffmatchpatch.DiffDelete:
			writeMarked(w, "[-", "-]", text)
		case diffmatchpatch.DiffInsert:
			writeMarked(w, "{+", "+}", text)
		case diffmatchpatch.DiffEqual:
			must.WriteString(w, text)
		}
	}

	if aEOL || bEOL {
		must.WriteString(w, "\n")
	}
}

// writeWholeLine renders a line that was deleted or inserted in its entirety.
//
// The line's indentation is written outside of the markers so that the
// structure of the text is preserved.
func writeWholeLine(w io.Writer, open, close, line string) {
	line, eol := strings.CutSuffix(line, "\n")
	text := strings.TrimLeftFunc(line, unicode.IsSpace)

	must.WriteString(w, line[:len(line)-len(text)])
	writeMarked(w, open, close, text)

	if eol {
		must.WriteString(w, "\n")
	}
}

// writeMarked writes text surrounded by the open and close markers.
func writeMarked(w io.Writer, open, close, text string) {
	must.WriteString(w, open)
	must.WriteString(w, text)
	must.WriteString(w, close)
}

// splitLines splits s into lines, retaining the line break at the end of each
// line.
func splitLines(s string) []string {
	lines := strings.SplitAfter(s, "\n")

	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	return lines
}

// tokenize splits s into tokens and returns them as a string with each token
// on its own line.
func tokenize(s string) string {
	var (
		tokens strings.Builder
		prev   tokenClass
	)

	for i, r := range s {
		class := classify(r)

		if i > 0 && (class != prev || class == otherToken) {
			tokens.WriteByte('\n')
		}

		tokens.WriteRune(r)
		prev = class
	}

	if s != "" {
		tokens.WriteByte('\n')
	}

	return tokens.String()
}

// tokenClass is an enumeration of the kinds of tokens produced by tokenize().
type tokenClass int

const (
	// wordToken is a run of letters, digits and underscores.
	wordToken tokenClass = iota

	// spaceToken is a run of whitespace.
	spaceToken

	// otherToken is any other single character.
	otherToken
)

// classify returns the class of token that r belongs to.
func classify(r rune) tokenClass {
	switch {
	case r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r):
		return wordToken
	case unicode.IsSpace(r):
		return spaceToken
	default:
		return otherToken
	}
}
