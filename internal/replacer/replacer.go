package replacer

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// Result holds the outcome of replacing in a single file.
type Result struct {
	File         string
	Replacements int
}

// ReplaceInFile applies the regex substitution to a single file atomically.
// Returns the number of replacements made.
func ReplaceInFile(path string, re *regexp.Regexp, newName string) (int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}

	info, err := f.Stat()
	if err != nil {
		f.Close()
		return 0, err
	}
	perm := info.Mode()

	// Read and replace line by line
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 1024*1024), 1024*1024)
	var lines []string
	count := 0
	for scanner.Scan() {
		line := scanner.Text()
		replaced := re.ReplaceAllString(line, newName)
		if replaced != line {
			count += len(re.FindAllString(line, -1))
		}
		lines = append(lines, replaced)
	}
	f.Close()
	if err := scanner.Err(); err != nil {
		return 0, err
	}

	if count == 0 {
		return 0, nil
	}

	// Write atomically: write to temp then rename
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".revar-tmp-*")
	if err != nil {
		return 0, fmt.Errorf("creating temp file: %w", err)
	}
	tmpName := tmp.Name()

	w := bufio.NewWriter(tmp)
	for i, line := range lines {
		if i > 0 {
			if _, err := w.WriteString("\n"); err != nil {
				tmp.Close()
				os.Remove(tmpName)
				return 0, err
			}
		}
		if _, err := w.WriteString(line); err != nil {
			tmp.Close()
			os.Remove(tmpName)
			return 0, err
		}
	}
	if err := w.Flush(); err != nil {
		tmp.Close()
		os.Remove(tmpName)
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpName)
		return 0, err
	}

	// Set original permissions on temp file
	if err := os.Chmod(tmpName, perm); err != nil {
		os.Remove(tmpName)
		return 0, err
	}

	// Atomic rename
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
