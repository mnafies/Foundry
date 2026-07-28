package workplan

// IndexEntry is one plan's entry in the derived plans index.
type IndexEntry struct {
	ID     string `yaml:"id" json:"id"`
	Name   string `yaml:"name" json:"name"`
	GoalID string `yaml:"goal_id" json:"goal_id"`
	Status Status `yaml:"status" json:"status"`
	File   string `yaml:"file" json:"file"`
}

// Index is the contents of .foundry/work/indexes/plans.yaml — a derived
// accelerator, always rebuilt from the plan files themselves.
type Index struct {
	Version int          `yaml:"version" json:"version"`
	Plans   []IndexEntry `yaml:"plans" json:"plans"`
}
