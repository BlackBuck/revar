package scanner

import (
	"os"
	"path/filepath"
	"strings"

	gitignore "github.com/sabhiram/go-gitignore"
)

// excludedExtensions are always skipped.
var excludedExtensions = map[string]bool{
	".pyc": true, ".pyo": true,
	".o": true, ".so": true, ".a": true, ".dll": true, ".exe": true,
	".class": true, ".jar": true,
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true,
	".bmp": true, ".ico": true, ".svg": true, ".webp": true,
	".mp3": true, ".mp4": true, ".wav": true, ".ogg": true,
	".zip": true, ".tar": true, ".gz": true, ".bz2": true, ".7z": true, ".rar": true,
	".pdf": true, ".doc": true, ".docx": true, ".xls": true, ".xlsx": true,
}

// excludedFilenames are always skipped.
var excludedFilenames = map[string]bool{
	"package-lock.json": true,
	"yarn.lock":         true,
	"Cargo.lock":        true,
	"go.sum":            true,
	"Pipfile.lock":      true,
	"composer.lock":     true,
}

// Options configures the scanner.
type Options struct {
	Path             string
	Globs            []string // inclusion globs
	Excludes         []string // exclusion globs
	IncludeUntracked bool
	StagedOnly       bool
}

// isBinary detects binary files by scanning for null bytes in the first 512 bytes.
func isBinary(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()

	buf := make([]byte, 512)
	n, _ := f.Read(buf)
	for i := 0; i < n; i++ {
		if buf[i] == 0 {
			return true
		}
	}
	return false
}

// matchesAny returns true if name matches any of the provided glob patterns.
func matchesAny(name string, patterns []string) bool {
	for _, pattern := range patterns {
		matched, err := filepath.Match(pattern, filepath.Base(name))
		if err == nil && matched {
			return true
		}
		// Also try matching the full path
		matched, err = filepath.Match(pattern, name)
		if err == nil && matched {
			return true
		}
	}
	return false
}

// Scan returns the list of text files to process.
func Scan(opts Options) ([]string, error) {
	root := opts.Path
	if root == "" {
		root = "."
	}

	// Resolve to absolute path
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}

	// Load .gitignore if present
	var gi *gitignore.GitIgnore
	giPath := filepath.Join(absRoot, ".gitignore")
	if _, err := os.Stat(giPath); err == nil {
		gi, _ = gitignore.CompileIgnoreFile(giPath)
	}

	var files []string

	info, err := os.Stat(absRoot)
	if err != nil {
		return nil, err
	}

	// Single file shortcut
	if !info.IsDir() {
		if !isBinary(absRoot) {
			files = append(files, absRoot)
		}
		return files, nil
	}

	err = filepath.Walk(absRoot, func(path string, fi os.FileInfo, err error) error {
		if err != nil {
			return nil // skip inaccessible paths silently
		}

		// Skip hidden directories (like .git)
		if fi.IsDir() {
			base := filepath.Base(path)
			if strings.HasPrefix(base, ".") && path != absRoot {
				return filepath.SkipDir
			}
			return nil
		}

		base := filepath.Base(path)
		ext := strings.ToLower(filepath.Ext(path))

		// Skip excluded extensions
		if excludedExtensions[ext] {
			return nil
		}

		// Skip minified files
		if strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".min.css") {
			return nil
		}

		// Skip excluded filenames
		if excludedFilenames[base] {
			return nil
		}

		// Relative path for gitignore matching
		rel, _ := filepath.Rel(absRoot, path)

		// Apply gitignore
		if gi != nil && gi.MatchesPath(rel) {
			return nil
		}

		// Apply user exclusion patterns
		if matchesAny(rel, opts.Excludes) {
			return nil
		}

		// Apply inclusion glob patterns (if any specified)
		if len(opts.Globs) > 0 && !matchesAny(base, opts.Globs) {
			return nil
		}

		// Skip binaries
		if isBinary(path) {
			return nil
		}

		files = append(files, path)
		return nil
	})

	return files, err
}
