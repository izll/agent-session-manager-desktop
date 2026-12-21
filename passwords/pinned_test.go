package passwords

import (
	"context"
	"errors"
	"os"
	"reflect"
	"strings"
	"testing"
)

func pin(t *testing.T, manager *Manager, source, id, name string) {
	t.Helper()
	if err := manager.Pin(source, id, name); err != nil {
		t.Fatal(err)
	}
}

func pinnedIDs(manager *Manager) []string {
	ids := []string{}
	for _, each := range manager.Pinned() {
		ids = append(ids, each.ID)
	}
	return ids
}

func wantPinned(t *testing.T, manager *Manager, want ...string) {
	t.Helper()
	if got := pinnedIDs(manager); !reflect.DeepEqual(got, want) {
		t.Fatalf("pinned = %v, want %v", got, want)
	}
}

func TestPinKeepsOrderAndSurvivesReload(t *testing.T) {
	manager := newManager(t, nil)
	pin(t, manager, SourceLocal, "a", "A")
	pin(t, manager, SourceKeePassXC, "b", "B")
	pin(t, manager, "custom:x", "c", "C")
	again, err := Open(manager.path, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantPinned(t, again, "a", "b", "c")
	if got := again.Pinned()[1]; got != (PinnedPassword{Source: SourceKeePassXC, ID: "b", Name: "B"}) {
		t.Fatalf("pin = %+v", got)
	}
}

func TestPinIsIdempotent(t *testing.T) {
	manager := newManager(t, nil)
	pin(t, manager, SourceLocal, "a", "A")
	pin(t, manager, SourceLocal, "b", "B")
	pin(t, manager, SourceLocal, "a", "A2")
	wantPinned(t, manager, "a", "b")
	if name := manager.Pinned()[0].Name; name != "A2" {
		t.Fatalf("name = %q", name)
	}
	// The same id in another source is another entry.
	pin(t, manager, SourceKeePassXC, "a", "A")
	wantPinned(t, manager, "a", "b", "a")
	if err := manager.Pin("", "a", "A"); err == nil {
		t.Fatal("pinned without a source")
	}
	if err := manager.Pin(SourceLocal, "", "A"); err == nil {
		t.Fatal("pinned without an id")
	}
}

func TestUnpin(t *testing.T) {
	manager := newManager(t, nil)
	pin(t, manager, SourceLocal, "a", "A")
	pin(t, manager, SourceLocal, "b", "B")
	if err := manager.Unpin(SourceLocal, "a"); err != nil {
		t.Fatal(err)
	}
	wantPinned(t, manager, "b")
	if err := manager.Unpin(SourceLocal, "a"); err != nil {
		t.Fatalf("unpinning what is not pinned: %v", err)
	}
	if err := manager.Unpin(SourceKeePassXC, "b"); err != nil {
		t.Fatal(err)
	}
	wantPinned(t, manager, "b")
}

func TestReorderPinned(t *testing.T) {
	manager := newManager(t, nil)
	for _, id := range []string{"a", "b", "c"} {
		pin(t, manager, SourceLocal, id, strings.ToUpper(id))
	}
	order := []PinnedPassword{{SourceLocal, "c", "C"}, {SourceLocal, "a", "A"}, {SourceLocal, "b", "B"}}
	if err := manager.ReorderPinned(order); err != nil {
		t.Fatal(err)
	}
	again, err := Open(manager.path, nil)
	if err != nil {
		t.Fatal(err)
	}
	wantPinned(t, again, "c", "a", "b")
}

// Two windows of the manager open: the one that reorders from a list read before the
// other pinned or unpinned something must not drop or bring back a pin.
func TestReorderRefusesADifferentSet(t *testing.T) {
	manager := newManager(t, nil)
	for _, id := range []string{"a", "b", "c"} {
		pin(t, manager, SourceLocal, id, strings.ToUpper(id))
	}
	for name, order := range map[string][]PinnedPassword{
		"one missing":  {{SourceLocal, "c", "C"}, {SourceLocal, "a", "A"}},
		"one extra":    {{SourceLocal, "c", "C"}, {SourceLocal, "a", "A"}, {SourceLocal, "b", "B"}, {SourceLocal, "d", "D"}},
		"one twice":    {{SourceLocal, "c", "C"}, {SourceLocal, "a", "A"}, {SourceLocal, "a", "A"}},
		"other source": {{SourceLocal, "c", "C"}, {SourceLocal, "a", "A"}, {SourceKeePassXC, "b", "B"}},
	} {
		if err := manager.ReorderPinned(order); !errors.Is(err, ErrPinnedChanged) {
			t.Fatalf("%s: err = %v", name, err)
		}
		wantPinned(t, manager, "a", "b", "c")
	}
}

func TestDeletingALocalEntryUnpinsIt(t *testing.T) {
	manager := newManager(t, nil)
	id, err := manager.SaveLocal("", "Prod", "", "x")
	if err != nil {
		t.Fatal(err)
	}
	pin(t, manager, SourceKeePassXC, "kept", "Kept")
	pin(t, manager, SourceLocal, id, "Prod")
	if err := manager.DeleteLocal(id); err != nil {
		t.Fatal(err)
	}
	wantPinned(t, manager, "kept")
}

func TestDeletingACustomSourceUnpinsItsEntries(t *testing.T) {
	manager := newManager(t, nil)
	gone, err := manager.SaveCustom("", "Gone", "pass ls", "pass show {name}")
	if err != nil {
		t.Fatal(err)
	}
	other, err := manager.SaveCustom("", "Other", "pass ls", "pass show {name}")
	if err != nil {
		t.Fatal(err)
	}
	pin(t, manager, customSourcePrefix+gone, "one", "one")
	pin(t, manager, customSourcePrefix+other, "two", "two")
	pin(t, manager, SourceLocal, "three", "three")
	pin(t, manager, customSourcePrefix+gone, "four", "four")
	if err := manager.DeleteCustom(gone); err != nil {
		t.Fatal(err)
	}
	wantPinned(t, manager, "two", "three")
}

func TestDeletingABitwardenAccountUnpinsItsEntries(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	manager := newManager(t, (&fakeBW{}).run)
	gone := bitwardenSource(t, manager)
	other := bitwardenSource(t, manager)
	pin(t, manager, gone, "one", "one")
	pin(t, manager, other, "two", "two")
	if err := manager.DeleteBitwardenAccount(context.Background(), strings.TrimPrefix(gone, bitwardenSourcePrefix)); err != nil {
		t.Fatal(err)
	}
	wantPinned(t, manager, "two")
}

// A rename in the source keeps the place: the pin goes by id, and its stored name,
// shown while the source is locked, follows the live one.
func TestPinNameFollowsTheEntry(t *testing.T) {
	manager := newManager(t, nil)
	id, err := manager.SaveLocal("", "old", "", "x")
	if err != nil {
		t.Fatal(err)
	}
	pin(t, manager, SourceLocal, id, "old")
	if _, err := manager.SaveLocal(id, "new", "", ""); err != nil {
		t.Fatal(err)
	}
	manager.List(context.Background(), false)
	if name := manager.Pinned()[0].Name; name != "new" {
		t.Fatalf("name = %q", name)
	}
	again, err := Open(manager.path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if name := again.Pinned()[0].Name; name != "new" {
		t.Fatalf("saved name = %q", name)
	}
}

// Listing with nothing to update leaves the file alone: the picker lists often, and
// every window would otherwise rewrite the file each time.
func TestListingWithoutARenameDoesNotWrite(t *testing.T) {
	manager := newManager(t, nil)
	id, err := manager.SaveLocal("", "same", "", "x")
	if err != nil {
		t.Fatal(err)
	}
	pin(t, manager, SourceLocal, id, "same")
	before, err := os.Stat(manager.path)
	if err != nil {
		t.Fatal(err)
	}
	manager.List(context.Background(), false)
	after, err := os.Stat(manager.path)
	if err != nil {
		t.Fatal(err)
	}
	if !os.SameFile(before, after) {
		t.Fatal("the file was rewritten")
	}
}

func TestPinStoresNoSecret(t *testing.T) {
	manager := newManager(t, nil)
	id, err := manager.SaveLocal("", "Prod", "root", "se:cret-pin")
	if err != nil {
		t.Fatal(err)
	}
	pin(t, manager, SourceLocal, id, "Prod")
	manager.List(context.Background(), false)
	data, err := os.ReadFile(manager.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "se:cret") {
		t.Fatalf("the password reached the file: %s", data)
	}
	if !strings.Contains(string(data), `"pinned"`) {
		t.Fatalf("no pin saved: %s", data)
	}
}
