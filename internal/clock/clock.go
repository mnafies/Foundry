// Package clock makes time an injected dependency, so anything that stamps a
// runtime file can be tested against an exact value.
package clock

import "time"

// Clock reports the current time.
type Clock interface {
	Now() time.Time
}

// Func adapts a function to Clock.
type Func func() time.Time

// Now implements Clock.
func (f Func) Now() time.Time { return f() }

// System returns the real wall clock, normalised to UTC so timestamps written
// on different machines compare and sort consistently.
func System() Clock {
	return Func(func() time.Time { return time.Now().UTC() })
}

// Fixed returns a Clock frozen at t. Tests use it to assert exact timestamps.
func Fixed(t time.Time) Clock {
	return Func(func() time.Time { return t.UTC() })
}

// Or returns c, or the system clock when c is nil.
func Or(c Clock) Clock {
	if c == nil {
		return System()
	}
	return c
}
