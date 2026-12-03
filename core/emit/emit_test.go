package emit

import "testing"

func TestFuncPassesEverythingThrough(t *testing.T) {
	var gotName string
	var gotData []any
	var e Emitter = Func(func(name string, data ...any) { gotName, gotData = name, data })
	e.Emit("sidebar:update", 1, "two")
	if gotName != "sidebar:update" || len(gotData) != 2 || gotData[0] != 1 || gotData[1] != "two" {
		t.Fatalf("got %q %v", gotName, gotData)
	}
}

func TestDiscardAcceptsAnything(t *testing.T) {
	Discard.Emit("x")
	Discard.Emit("x", nil, 1)
}
