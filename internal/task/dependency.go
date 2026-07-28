package task

import (
	"fmt"
	"sort"
	"strings"
)

// byID indexes a task slice for graph walks.
func byID(tasks []Task) map[string]Task {
	out := make(map[string]Task, len(tasks))
	for _, t := range tasks {
		out[t.ID] = t
	}
	return out
}

// WouldCycle reports whether making taskID require dependencyID would create
// a loop in the dependency graph. The walk is bounded by the number of tasks,
// so even an already-corrupt file cannot spin.
func WouldCycle(tasks []Task, taskID, dependencyID string) bool {
	if dependencyID == taskID {
		return true
	}
	index := byID(tasks)

	seen := map[string]bool{taskID: true}
	queue := []string{dependencyID}

	for steps := 0; len(queue) > 0 && steps <= len(tasks)+1; steps++ {
		current := queue[0]
		queue = queue[1:]
		if seen[current] {
			return true
		}
		seen[current] = true

		t, ok := index[current]
		if !ok {
			continue
		}
		queue = append(queue, t.Dependencies.Requires...)
	}
	return false
}

// DetectCycle returns the first dependency cycle found, as a readable path,
// or an empty string when the graph is acyclic.
func DetectCycle(tasks []Task) string {
	const (
		unvisited = 0
		visiting  = 1
		done      = 2
	)
	index := byID(tasks)
	state := make(map[string]int, len(tasks))
	var path []string

	var walk func(id string) string
	walk = func(id string) string {
		switch state[id] {
		case visiting:
			for i, seen := range path {
				if seen == id {
					return strings.Join(append(append([]string(nil), path[i:]...), id), " -> ")
				}
			}
			return strings.Join(append(path, id), " -> ")
		case done:
			return ""
		}

		state[id] = visiting
		path = append(path, id)

		if t, ok := index[id]; ok {
			deps := append([]string(nil), t.Dependencies.Requires...)
			sort.Strings(deps)
			for _, dep := range deps {
				if cycle := walk(dep); cycle != "" {
					return cycle
				}
			}
		}

		path = path[:len(path)-1]
		state[id] = done
		return ""
	}

	ids := make([]string, 0, len(tasks))
	for _, t := range tasks {
		ids = append(ids, t.ID)
	}
	sort.Strings(ids)

	for _, id := range ids {
		if cycle := walk(id); cycle != "" {
			return cycle
		}
	}
	return ""
}

// AddDependency records that task requires dependency, after validating both
// exist, are distinct, and would not create a cycle.
func (s *Service) AddDependency(reference, dependencyReference string) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	cfg, err := s.repo.Ensure()
	if err != nil {
		return Task{}, err
	}

	t, err := s.repo.Find(reference)
	if err != nil {
		return Task{}, err
	}
	dep, err := s.repo.Find(dependencyReference)
	if err != nil {
		return Task{}, fmt.Errorf("%w: %q", ErrDependencyNotFound, dependencyReference)
	}
	if dep.ID == t.ID {
		return Task{}, fmt.Errorf("%w: %s", ErrSelfDependency, t.ID)
	}
	if t.HasDependency(dep.ID) {
		return t, nil
	}
	if len(t.Dependencies.Requires) >= cfg.Limits.MaximumDependenciesPerTask {
		return Task{}, fmt.Errorf("%w: %d of %d dependencies", ErrInvalidTask,
			len(t.Dependencies.Requires), cfg.Limits.MaximumDependenciesPerTask)
	}

	tasks, err := s.repo.LoadAll()
	if err != nil {
		return Task{}, err
	}
	if WouldCycle(tasks, t.ID, dep.ID) {
		return Task{}, fmt.Errorf("%w: %s -> %s", ErrDependencyCycle, t.ID, dep.ID)
	}

	t.Dependencies.Requires = append(t.Dependencies.Requires, dep.ID)
	t.UpdatedAt = s.clock.Now().UTC()
	if err := Validate(t); err != nil {
		return Task{}, err
	}
	if err := s.repo.Save(t); err != nil {
		return Task{}, err
	}
	return t, nil
}

