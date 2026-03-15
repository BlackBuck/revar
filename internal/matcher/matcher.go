package matcher

import (
	"bufio"
	"os"
	"regexp"

	"github.com/BlackBuck/revar/internal/tokenizer"
)

// Match represents a single occurrence of a pattern in a file.
type Match struct {
	File     string
	Line     int    // 1-indexed
	Col      int    // 0-indexed byte offset on the line
	LineText string // full original line text
}

// Options controls matching behaviour.
type Options struct {
	WholeWord       bool
	CaseSensitive   bool
	UseRegex        bool
	ExcludeStrings  bool
	ExcludeComments bool
}

// BuildRegex compiles the search pattern.
func BuildRegex(oldName string, opts Options) (*regexp.Regexp, error) {
	pattern := oldName
	if !opts.UseRegex {
		pattern = regexp.QuoteMeta(oldName)
	}
	if opts.WholeWord {
		pattern = `\b` + pattern + `\b`
	}
	flags := ""
	if !opts.CaseSensitive {
		flags = "(?i)"
	}
	return regexp.Compile(flags + pattern)
}

// FindInFile returns all matches of re inside file at path.
func FindInFile(path string, re *regexp.Regexp, opts Options) ([]Match, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var matches []Match
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	lineNum := 0
	inBlockComment := false
	lang := tokenizer.Generic

	for scanner.Scan() {
		lineNum++
		line := scanner.Text()

		var regions []tokenizer.Region
		if opts.ExcludeStrings || opts.ExcludeComments {
			regions, inBlockComment = tokenizer.LineRegions(line, inBlockComment, lang)
		}

		locs := re.FindAllStringIndex(line, -1)
		for _, loc := range locs {
			col := loc[0]
			if opts.ExcludeStrings || opts.ExcludeComments {
				if tokenizer.InRegion(col, regions) {
					continue
				}
			}
			matches = append(matches, Match{
				File:     path,
				Line:     lineNum,
				Col:      col,
				LineText: line,
			})
		}
	}
	return matches, scanner.Err()
}

// FindInFiles runs FindInFile across all paths and returns a grouped result map.
func FindInFiles(paths []string, re *regexp.Regexp, opts Options) (map[string][]Match, error) {
	result := make(map[string][]Match)
	for _, path := range paths {
		m, err := FindInFile(path, re, opts)
		if err != nil {
			return result, err
		}
		if len(m) > 0 {
			result[path] = m
		}
	}
	return result, nil
}
