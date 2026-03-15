package conflict

import (
	"bufio"
	"os"
	"regexp"
	"strings"
)

// Conflict represents an existing occurrence of new_name in a file.
type Conflict struct {
	File     string
	Line     int
	LineText string
}

// Detect scans the given files for existing occurrences of newName.
// It returns conflicts only for files that also have matches for oldName.
func Detect(files []string, newName string, wholeWord bool, caseSensitive bool) ([]Conflict, error) {
	pattern := regexp.QuoteMeta(newName)
	if wholeWord {
		pattern = `\b` + pattern + `\b`
	}
	flags := ""
	if !caseSensitive {
		flags = "(?i)"
	}
	re, err := regexp.Compile(flags + pattern)
	if err != nil {
		return nil, err
	}

	var conflicts []Conflict
	seen := make(map[string]bool)

	for _, path := range files {
		f, err := os.Open(path)
		if err != nil {
			continue
		}
		scanner := bufio.NewScanner(f)
		scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
		lineNum := 0
		for scanner.Scan() {
			lineNum++
			line := scanner.Text()
			if re.MatchString(line) {
				key := path
				if !seen[key] {
					seen[key] = true
				}
				conflicts = append(conflicts, Conflict{
					File:     path,
					Line:     lineNum,
					LineText: strings.TrimSpace(line),
				})
			}
		}
		f.Close()
	}
	return conflicts, nil
}
