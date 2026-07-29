package run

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
// run's lifecycle. Fields are deliberately few and bounded: an event log is
// evidence, not a place to accumulate arbitrary data or credentials.
type Event struct {
	Version  int       `json:"version"`
	Time     time.Time `json:"time"`
	Type     string    `json:"type"`
	Message  string    `json:"message,omitempty"`
	PID      int       `json:"pid,omitempty"`
	ExitCode *int      `json:"exit_code,omitempty"`
	Bytes    int       `json:"bytes,omitempty"`
}

// MaxEventMessageLen bounds a single event's message field.
const MaxEventMessageLen = 2000

// AppendEvent appends one event to a run's events.jsonl. The file is opened
// in append mode and each write is one line — concurrent appends from a
// single process are safe because Go's os.File append writes are not
// interleaved mid-line for writes this small; cross-process safety is
// provided by the run-level lock every mutating command already holds.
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

// ReadEvents reads every well-formed event from a run's events.jsonl. A
// malformed or truncated trailing line — the shape a crash mid-write would
// leave — is skipped rather than failing the whole read: forensic value
// from the lines that did complete matters more than treating one partial
// line as fatal.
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
			// Tolerated: a partial trailing line from an interrupted write,
			// or a corrupted line, never panics and never invalidates the
			// events that did parse.
			continue
		}
		events = append(events, event)
	}
	return events, nil
}
