package tokenizer

// Region represents a range within a line [Start, End) (byte offsets) to exclude.
type Region struct {
	Start int
	End   int
}

// LineRegions returns the string/comment regions on a single line.
// It does very basic heuristic tokenization suitable for most C-family and scripting languages.
func LineRegions(line string, inBlockComment bool, language Language) (regions []Region, stillInBlock bool) {
	in := inBlockComment
	i := 0
	n := len(line)
	blockStart := -1
	if in {
		blockStart = 0
	}

	for i < n {
		// Already inside a block comment
		if in {
			end := language.BlockCommentEnd
			if idx := indexOf(line, end, i); idx >= 0 {
				regions = append(regions, Region{Start: blockStart, End: idx + len(end)})
				in = false
				blockStart = -1
				i = idx + len(end)
			} else {
				// Entire rest of line is in block comment
				regions = append(regions, Region{Start: blockStart, End: n})
				return regions, true
			}
			continue
		}

		// Check for block comment start
		if language.BlockCommentStart != "" && startsWith(line, language.BlockCommentStart, i) {
			in = true
			blockStart = i
			i += len(language.BlockCommentStart)
			continue
		}

		// Check for line comments
		commentMatched := false
		for _, lc := range language.LineComments {
			if startsWith(line, lc, i) {
				regions = append(regions, Region{Start: i, End: n})
				return regions, false
			}
			_ = commentMatched
		}

		// Check for string literals
		for _, delim := range language.StringDelimiters {
			if startsWith(line, delim, i) {
				// Triple quotes (e.g. """)
				if len(delim) == 1 {
					end := findClosingQuote(line, delim[0], i+1)
					if end >= 0 {
						regions = append(regions, Region{Start: i, End: end + 1})
						i = end + 1
					} else {
						// Unterminated string — cover to end of line
						regions = append(regions, Region{Start: i, End: n})
						return regions, false
					}
					goto next
				}
			}
		}
		i++
	next:
	}
	return regions, in
}

// InRegion returns true if the given column falls inside any of the provided regions.
func InRegion(col int, regions []Region) bool {
	for _, r := range regions {
		if col >= r.Start && col < r.End {
			return true
		}
	}
	return false
}

// Language defines comment and string syntax for a language.
type Language struct {
	LineComments      []string
	BlockCommentStart string
	BlockCommentEnd   string
	StringDelimiters  []string
}

// Generic is a sensible default covering most C-family languages and Python.
var Generic = Language{
	LineComments:      []string{"//", "#", "--"},
	BlockCommentStart: "/*",
	BlockCommentEnd:   "*/",
	StringDelimiters:  []string{`"`, `'`, "`"},
}

func startsWith(s, prefix string, from int) bool {
	if from+len(prefix) > len(s) {
		return false
	}
	return s[from:from+len(prefix)] == prefix
}

func indexOf(s, sub string, from int) int {
	idx := len(s)
	for i := from; i <= len(s)-len(sub); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	_ = idx
	return -1
}

// findClosingQuote finds the next unescaped occurrence of `quote` starting at position `from`.
func findClosingQuote(s string, quote byte, from int) int {
	for i := from; i < len(s); i++ {
		if s[i] == '\\' {
			i++ // skip escaped character
			continue
		}
		if s[i] == quote {
			return i
		}
	}
	return -1
}
