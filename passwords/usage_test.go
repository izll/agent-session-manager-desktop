package passwords

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"
)

func recordUse(t *testing.T, manager *Manager, source, id string, at time.Time) {
	t.Helper()
	if err := manager.RecordUse(source, id, at); err != nil {
		t.Fatal(err)
	}
}

func usageOf(manager *Manager, source, id string) (PasswordUse, bool) {
	for _, use := range manager.Usage() {
		if use.Source == source && use.ID == id {
			return use, true
		}
	}
	return PasswordUse{}, false
}

func TestRecordUseCountsAndKeepsTheLatest(t *testing.T) {
	manager := newManager(t, nil)
	first := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	later := first.Add(48 * time.Hour)
	recordUse(t, manager, SourceLocal, "a", first)
	recordUse(t, manager, SourceLocal, "a", later)
	// Out of order, as two windows can save: the latest stays the latest.
	recordUse(t, manager, SourceLocal, "a", first.Add(time.Hour))
	// The same id in another source is another entry.
	recordUse(t, manager, SourceKeePassXC, "a", first)
	again, err := Open(manager.path, nil)
	if err != nil {
		t.Fatal(err)
	}
	use, found := usageOf(again, SourceLocal, "a")
	if !found || use.Count != 3 || use.Last != later.Format(time.RFC3339) {
		t.Fatalf("use = %+v (found %v)", use, found)
	}
	other, found := usageOf(again, SourceKeePassXC, "a")
	if !found || other.Count != 1 {
		t.Fatalf("other = %+v", other)
	}
	if err := manager.RecordUse("", "a", first); err == nil {
		t.Fatal("recorded without a source")
	}
	if err := manager.RecordUse(SourceLocal, "", first); err == nil {
		t.Fatal("recorded without an id")
	}
}

