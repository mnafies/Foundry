package delivery

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/mnafies/foundry/internal/storage"
)

// Event is one line of events.jsonl — an append-only forensic record of a
// delivery's lifecycle. Fields are deliberately few and bounded: an event
// log is evidence, not a place to accumulate arbitrary data, diffs, or
// credentials.
type Event struct {
	Version       int       `json:"version"`
	Time          time.Time `json:"time"`
	Type          string    `json:"type"`
	Message       string    `json:"message,omitempty"`
	ReviewerID    string    `json:"reviewer_id,omitempty"`
	Target        string    `json:"target,omitempty"`
	Commit        string    `json:"commit,omitempty"`
	TaskID        string    `json:"task_id,omitempty"`
	BranchDeleted *bool     `json:"branch_deleted,omitempty"`
}

// MaxEventMessageLen bounds a single event's message field.
const MaxEventMessageLen = 2000

// AppendEvent appends one event to a delivery's events.jsonl.
func AppendEvent(dir string, event Event) error {
	if len([]rune(event.Message)) > MaxEventMessageLen {
		runes := []rune(event.Message)
		event.Message = string(runes[:MaxEventMessageLen]) + "…"
	}
	event.Version = 1

	data, err := json.Marshal(event)
	if err != nil {
		return err
	}
	data = append(data, '\n')

	if err := storage.EnsureDir(dir); err != nil {
		return err
	}
	path := filepath.Join(dir, EventsFile)
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, storage.FileMode)
	if err != nil {
		return fmt.Errorf("appending event: %w", err)
	}
	defer file.Close()

	if _, err := file.Write(data); err != nil {
		return fmt.Errorf("appending event: %w", err)
	}
	return nil
}

// ReadEvents reads every well-formed event from a delivery's events.jsonl.
// A malformed or truncated trailing line is skipped rather than failing
// the whole read.
func ReadEvents(dir string) ([]Event, error) {
	path := filepath.Join(dir, EventsFile)
	file, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()

	var events []Event
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var event Event
		if err := json.Unmarshal(line, &event); err != nil {
			continue
		}
		events = append(events, event)
	}
	return events, nil
}
