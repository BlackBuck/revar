package cmd

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"github.com/BlackBuck/revar/internal/backup"
	"github.com/BlackBuck/revar/internal/conflict"
	"github.com/BlackBuck/revar/internal/history"
	"github.com/BlackBuck/revar/internal/matcher"
	"github.com/BlackBuck/revar/internal/preview"
	"github.com/BlackBuck/revar/internal/replacer"
	"github.com/BlackBuck/revar/internal/scanner"
)

const version = "0.1.0"

var (
	// File selection
	flagPath    string
	flagGlobs   []string
	flagExclude []string

	// Matching
	flagWholeWord       bool
	flagCaseSensitive   bool
	flagExcludeStrings  bool
	flagExcludeComments bool
	flagRegex           bool

	// Preview / safety
	flagDryRun   bool
	flagDiff     bool
	flagNoBackup bool
	flagForce    bool
	flagVerbose  bool
	flagQuiet    bool

	// Git
	flagIncludeUntracked bool
	flagStagedOnly       bool

	// History
	flagListHistory bool
	flagUndo        string
)

var bold = color.New(color.Bold)
var warn = color.New(color.FgYellow, color.Bold)
var success = color.New(color.FgGreen, color.Bold)
var errColor = color.New(color.FgRed, color.Bold)

// historyPath returns the path to the .revar-history.json file.
func historyPath() string {
	// Place in current working directory
	cwd, _ := os.Getwd()
	return filepath.Join(cwd, ".revar-history.json")
}

// rootDir returns the effective root for backups and history.
func rootDir() string {
	if flagPath != "" {
		abs, err := filepath.Abs(flagPath)
		if err == nil {
			info, err := os.Stat(abs)
			if err == nil && info.IsDir() {
				return abs
			}
			return filepath.Dir(abs)
		}
	}
	cwd, _ := os.Getwd()
	return cwd
}

