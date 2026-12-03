// Package emit is how session logic tells a frontend that something changed,
// without knowing which frontend it is: the desktop window, or none at all when
// a daemon runs the same logic headless.
package emit

// Emitter sends a named event with its payload to whoever is listening.
type Emitter interface {
	Emit(name string, data ...any)
}

// Func adapts a plain function, so a caller can emit without declaring a type.
type Func func(name string, data ...any)

// Emit calls f.
func (f Func) Emit(name string, data ...any) { f(name, data...) }

// Discard drops every event. It is what code without a listener gets, so it
// never has to check for nil before emitting.
var Discard Emitter = discard{}

type discard struct{}

func (discard) Emit(string, ...any) {}
