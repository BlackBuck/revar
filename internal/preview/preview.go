package preview

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/fatih/color"
	"github.com/sergi/go-diff/diffmatchpatch"

	"github.com/BlackBuck/revar/internal/matcher"
)

var (
	fileHeader  = color.New(color.FgCyan, color.Bold)
	lineNum     = color.New(color.FgYellow)
	matchHlight = color.New(color.FgRed, color.Bold)
	added       = color.New(color.FgGreen)
	removed     = color.New(color.FgRed)
)

// ShowMatches prints all matches grouped by file.
func ShowMatches(matchMap map[string][]matcher.Match, re *regexp.Regexp, newName string) {
	for file, matches := range matchMap {
		fileHeader.Printf("\n%s\n", file)
		for _, m := range matches {
			highlighted := re.ReplaceAllStringFunc(m.LineText, func(s string) string {
				return matchHlight.Sprint(s)
			})
			lineNum.Printf("  %d: ", m.Line)
			fmt.Println(highlighted)
		}
	}
}

// ShowDiff prints a unified diff for a single file.
func ShowDiff(filename, original, modified string) {
	dmp := diffmatchpatch.New()
	diffs := dmp.DiffMain(original, modified, false)
	dmp.DiffCleanupSemantic(diffs)

	origLines := strings.Split(original, "\n")
	modLines := strings.Split(modified, "\n")

	fileHeader.Printf("\n--- %s\n", filename)
	fileHeader.Printf("+++ %s\n", filename)

	// Simple line-by-line diff output
	_ = diffs
	maxLen := len(origLines)
	if len(modLines) > maxLen {
		maxLen = len(modLines)
	}

	for i := 0; i < maxLen; i++ {
		orig := ""
		mod := ""
		if i < len(origLines) {
			orig = origLines[i]
		}
		if i < len(modLines) {
			mod = modLines[i]
		}
		if orig != mod {
			removed.Printf("-%s\n", orig)
			added.Printf("+%s\n", mod)
		}
	}
}

// SummaryLine prints the "Found N matches in M files" summary.
func SummaryLine(matchMap map[string][]matcher.Match) (totalMatches, totalFiles int) {
	for _, m := range matchMap {
		totalMatches += len(m)
		totalFiles++
	}
	return
}

// PrintFileSummary prints per-file match counts.
func PrintFileSummary(matchMap map[string][]matcher.Match) {
	for file, matches := range matchMap {
		fileHeader.Printf("  %s", file)
		fmt.Printf(": %d match", len(matches))
		if len(matches) != 1 {
			fmt.Print("es")
		}
		fmt.Println()
	}
}
