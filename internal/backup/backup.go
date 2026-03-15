package backup

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// Create copies all files into .revar-backup/<timestamp>/, preserving relative path structure.
// Returns the backup directory path.
func Create(files []string, rootDir string) (string, error) {
	timestamp := time.Now().Format("20060102-150405")
	backupDir := filepath.Join(rootDir, ".revar-backup", timestamp)

	if err := os.MkdirAll(backupDir, 0755); err != nil {
		return "", fmt.Errorf("creating backup directory: %w", err)
	}

	for _, src := range files {
		rel, err := filepath.Rel(rootDir, src)
		if err != nil {
			rel = filepath.Base(src)
		}
		dst := filepath.Join(backupDir, rel)

		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return "", fmt.Errorf("creating backup subdir for %s: %w", src, err)
		}

		if err := copyFile(src, dst); err != nil {
			return "", fmt.Errorf("backing up %s: %w", src, err)
		}
	}

	return backupDir, nil
}

// Restore copies files back from backupDir into their original paths, using rootDir as the base.
func Restore(backupDir string, rootDir string) error {
	return filepath.Walk(backupDir, func(path string, fi os.FileInfo, err error) error {
		if err != nil || fi.IsDir() {
			return err
		}

		rel, err := filepath.Rel(backupDir, path)
		if err != nil {
			return err
		}

		dst := filepath.Join(rootDir, rel)
		if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
			return err
		}
		return copyFile(path, dst)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	info, err := in.Stat()
	if err != nil {
		return err
	}

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, info.Mode())
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
