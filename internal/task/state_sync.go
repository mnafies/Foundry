package task

import (
	"github.com/mnafies/foundry/internal/runtime"
	"github.com/mnafies/foundry/internal/storage"
)

// syncProjectState recomputes state.yaml's task counts from the task store
// itself, after a lifecycle change worth reflecting there.
//
// state.yaml's Progress is a summary for callers that have not adopted work
// management; the task files remain authoritative. A failure here is not
// fatal — the task change already succeeded — so it is swallowed rather than
// propagated.
func (s *Service) syncProjectState(rt *runtime.Runtime) {
	if rt == nil {
		return
	}
	tasks, err := s.repo.LoadAll()
	if err != nil {
		return
	}

	rt.State.Progress.TotalTasks = len(tasks)
	rt.State.Progress.CompletedTasks = 0
	rt.State.Progress.ActiveTasks = 0
	rt.State.Progress.BlockedTasks = 0
	for _, t := range tasks {
		switch t.Status {
		case StatusCompleted:
			rt.State.Progress.CompletedTasks++
		case StatusBlocked:
			rt.State.Progress.BlockedTasks++
		case StatusInProgress, StatusAssigned, StatusInReview:
			rt.State.Progress.ActiveTasks++
		}
	}
	rt.State.UpdatedAt = s.clock.Now().UTC()

	_ = storage.WriteYAML(rt.Paths.State, rt.State)
}
