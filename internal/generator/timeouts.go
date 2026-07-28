package generator

import "time"

// Timeouts for the commands generation runs against a generated project.
//
// They are defined here, centrally, because the right budget depends on what
// the command does rather than on which package calls it. The executor's
// default budget is sized for asking a tool its version; compiling and testing
// a project needs a different order of magnitude, especially on a cold Go
// build cache where a two-second test run becomes a thirty-second one.
//
// The values are deliberately generous. A slow machine finishing in ninety
// seconds is a slow machine; a generator that reports a build failure because
// its own stopwatch ran out is a broken generator.
const (
	// FormatTimeout bounds gofmt over the generated tree.
	FormatTimeout = 60 * time.Second

	// BuildTimeout bounds "go build ./..." on a cold cache.
	BuildTimeout = 3 * time.Minute

	// VetTimeout bounds "go vet ./...", which reuses the build cache but can
	// still compile from scratch.
	VetTimeout = 3 * time.Minute

	// TestTimeout bounds "go test ./...". It is the largest budget because it
	// builds the packages, builds their test binaries, and then runs them.
	TestTimeout = 5 * time.Minute

	// DockerTimeout bounds "docker compose config", which parses a file and
	// may first have to start the Docker CLI's own plumbing.
	DockerTimeout = 60 * time.Second

	// ToolCheckTimeout bounds the cheap "is this installed" probes.
	ToolCheckTimeout = 15 * time.Second
)
