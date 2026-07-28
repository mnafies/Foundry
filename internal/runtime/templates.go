package runtime

// DefaultContext is the starting content of .foundry/context/current.md — the
// short, human-editable note that tells a fresh AI session what is happening
// right now. Foundry generates it once and then leaves it to the operator.
const DefaultContext = `# Current Context

## Current Objective

Build the Foundry project runtime.

## In Progress

Runtime, project state, memory, constitution, status, and resume capabilities.

## Blockers

None.

## Next Actions

Validate the runtime and prepare implementation of ` + "`foundry init`" + `.
`

// DefaultGitignore ignores only ephemeral runtime output.
//
// Project state, constitution, context and memory are deliberately tracked:
// they are the project's durable identity and belong in version control, where
// the whole team — human and AI — sees the same truth.
const DefaultGitignore = `# Foundry runtime: ephemeral content only.
# State, constitution, context and memory are intentionally version-controlled.
runs/*
!runs/.gitkeep
locks/*
!locks/.gitkeep
backups/*
`

// gitkeep is written into otherwise empty directories so they survive a clone.
const gitkeep = ""
