package goal

// IndexEntry is one goal's entry in the derived goals index.
type IndexEntry struct {
	ID     string `yaml:"id" json:"id"`
	Slug   string `yaml:"slug" json:"slug"`
	Status Status `yaml:"status" json:"status"`
	File   string `yaml:"file" json:"file"`
}

// Index is the contents of .foundry/work/indexes/goals.yaml — a derived
// accelerator, never the source of truth. It is always rebuilt from the goal
// files themselves, so a stale or missing index is repairable, not fatal.
type Index struct {
	Version int          `yaml:"version" json:"version"`
	Goals   []IndexEntry `yaml:"goals" json:"goals"`
}
