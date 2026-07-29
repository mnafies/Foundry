package run

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mnafies/foundry/internal/storage"
)

func TestEvidenceCapturesGitAndExitCode(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	fake.ExitCode = 0
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	started, err := svc.Start(context.Background(), prepared.ID, StartOptions{Approve: true})
	if err != nil {
		t.Fatalf("Start() error = %v", err)
	}

	worktreeAbs, err := storage.SafeJoin(root, started.Run.Git.Worktree)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(worktreeAbs, "output.txt"), []byte("provider output\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	realGit(t, worktreeAbs, "add", "output.txt")
	realGit(t, worktreeAbs, "commit", "-q", "-m", "add output")

	ev, err := svc.Evidence(context.Background(), prepared.ID, EvidenceOptions{AddTest: "go test ./...", AddNote: "looks fine"})
	if err != nil {
		t.Fatalf("Evidence() error = %v", err)
	}
	if ev.BaseCommit == "" || ev.HeadCommit == "" || ev.BaseCommit == ev.HeadCommit {
		t.Errorf("commits = base %q head %q, want distinct non-empty values", ev.BaseCommit, ev.HeadCommit)
	}
	if len(ev.Commits) == 0 {
		t.Error("Commits is empty, want at least the new commit")
	}
	if len(ev.ChangedFiles) == 0 {
		t.Error("ChangedFiles is empty, want output.txt")
	}
	if ev.ExitCode == nil || *ev.ExitCode != 0 {
		t.Errorf("ExitCode = %v, want 0", ev.ExitCode)
	}
	if len(ev.Tests) != 1 || ev.Tests[0] != "go test ./..." {
		t.Errorf("Tests = %v, want [\"go test ./...\"]", ev.Tests)
	}
	if len(ev.Notes) != 1 {
		t.Errorf("Notes = %v, want one note", ev.Notes)
	}
}

func TestEvidenceAddTestNeverExecutesIt(t *testing.T) {
	root := testProject(t)
	fake := newFakeShellRunner()
	prepared, _ := prepareOne(t, root, fake)
	svc := newRunService(root, fakeRegistry(fake))

	// A test "command" that would create a marker file if it were ever
	// actually executed by the shell.
	marker := filepath.Join(t.TempDir(), "executed")
	dangerous := "touch " + marker

	if _, err := svc.Evidence(context.Background(), prepared.ID, EvidenceOptions{AddTest: dangerous}); err != nil {
		t.Fatalf("Evidence() error = %v", err)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("marker file exists — --add-test executed the string instead of recording it")
	}
}