// RemoveDependency drops a required dependency.
func (s *Service) RemoveDependency(reference, dependencyReference string) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	t, err := s.repo.Find(reference)
	if err != nil {
		return Task{}, err
	}
	dep, err := s.repo.Find(dependencyReference)
	if err != nil {
		return Task{}, err
	}

	next := make([]string, 0, len(t.Dependencies.Requires))
	for _, id := range t.Dependencies.Requires {
		if id != dep.ID {
			next = append(next, id)
		}
	}
	t.Dependencies.Requires = next
	t.UpdatedAt = s.clock.Now().UTC()
	if err := s.repo.Save(t); err != nil {
		return Task{}, err
	}
	return t, nil
}

// Dependencies returns one task's requires/blocks, resolved against the whole
// store.
func (s *Service) Dependencies(reference string) (Task, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Task{}, err
	}
	tasks, err := s.repo.LoadAll()
	if err != nil {
		return Task{}, err
	}
	for _, t := range tasks {
		if t.ID == reference || t.Slug == reference {
			return t, nil
		}
	}
	return Task{}, fmt.Errorf("%w: %q", ErrNotFound, reference)
}

// Graph is the whole dependency DAG, rendered as a deterministic forest of
// root tasks (tasks nothing requires) and the chains beneath them.
type Graph struct {
	Roots []GraphNode `json:"roots"`
	Cycle string      `json:"cycle,omitempty"`
}

// GraphNode is one task and what depends on it.
type GraphNode struct {
	ID       string      `json:"id"`
	Slug     string      `json:"slug"`
	Title    string      `json:"title"`
	Status   Status      `json:"status"`
	Children []GraphNode `json:"children,omitempty"`
}

// BuildGraph renders the dependency graph. It never hangs: cycle detection
// runs first, and the tree walk is bounded by the task count regardless.
func (s *Service) BuildGraph() (Graph, error) {
	if _, err := s.repo.Ensure(); err != nil {
		return Graph{}, err
	}
	tasks, err := s.repo.LoadAll()
	if err != nil {
		return Graph{}, err
	}

	if cycle := DetectCycle(tasks); cycle != "" {
		return Graph{Cycle: cycle}, nil
	}

	index := byID(tasks)
	// A task with at least one dependency hangs beneath it in the rendered
	// tree (its dependency blocks it, so the dependency is the parent node);
	// a root is a task nothing is required before, i.e. Requires is empty.
	hasParent := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		if len(t.Dependencies.Requires) > 0 {
			hasParent[t.ID] = true
		}
	}

	var roots []string
	for _, t := range tasks {
		if !hasParent[t.ID] {
			roots = append(roots, t.ID)
		}
	}
	sort.Strings(roots)

	var build func(id string, depth int) GraphNode
	build = func(id string, depth int) GraphNode {
		t := index[id]
		node := GraphNode{ID: t.ID, Slug: t.Slug, Title: t.Title, Status: t.Status}
		if depth > len(tasks) {
			return node
		}
		children := append([]string(nil), t.Dependencies.Blocks...)
		sort.Strings(children)
		for _, child := range children {
			node.Children = append(node.Children, build(child, depth+1))
		}
		return node
	}

	graph := Graph{}
	for _, root := range roots {
		graph.Roots = append(graph.Roots, build(root, 0))
	}
	return graph, nil
}

// ValidateDependencies checks the whole dependency graph for cycles and
// dangling references — used by "foundry task dependency validate".
func (s *Service) ValidateDependencies() error {
	if _, err := s.repo.Ensure(); err != nil {
		return err
	}
	tasks, err := s.repo.LoadAll()
	if err != nil {
		return err
	}

	index := byID(tasks)
	for _, t := range tasks {
		for _, dep := range t.Dependencies.Requires {
			if _, ok := index[dep]; !ok {
				return fmt.Errorf("%w: %s requires unknown task %q", ErrDependencyNotFound, t.ID, dep)
			}
		}
	}
	if cycle := DetectCycle(tasks); cycle != "" {
		return fmt.Errorf("%w: %s", ErrDependencyCycle, cycle)
	}
	return nil
}
