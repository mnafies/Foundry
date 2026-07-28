package task

import "fmt"

// DependencySatisfied reports whether a single dependency's status satisfies
// a requirement on it.
//
// Completed satisfies it outright. Archived satisfies it only if the task was
// completed before being archived (its result carries a summary) — an
// archived-but-never-completed task (e.g. archived from cancelled) does not.
// Cancelled never satisfies a requirement: a cancelled dependency makes the
// dependent unable to start until the dependency is replaced or the
// dependent is itself cancelled, and this function says so explicitly rather
// than silently treating it as "not yet satisfied".
func DependencySatisfied(dep Task) (satisfied bool, reason string) {
	switch dep.Status {
	case StatusCompleted:
		return true, ""
	case StatusArchived:
		if dep.Result.Summary != "" {
			return true, ""
		}
		return false, fmt.Sprintf("%q is archived without ever completing", dep.Title)
	case StatusCancelled:
		return false, fmt.Sprintf("%q was cancelled and cannot satisfy this dependency", dep.Title)
	default:
		return false, fmt.Sprintf("%q is %s", dep.Title, dep.Status)
	}
}

// Readiness reports whether a task's required dependencies are all satisfied,
// and if not, why.
func Readiness(t Task, tasks []Task) (ready bool, reasons []string) {
	index := byID(tasks)
	ready = true
	for _, depID := range t.Dependencies.Requires {
		dep, ok := index[depID]
		if !ok {
			ready = false
			reasons = append(reasons, fmt.Sprintf("dependency %s no longer exists", depID))
			continue
		}
		if satisfied, reason := DependencySatisfied(dep); !satisfied {
			ready = false
			reasons = append(reasons, reason)
		}
	}
	return ready, reasons
}
