package history

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/google/uuid"
)

const maxHistory = 10

// Operation records a single rename operation.
type Operation struct {
	ID         string    `json:"id"`
	Timestamp  time.Time `json:"timestamp"`
	OldName    string    `json:"old_name"`
	NewName    string    `json:"new_name"`
	Files      []string  `json:"files"`
	BackupPath string    `json:"backup_path"`
	Undone     bool      `json:"undone"`
}

type historyFile struct {
	Operations []Operation `json:"operations"`
}

// Load reads the history file from the given path.
func Load(path string) ([]Operation, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var hf historyFile
	if err := json.Unmarshal(data, &hf); err != nil {
		return nil, err
	}
	return hf.Operations, nil
}

// Save writes the operations list to the history file.
func Save(path string, ops []Operation) error {
	// Keep only the last maxHistory operations
	if len(ops) > maxHistory {
		ops = ops[len(ops)-maxHistory:]
	}
	hf := historyFile{Operations: ops}
	data, err := json.MarshalIndent(hf, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// NewOperation creates a new operation and appends it to the history file.
func NewOperation(histPath, oldName, newName string, files []string, backupPath string) (Operation, error) {
	ops, err := Load(histPath)
	if err != nil {
		return Operation{}, err
	}

	op := Operation{
		ID:         uuid.New().String(),
		Timestamp:  time.Now().UTC(),
		OldName:    oldName,
		NewName:    newName,
		Files:      files,
		BackupPath: backupPath,
	}
	ops = append(ops, op)

	return op, Save(histPath, ops)
}

// MarkUndone marks the given operation ID as undone.
func MarkUndone(histPath, id string) error {
	ops, err := Load(histPath)
	if err != nil {
		return err
	}
	found := false
	for i := range ops {
		if ops[i].ID == id {
			ops[i].Undone = true
			found = true
			break
		}
	}
	if !found {
		return fmt.Errorf("operation %s not found", id)
	}
	return Save(histPath, ops)
}

// LastUndoable returns the most recent non-undone operation.
func LastUndoable(ops []Operation) *Operation {
	for i := len(ops) - 1; i >= 0; i-- {
		if !ops[i].Undone {
			return &ops[i]
		}
	}
	return nil
}

// FindByID finds an operation by its ID.
func FindByID(ops []Operation, id string) *Operation {
	for i := range ops {
		if ops[i].ID == id {
			return &ops[i]
		}
	}
	return nil
}
