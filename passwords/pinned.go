package passwords

import "errors"

// Pinned passwords come first when one is picked, in the order the user set.
//
// A pin names an entry by its source and id, which stay put when the entry is
// renamed, and keeps its name only to be shown while the source is locked. It never
// holds a secret: it sits in the settings file, beside the own list's names.

// ErrPinnedChanged refuses a new order made from a list another window has changed
// since: saving it would drop the pins added there, or bring back the ones removed.
var ErrPinnedChanged = errors.New("error.passwordPinnedChanged")

// PinnedPassword is one pin.
type PinnedPassword struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	Name   string `json:"name"`
}

func (p PinnedPassword) is(source, id string) bool { return p.key() == pinKey{source, id} }

// Pinned returns the pins, in order, as saved by any window.
func (m *Manager) Pinned() []PinnedPassword {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = m.reload()
	return append([]PinnedPassword{}, m.cfg.Pinned...)
}

// Pin puts an entry at the end of the pinned ones. One pinned already keeps its place,
// so pinning it again from a stale list does not move it.
func (m *Manager) Pin(source, id, name string) error {
	if source == "" || id == "" {
		return ErrNotFound
	}
	return m.changeIf(func() (bool, error) {
		for i, pinned := range m.cfg.Pinned {
			if pinned.is(source, id) {
				changed := pinned.Name != name
				m.cfg.Pinned[i].Name = name
				return changed, nil
			}
		}
		m.cfg.Pinned = append(m.cfg.Pinned, PinnedPassword{Source: source, ID: id, Name: name})
		return true, nil
	})
}

// Unpin removes a pin. One not there is already what was asked for.
func (m *Manager) Unpin(source, id string) error {
	return m.changeIf(func() (bool, error) {
		return m.dropPins(func(pinned PinnedPassword) bool { return pinned.is(source, id) }), nil
	})
}

// ReorderPinned saves a new order of the same pins. Only the order is taken from it:
// the names stay those saved, which a listing keeps up to date.
func (m *Manager) ReorderPinned(order []PinnedPassword) error {
	return m.changeIf(func() (bool, error) {
		if len(order) != len(m.cfg.Pinned) {
			return false, ErrPinnedChanged
		}
		stored := make(map[pinKey]PinnedPassword, len(m.cfg.Pinned))
		for _, pinned := range m.cfg.Pinned {
			stored[pinned.key()] = pinned
		}
		reordered := make([]PinnedPassword, 0, len(order))
		for _, wanted := range order {
			key := wanted.key()
			pinned, found := stored[key]
			if !found {
				return false, ErrPinnedChanged
			}
			// Each once: a pin named twice would stand in for one left out.
			delete(stored, key)
			reordered = append(reordered, pinned)
		}
		m.cfg.Pinned = reordered
		return true, nil
	})
}

// dropPins removes the pins matching, and says whether there were any. Called with
// the settings being changed.
func (m *Manager) dropPins(match func(PinnedPassword) bool) bool {
	kept := m.cfg.Pinned[:0]
	for _, pinned := range m.cfg.Pinned {
		if !match(pinned) {
			kept = append(kept, pinned)
		}
	}
	dropped := len(kept) != len(m.cfg.Pinned)
	m.cfg.Pinned = kept
	return dropped
}

// pinKey is what tells pins apart: the name may change under the same entry.
type pinKey struct{ source, id string }

func (p PinnedPassword) key() pinKey { return pinKey{p.Source, p.ID} }

// followRenames brings the names of the pins up to the entries just listed, so a
// source locked later still shows the name the user knows. Nothing to update writes
// nothing: the picker lists often, from every window.
func (m *Manager) followRenames(entries []Entry) {
	names := make(map[pinKey]string, len(entries))
	for _, entry := range entries {
		names[pinKey{entry.Source, entry.ID}] = entry.Name
	}
	m.mu.Lock()
	stale := renamePins(append([]PinnedPassword(nil), m.cfg.Pinned...), names)
	m.mu.Unlock()
	if !stale {
		return
	}
	// Best effort: the list is shown either way, and the next one tries again.
	_ = m.changeIf(func() (bool, error) { return renamePins(m.cfg.Pinned, names), nil })
}

// renamePins gives each pin listed the name it is listed under, and says whether one
// changed.
func renamePins(pins []PinnedPassword, names map[pinKey]string) bool {
	changed := false
	for i, pinned := range pins {
		if name, listed := names[pinned.key()]; listed && name != pinned.Name {
			pins[i].Name = name
			changed = true
		}
	}
	return changed
}
