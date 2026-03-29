package replacer

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Result holds the outcome of replacing in a single file.
type Result struct {
	File         string
	Replacements int
}

// ReplaceInFile applies the regex substitution to a single file atomically,
// preserving the original line-ending style (LF or CRLF) and whether the
// file ends with a trailing newline.
func ReplaceInFile(path string, re *regexp.Regexp, newName string) (int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}

	info, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	perm := info.Mode()

	// Detect line-ending style and trailing newline before touching the content.
	crlf := bytes.Contains(raw, []byte("\r\n"))
	trailingNewline := len(raw) > 0 && raw[len(raw)-1] == '\n'

	// Normalise to LF for processing, then restore at the end.
	content := string(raw)
	if crlf {
		content = strings.ReplaceAll(content, "\r\n", "\n")
	}

	// Count matches before replacing.
	count := len(re.FindAllString(content, -1))
	if count == 0 {
		return 0, nil
	}

	modified := re.ReplaceAllString(content, newName)

	// Strip the trailing newline that was added during normalisation (if the
	// original file did not have one) or ensure it is present (if it did).
	// After normalisation the trailing newline state matches the original for
	// LF files; for CRLF files we also need to strip the lone \n we just wrote.
	modified = strings.TrimRight(modified, "\n")
	if trailingNewline {
		modified += "\n"
	}

	// Restore the original line-ending style.
	if crlf {
		modified = strings.ReplaceAll(modified, "\n", "\r\n")
	}

	// Write atomically: temp file → rename.
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".revar-tmp-*")
	if err != nil {
		return 0, fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()

	if _, err := tmp.WriteString(modified); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return 0, err
	}

	if err := os.Chmod(tmpName, perm); err != nil {
		os.Remove(tmpName)
		return 0, err
	}

	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
		return 0, fmt.Errorf("renaming temp file to %s: %w", path, err)
	}

	return count, nil
}

// ReplaceInFiles applies replacements to all given files.
func ReplaceInFiles(files []string, re *regexp.Regexp, newName string) ([]Result, error) {
	var results []Result
	for _, path := range files {
		n, err := ReplaceInFile(path, re, newName)
		if err != nil {
			return results, fmt.Errorf("replacing in %s: %w", path, err)
		}
		if n > 0 {
			results = append(results, Result{File: path, Replacements: n})
		}
	}
	return results, nil
}
