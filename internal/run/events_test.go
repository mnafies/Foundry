package run

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEventsToleratesMalformedTrailingLine(t *testing.T) {
	dir := t.TempDir()
	if err := AppendEvent(dir, Event{Time: time.Now().UTC(), Type: "prepared", Message: "ok"}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, EventsFile)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"type":"running","message":"trunc`); err != nil {
		t.Fatal(err)
	}
	f.Close()

	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatalf("ReadEvents() error = %v", err)
	}
	if len(events) != 1 || events[0].Type != "prepared" {
		t.Errorf("events = %+v, want exactly the one well-formed event", events)
	}
}

func TestAppendEventTruncatesLongMessages(t *testing.T) {
	dir := t.TempDir()
	long := make([]byte, MaxEventMessageLen*2)
	for i := range long {
		long[i] = 'x'
	}
	if err := AppendEvent(dir, Event{Time: time.Now().UTC(), Type: "running", Message: string(long)}); err != nil {
		t.Fatal(err)
	}
	events, err := ReadEvents(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 {
		t.Fatalf("events = %+v, want exactly one", events)
	}
	if runes := len([]rune(events[0].Message)); runes > MaxEventMessageLen+1 {
		t.Errorf("message rune length = %d, want <= %d (+ ellipsis)", runes, MaxEventMessageLen+1)
	}
	if runes := len([]rune(events[0].Message)); runes >= len([]rune(string(long))) {
		t.Errorf("message was not truncated")
	}
}