var rootCmd = &cobra.Command{
	Use:     "revar [old_name] [new_name]",
	Short:   "Smart variable renaming across codebases",
	Version: version,
	Long: `revar safely renames variables, functions, and identifiers across
your codebase using word-boundary matching with preview, conflict
detection, automatic backup, and undo support.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		// ── History commands ───────────────────────────────────────────
		if flagListHistory {
			return runListHistory()
		}
		if cmd.Flags().Changed("undo") {
			return runUndo(flagUndo)
		}

		// ── Require exactly 2 positional args ─────────────────────────
		if len(args) != 2 {
			return fmt.Errorf("usage: revar <old_name> <new_name> [flags]\nRun 'revar --help' for usage")
		}
		oldName := args[0]
		newName := args[1]

		return runRename(oldName, newName)
	},
}

// Execute adds all child commands to the root command and sets flags appropriately.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	// File selection
	rootCmd.Flags().StringVarP(&flagPath, "path", "p", "", "Target path (file or directory, default: current dir)")
	rootCmd.Flags().StringArrayVarP(&flagGlobs, "glob", "g", nil, "Inclusion file patterns (e.g. '*.py')")
	rootCmd.Flags().StringArrayVarP(&flagExclude, "exclude", "e", nil, "Exclusion patterns (repeatable)")
	rootCmd.Flags().BoolVar(&flagIncludeUntracked, "include-untracked", false, "Include git-untracked files")
	rootCmd.Flags().BoolVar(&flagStagedOnly, "staged-only", false, "Only process staged files")

	// Matching
	rootCmd.Flags().BoolVarP(&flagWholeWord, "whole-word", "w", true, "Match whole words only")
	rootCmd.Flags().BoolVarP(&flagCaseSensitive, "case-sensitive", "c", true, "Case-sensitive matching")
	rootCmd.Flags().BoolVar(&flagExcludeStrings, "exclude-strings", false, "Skip matches inside string literals")
	rootCmd.Flags().BoolVar(&flagExcludeComments, "exclude-comments", false, "Skip matches inside comments")
	rootCmd.Flags().BoolVar(&flagRegex, "regex", false, "Treat old_name as a raw regex pattern")

	// Preview / safety
	rootCmd.Flags().BoolVarP(&flagDryRun, "dry-run", "n", false, "Preview without applying changes")
	rootCmd.Flags().BoolVarP(&flagDiff, "diff", "d", false, "Show unified diff output")
	rootCmd.Flags().BoolVar(&flagNoBackup, "no-backup", false, "Skip backup creation")
	rootCmd.Flags().BoolVar(&flagForce, "force", false, "Skip all confirmation prompts")

	// Output
	rootCmd.Flags().BoolVar(&flagVerbose, "verbose", false, "Verbose output")
	rootCmd.Flags().BoolVar(&flagQuiet, "quiet", false, "Minimal output")

	// History
	rootCmd.Flags().BoolVar(&flagListHistory, "list-history", false, "Show recent rename operations")
	rootCmd.Flags().StringVar(&flagUndo, "undo", "", "Undo operation (omit ID for last, or pass operation ID)")
	rootCmd.Flags().Lookup("undo").NoOptDefVal = "LAST" // allow --undo without value
}

// ── Rename flow ─────────────────────────────────────────────────────────────

func runRename(oldName, newName string) error {
	// 1. Build regex
	matchOpts := matcher.Options{
		WholeWord:       flagWholeWord,
		CaseSensitive:   flagCaseSensitive,
		UseRegex:        flagRegex,
		ExcludeStrings:  flagExcludeStrings,
		ExcludeComments: flagExcludeComments,
	}
	re, err := matcher.BuildRegex(oldName, matchOpts)
	if err != nil {
		return fmt.Errorf("invalid pattern: %w", err)
	}

	// 2. Discover files
	if !flagQuiet {
		fmt.Println("Scanning files...")
	}
	scanOpts := scanner.Options{
		Path:             flagPath,
		Globs:            flagGlobs,
		Excludes:         flagExclude,
		IncludeUntracked: flagIncludeUntracked,
		StagedOnly:       flagStagedOnly,
	}
	files, err := scanner.Scan(scanOpts)
	if err != nil {
		return fmt.Errorf("file scan failed: %w", err)
	}
	if len(files) == 0 {
		fmt.Println("No files to process.")
		return nil
	}

	// 3. Find matches
	matchMap, err := matcher.FindInFiles(files, re, matchOpts)
	if err != nil {
		return fmt.Errorf("matching failed: %w", err)
	}

	totalMatches, totalFiles := preview.SummaryLine(matchMap)
	if totalMatches == 0 {
		bold.Printf("No matches found for '%s'\n", oldName)
		return nil
	}

	bold.Printf("\nFound %d match", totalMatches)
	if totalMatches != 1 {
		fmt.Print("es")
	}
	fmt.Printf(" in %d file", totalFiles)
	if totalFiles != 1 {
		fmt.Print("s")
	}
	fmt.Println(":")
	preview.PrintFileSummary(matchMap)

	// 4. Dry run — just show summary and exit
	if flagDryRun {
		preview.ShowMatches(matchMap, re, newName)
		fmt.Printf("\nNo changes applied (dry run mode)\n")
		return nil
	}

	// 5. Conflict detection
	affectedFiles := make([]string, 0, len(matchMap))
	for f := range matchMap {
		affectedFiles = append(affectedFiles, f)
	}

	conflicts, err := conflict.Detect(affectedFiles, newName, flagWholeWord, flagCaseSensitive)
	if err != nil {
		return fmt.Errorf("conflict detection failed: %w", err)
	}
	if len(conflicts) > 0 {
		warn.Printf("\n⚠  Warning: '%s' already exists in:\n", newName)
		for _, c := range conflicts {
			fmt.Printf("  %s:%d:  %s\n", c.File, c.Line, c.LineText)
		}
		if !flagForce {
			if !confirm("This may cause naming conflicts. Continue anyway? [y/n]: ") {
				fmt.Println("Aborted.")
				return nil
			}
		}
	}

	// 6. Show preview / ask for confirmation
	if !flagForce {
		if !confirm("\nPreview changes? [y/n/q]: ") {
			fmt.Println("Aborted.")
			return nil
		}
	}

	if flagDiff {
		showDiffForAll(matchMap, re, newName)
	} else {
		preview.ShowMatches(matchMap, re, newName)
	}

	if !flagForce {
		if !confirm("\nApply changes? [y/n/q]: ") {
			fmt.Println("Aborted.")
			return nil
		}
	}

	// 7. Backup
	root := rootDir()
	backupPath := ""
	if !flagNoBackup {
		if !flagQuiet {
			fmt.Printf("\nCreating backup at %s\n", filepath.Join(root, ".revar-backup"))
		}
		bp, err := backup.Create(affectedFiles, root)
		if err != nil {
			return fmt.Errorf("backup failed: %w", err)
		}
		backupPath = bp
	}

	// 8. Apply replacements
	results, err := replacer.ReplaceInFiles(affectedFiles, re, newName)
	if err != nil {
		errColor.Printf("\nError: %v\n", err)
		if backupPath != "" {
			fmt.Printf("Rolling back all changes...\n")
			if rerr := backup.Restore(backupPath, root); rerr != nil {
				errColor.Printf("Rollback failed: %v\n", rerr)
			} else {
				success.Printf("✓ Restored from backup\n")
			}
		}
		return err
	}

	// 9. Print results
	fmt.Println()
	totalReplaced := 0
	for _, r := range results {
		if !flagQuiet {
			success.Printf("✓ %s (%d replacement", r.File, r.Replacements)
			if r.Replacements != 1 {
				fmt.Print("s")
			}
			fmt.Println(")")
		}
		totalReplaced += r.Replacements
	}

	// 10. Record history
	histPath := filepath.Join(root, ".revar-history.json")
	_, err = history.NewOperation(histPath, oldName, newName, affectedFiles, backupPath)
	if err != nil && flagVerbose {
		fmt.Printf("Warning: could not record history: %v\n", err)
	}

	fmt.Println()
	success.Printf("Successfully renamed '%s' → '%s' in %d file", oldName, newName, len(results))
	if len(results) != 1 {
		fmt.Print("s")
	}
	fmt.Printf(" (%d occurrence", totalReplaced)
	if totalReplaced != 1 {
		fmt.Print("s")
	}
	fmt.Println(")")

	if !flagNoBackup {
		fmt.Printf("\nTo undo: revar --undo\n")
	}
	return nil
}

// ── History commands ─────────────────────────────────────────────────────────

func runListHistory() error {
	cwd, _ := os.Getwd()
	histPath := filepath.Join(cwd, ".revar-history.json")
	ops, err := history.Load(histPath)
	if err != nil {
		return fmt.Errorf("reading history: %w", err)
	}
	if len(ops) == 0 {
		fmt.Println("No rename history found.")
		return nil
	}
	bold.Println("Recent operations:")
	for i, op := range ops {
		status := ""
		if op.Undone {
			status = " [undone]"
		}
		fmt.Printf("  %d. [%s] '%s' → '%s' (%d file",
			i+1,
			op.Timestamp.Format("2006-01-02 15:04:05"),
			op.OldName,
			op.NewName,
			len(op.Files),
		)
		if len(op.Files) != 1 {
			fmt.Print("s")
		}
		fmt.Printf(")%s\n     ID: %s\n", status, op.ID)
	}
	return nil
}

func runUndo(id string) error {
	cwd, _ := os.Getwd()
	histPath := filepath.Join(cwd, ".revar-history.json")
	ops, err := history.Load(histPath)
	if err != nil {
		return fmt.Errorf("reading history: %w", err)
	}
	if len(ops) == 0 {
		return fmt.Errorf("no operations to undo")
	}

	var op *history.Operation
	if id == "" || id == "LAST" {
		op = history.LastUndoable(ops)
		if op == nil {
			return fmt.Errorf("no undoable operations found")
		}
	} else {
		op = history.FindByID(ops, id)
		if op == nil {
			return fmt.Errorf("operation %s not found", id)
		}
		if op.Undone {
			return fmt.Errorf("operation %s has already been undone", id)
		}
	}

	if op.BackupPath == "" {
		return fmt.Errorf("operation %s has no backup (was run with --no-backup)", op.ID)
	}

	root := rootDir()
	if root == "." {
		root, _ = os.Getwd()
	}

	fmt.Printf("Restoring '%s' → '%s' (%d files)...\n", op.NewName, op.OldName, len(op.Files))
	if err := backup.Restore(op.BackupPath, root); err != nil {
		return fmt.Errorf("restore failed: %w", err)
	}

	if err := history.MarkUndone(histPath, op.ID); err != nil {
		return fmt.Errorf("updating history: %w", err)
	}

	success.Printf("✓ Undone: '%s' → '%s'\n", op.NewName, op.OldName)
	return nil
}

// ── Helpers ─────────────────────────────────────────────────────────────────

// confirm reads a y/n/q answer from stdin.
func confirm(prompt string) bool {
	fmt.Print(prompt)
	reader := bufio.NewReader(os.Stdin)
	answer, _ := reader.ReadString('\n')
	answer = strings.TrimSpace(strings.ToLower(answer))
	return answer == "y" || answer == "yes"
}

// showDiffForAll produces per-file diff output by recomputing the modified content in memory.
func showDiffForAll(matchMap map[string][]matcher.Match, re *regexp.Regexp, newName string) {
	for file := range matchMap {
		data, err := os.ReadFile(file)
		if err != nil {
			continue
		}
		original := string(data)
		// Apply replacements line by line (same logic as replacer, but in-memory)
		lines := strings.Split(original, "\n")
		for i, line := range lines {
			lines[i] = re.ReplaceAllString(line, newName)
		}
		modified := strings.Join(lines, "\n")
		preview.ShowDiff(file, original, modified)
	}
}
