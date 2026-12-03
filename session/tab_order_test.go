package session

import (
	"reflect"
	"testing"
)

// The order is the session's tabs, each once: anything else would hide one or show
// one that is not there.
func TestATabOrderIsEveryTabOnce(t *testing.T) {
	inst := &Instance{ID: "order", Status: StatusStopped, FollowedWindows: []FollowedWindow{{Index: 2}, {Index: 5}}}
	for _, bad := range [][]int{nil, {0, 2}, {0, 2, 2}, {0, 2, 5, 5}, {0, 2, 9}, {0, 2, 5, 9}} {
		if err := inst.SetTabOrder(bad); err == nil || inst.TabOrder != nil {
			t.Errorf("%v: %v, order %v", bad, err, inst.TabOrder)
		}
	}
	order := []int{5, 0, 2}
	if err := inst.SetTabOrder(order); err != nil || !reflect.DeepEqual(inst.TabOrder, order) {
		t.Fatalf("%v, order %v", err, inst.TabOrder)
	}
	order[0] = 99
	if inst.TabOrder[0] != 5 {
		t.Fatal("the caller's list was kept")
	}
}