// The 2001st distinct entry drops the one used longest ago, not the newest.
func TestUsageIsCapped(t *testing.T) {
	manager := newManager(t, nil)
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// Written at once: two thousand saves would only make the test slow.
	err := manager.change(func() {
		for i := 0; i < maxUsage; i++ {
			at := start.Add(time.Duration(i+1) * time.Minute)
			if i == 7 {
				at = start // the oldest, though not the first
			}
			manager.cfg.Usage = append(manager.cfg.Usage, PasswordUse{Source: SourceLocal, ID: fmt.Sprint(i), Last: at.Format(time.RFC3339), Count: 1})
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	recordUse(t, manager, SourceLocal, "new", start.Add(365*24*time.Hour))
	usage := manager.Usage()
	if len(usage) != maxUsage {
		t.Fatalf("len = %d", len(usage))
	}
	if _, found := usageOf(manager, SourceLocal, "7"); found {
		t.Fatal("the least recently used was kept")
	}
	for _, id := range []string{"0", "8", fmt.Sprint(maxUsage - 1), "new"} {
		if _, found := usageOf(manager, SourceLocal, id); !found {
			t.Fatalf("%s was dropped", id)
		}
	}
	// One already there is counted, nothing dropped.
	recordUse(t, manager, SourceLocal, "0", start.Add(400*24*time.Hour))
	if len(manager.Usage()) != maxUsage {
		t.Fatalf("len = %d", len(manager.Usage()))
	}
}

func TestSortModeDefaultsAndRejectsUnknown(t *testing.T) {
	manager := newManager(t, nil)
	if mode := manager.SortMode(); mode != SortAlpha {
		t.Fatalf("default = %q", mode)
	}
	for _, mode := range []string{SortRecent, SortFrequent, SortSource, SortAlpha} {
		if err := manager.SetSortMode(mode); err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		again, err := Open(manager.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := again.SortMode(); got != mode {
			t.Fatalf("saved %q, read %q", mode, got)
		}
	}
	if err := manager.SetSortMode(SortRecent); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"", "random", "ALPHA"} {
		if err := manager.SetSortMode(mode); !errors.Is(err, ErrSortMode) {
			t.Fatalf("%q: err = %v", mode, err)
		}
	}
	if got := manager.SortMode(); got != SortRecent {
		t.Fatalf("a refused mode changed it to %q", got)
	}
	// One written by a later version reads as the default.
	if err := manager.change(func() { manager.cfg.SortMode = "future" }); err != nil {
		t.Fatal(err)
	}
	if got := manager.SortMode(); got != SortAlpha {
		t.Fatalf("unknown read as %q", got)
	}
}

func TestSourceOrderRejectsDuplicates(t *testing.T) {
	manager := newManager(t, nil)
	if got := manager.SourceOrder(); len(got) != 0 {
		t.Fatalf("default = %v", got)
	}
	order := []string{SourceKeePassXC, "bitwarden:work", SourceLocal}
	if err := manager.SetSourceOrder(order); err != nil {
		t.Fatal(err)
	}
	again, err := Open(manager.path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.SourceOrder(); !reflect.DeepEqual(got, order) {
		t.Fatalf("order = %v", got)
	}
	for name, bad := range map[string][]string{
		"twice": {SourceLocal, SourceKeePassXC, SourceLocal},
		"empty": {SourceLocal, ""},
	} {
		if err := manager.SetSourceOrder(bad); !errors.Is(err, ErrSourceOrder) {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	if got := manager.SourceOrder(); !reflect.DeepEqual(got, order) {
		t.Fatalf("a refused order was saved: %v", got)
	}
	if err := manager.SetSourceOrder(nil); err != nil {
		t.Fatal(err)
	}
	if got := manager.SourceOrder(); len(got) != 0 {
		t.Fatalf("cleared = %v", got)
	}
}

// As with the pins: what is gone leaves nothing behind that names it.
func TestDeletingDropsUsage(t *testing.T) {
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	t.Run("local entry", func(t *testing.T) {
		manager := newManager(t, nil)
		id, err := manager.SaveLocal("", "Prod", "", "x")
		if err != nil {
			t.Fatal(err)
		}
		recordUse(t, manager, SourceLocal, id, at)
		recordUse(t, manager, SourceKeePassXC, id, at)
		if err := manager.DeleteLocal(id); err != nil {
			t.Fatal(err)
		}
		if _, found := usageOf(manager, SourceLocal, id); found {
			t.Fatal("usage kept")
		}
		if _, found := usageOf(manager, SourceKeePassXC, id); !found {
			t.Fatal("another source's usage was dropped")
		}
	})
	t.Run("custom source", func(t *testing.T) {
		manager := newManager(t, nil)
		gone, err := manager.SaveCustom("", "Gone", "pass ls", "pass show {name}")
		if err != nil {
			t.Fatal(err)
		}
		recordUse(t, manager, customSourcePrefix+gone, "one", at)
		recordUse(t, manager, SourceLocal, "two", at)
		if err := manager.SetSourceOrder([]string{customSourcePrefix + gone, SourceLocal}); err != nil {
			t.Fatal(err)
		}
		if err := manager.DeleteCustom(gone); err != nil {
			t.Fatal(err)
		}
		if _, found := usageOf(manager, customSourcePrefix+gone, "one"); found {
			t.Fatal("usage kept")
		}
		if _, found := usageOf(manager, SourceLocal, "two"); !found {
			t.Fatal("another source's usage was dropped")
		}
		if got := manager.SourceOrder(); !reflect.DeepEqual(got, []string{SourceLocal}) {
			t.Fatalf("order = %v", got)
		}
	})
	t.Run("bitwarden account", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())
		manager := newManager(t, (&fakeBW{}).run)
		gone := bitwardenSource(t, manager)
		other := bitwardenSource(t, manager)
		recordUse(t, manager, gone, "one", at)
		recordUse(t, manager, other, "two", at)
		if err := manager.SetSourceOrder([]string{other, gone}); err != nil {
			t.Fatal(err)
		}
		if err := manager.DeleteBitwardenAccount(context.Background(), strings.TrimPrefix(gone, bitwardenSourcePrefix)); err != nil {
			t.Fatal(err)
		}
		if _, found := usageOf(manager, gone, "one"); found {
			t.Fatal("usage kept")
		}
		if _, found := usageOf(manager, other, "two"); !found {
			t.Fatal("another account's usage was dropped")
		}
		if got := manager.SourceOrder(); !reflect.DeepEqual(got, []string{other}) {
			t.Fatalf("order = %v", got)
		}
	})
}

func TestUsageStoresNoSecret(t *testing.T) {
	manager := newManager(t, nil)
	id, err := manager.SaveLocal("", "Prod", "root", "se:cret-use")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Secret(context.Background(), SourceLocal, id); err != nil {
		t.Fatal(err)
	}
	recordUse(t, manager, SourceLocal, id, time.Now())
	if err := manager.SetSortMode(SortFrequent); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(manager.path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "se:cret") {
		t.Fatalf("the password reached the file: %s", data)
	}
	if !strings.Contains(string(data), `"usage"`) || !strings.Contains(string(data), `"sort_mode"`) {
		t.Fatalf("not saved: %s", data)
	}
}
