// Package id generates the stable identifiers Foundry writes into runtime
// files. Generation is an injected dependency so tests can be deterministic.
package id

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"sync/atomic"
)

// Prefixes used across the runtime.
const (
	PrefixProject  = "prj_"
	PrefixMemory   = "mem_"
	PrefixRun      = "run_"
	PrefixOrg      = "org_"
	PrefixAgent    = "agt_"
	PrefixGoal     = "gol_"
	PrefixTask     = "tsk_"
	PrefixPlan     = "pln_"
	PrefixDelivery = "dlv_"
)

// entropyBytes yields 128 bits of randomness per identifier — the same
// collision resistance as a UUIDv4, without pulling in a dependency or
// implying RFC 4122 semantics Foundry does not need.
const entropyBytes = 16

// Generator produces identifiers.
type Generator interface {
	// NewID returns a fresh identifier carrying the given prefix.
	NewID(prefix string) string
}

// Func adapts a function to Generator.
type Func func(prefix string) string

// NewID implements Generator.
func (f Func) NewID(prefix string) string { return f(prefix) }

// System returns a cryptographically random generator.
func System() Generator {
	return Func(func(prefix string) string {
		buf := make([]byte, entropyBytes)
		if _, err := rand.Read(buf); err != nil {
			// crypto/rand does not fail on supported platforms; if it ever
			// does, a panic here would be worse than a degraded identifier.
			return prefix + "unavailable"
		}
		return prefix + hex.EncodeToString(buf)
	})
}

// Sequence returns a deterministic generator producing prefix000001,
// prefix000002, … It exists for tests and must not be used in production code.
func Sequence() Generator {
	var n atomic.Uint64
	return Func(func(prefix string) string {
		return fmt.Sprintf("%s%06d", prefix, n.Add(1))
	})
}

// Or returns g, or the system generator when g is nil.
func Or(g Generator) Generator {
	if g == nil {
		return System()
	}
	return g
}
