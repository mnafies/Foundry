package task

// IndexEntry is one task's entry in the derived tasks index.
type IndexEntry struct {
	ID     string `yaml:"id" json:"id"`
	Slug   string `yaml:"slug" json:"slug"`
	Status Status `yaml:"status" json:"status"`
	GoalID string `yaml:"goal_id,omitempty" json:"goal_id,omitempty"`
	File   string `yaml:"file" json:"file"`
}

// Index is the contents of .foundry/work/indexes/tasks.yaml — a derived
// accelerator, always rebuilt from the task files themselves.
type Index struct {
	Version int          `yaml:"version" json:"version"`
	Tasks   []IndexEntry `yaml:"tasks" json:"tasks"`
}
