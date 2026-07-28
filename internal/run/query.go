package run

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// ListFilter narrows List results. An empty filter returns every run.
type ListFilter struct {
	TaskID string
	Status Status
	Active bool
}

// List returns runs newest-first, optionally narrowed by task, status, or
// active-only.
func (s *Service) List(filter ListFilter) ([]Run, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return nil, err
	}
	all, err := s.repo.LoadAll()
	if err != nil {
		return nil, err
	}

	out := make([]Run, 0, len(all))
	for _, r := range all {
		if filter.TaskID != "" && r.TaskID != filter.TaskID {
			continue
		}
		if filter.Status != "" && r.Status != filter.Status {
			continue
		}
		if filter.Active && !r.Status.Active() {
			continue
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out, nil
}

// Show returns one run by ID or the literal "latest".
func (s *Service) Show(ref string) (Run, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Run{}, err
	}
	return s.repo.Find(ref)
}

// StatusView reports a run's lifecycle state plus a live check of whether
// its recorded PID is still actually running — the run record alone can lag
// reality if a process died without Foundry observing it.
type StatusView struct {
	Run          Run    `json:"run"`
	ProcessAlive bool   `json:"process_alive"`
	ProcessNote  string `json:"process_note,omitempty"`
}

// Status reports a run's current lifecycle state.
func (s *Service) Status(ref string) (StatusView, error) {
	run, err := s.Show(ref)
	if err != nil {
		return StatusView{}, err
	}
	view := StatusView{Run: run}
	if run.Status == StatusRunning && run.Execution.PID != nil {
		alive := processAlive(*run.Execution.PID)
		view.ProcessAlive = alive
		if !alive {
			view.ProcessNote = "run is recorded as running, but its process is no longer alive; its final status has not been observed yet"
		}
	}
	return view, nil
}

// LogsOptions narrows a Logs read.
type LogsOptions struct {
	// Stream selects "stdout", "stderr", or "" for both, interleaved in
	// file order (stdout then stderr).
	Stream string

	// Tail limits output to the last N lines per stream. Zero means all.
	Tail int
}

// LogsResult carries the captured output of a run's provider process.
type LogsResult struct {
	Stdout string `json:"stdout,omitempty"`
	Stderr string `json:"stderr,omitempty"`
}

// Logs reads a run's captured stdout/stderr. It never invokes anything: the
// files were written once, during Start.
func (s *Service) Logs(ref string, opts LogsOptions) (LogsResult, error) {
	run, err := s.Show(ref)
	if err != nil {
		return LogsResult{}, err
	}
	dir, err := s.repo.RunDir(run.ID)
	if err != nil {
		return LogsResult{}, err
	}

	var result LogsResult
	if opts.Stream == "" || opts.Stream == "stdout" {
		text, err := readTail(filepath.Join(dir, StdoutFile), opts.Tail)
		if err != nil {
			return LogsResult{}, fmt.Errorf("reading stdout log: %w", err)
		}
		result.Stdout = text
	}
	if opts.Stream == "" || opts.Stream == "stderr" {
		text, err := readTail(filepath.Join(dir, StderrFile), opts.Tail)
		if err != nil {
			return LogsResult{}, fmt.Errorf("reading stderr log: %w", err)
		}
		result.Stderr = text
	}
	return result, nil
}

func readTail(path string, tail int) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	defer file.Close()

	if tail <= 0 {
		data := make([]byte, 0, 4096)
		buf := make([]byte, 4096)
		for {
			n, err := file.Read(buf)
			data = append(data, buf[:n]...)
			if err != nil {
				break
			}
		}
		return string(data), nil
	}

	var lines []string
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 10<<20)
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
		if len(lines) > tail {
			lines = lines[1:]
		}
	}
	out := ""
	for i, line := range lines {
		if i > 0 {
			out += "\n"
		}
		out += line
	}
	return out, nil
}
