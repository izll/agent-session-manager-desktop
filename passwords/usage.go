package passwords

import (
	"errors"
	"time"
)

// How the passwords that are not pinned are ordered, and what that needs.
//
// A use is recorded when a password reached a tab: by source and id, when last and
// how often. Like a pin it never holds a secret, and it sits in the settings file
// beside the pins, with the sort mode and the order of the sources.

// Sort modes. Alphabetical is the default: nothing changes until one is chosen.
const (
	SortAlpha    = "alpha"
	SortRecent   = "recent"
	SortFrequent = "frequent"
	SortSource   = "source"
)

// maxUsage bounds the uses kept; past it the one used longest ago goes.
const maxUsage = 2000

var (
	ErrSortMode    = errors.New("error.passwordSortMode")
	ErrSourceOrder = errors.New("error.passwordSourceOrder")
)

// PasswordUse is how one entry has been used.
type PasswordUse struct {
	Source string `json:"source"`
	ID     string `json:"id"`
	// Last is in RFC 3339, in UTC, so that it also sorts as text.
	Last  string `json:"last"`
	Count int    `json:"count"`
}

func validSortMode(mode string) bool {
	switch mode {
	case SortAlpha, SortRecent, SortFrequent, SortSource:
		return true
	}
	return false
}

// RecordUse counts a use of an entry at the time given. An earlier time than the
// one saved, from a window that saved later, leaves the latest in place.
func (m *Manager) RecordUse(source, id string, at time.Time) error {
	if source == "" || id == "" {
		return ErrNotFound
	}
	stamp := at.UTC().Format(time.RFC3339)
	return m.change(func() {
		for i, use := range m.cfg.Usage {
			if use.Source == source && use.ID == id {
				m.cfg.Usage[i].Count++
				if usedAt(use).Before(at) {
					m.cfg.Usage[i].Last = stamp
				}
				return
			}
		}
		if len(m.cfg.Usage) >= maxUsage {
			m.dropLeastRecentlyUsed(len(m.cfg.Usage) - maxUsage + 1)
		}
		m.cfg.Usage = append(m.cfg.Usage, PasswordUse{Source: source, ID: id, Last: stamp, Count: 1})
	})
}

// usedAt reads a use's time; one that cannot be read counts as never.
func usedAt(use PasswordUse) time.Time {
	at, err := time.Parse(time.RFC3339, use.Last)
	if err != nil {
		return time.Time{}
	}
	return at
}

// dropLeastRecentlyUsed removes the n uses made longest ago. Called with the settings
// being changed.
func (m *Manager) dropLeastRecentlyUsed(n int) {
	for ; n > 0 && len(m.cfg.Usage) > 0; n-- {
		oldest := 0
		for i, use := range m.cfg.Usage {
			if usedAt(use).Before(usedAt(m.cfg.Usage[oldest])) {
				oldest = i
			}
		}
		m.cfg.Usage = append(m.cfg.Usage[:oldest], m.cfg.Usage[oldest+1:]...)
	}
}

// dropUsage removes the uses matching. Called with the settings being changed.
func (m *Manager) dropUsage(match func(PasswordUse) bool) {
	kept := m.cfg.Usage[:0]
	for _, use := range m.cfg.Usage {
		if !match(use) {
			kept = append(kept, use)
		}
	}
	m.cfg.Usage = kept
}

// forgetSource drops what is kept about a source that is gone: its pins, its uses
// and its place in the order. Called with the settings being changed.
func (m *Manager) forgetSource(source string) {
	m.dropPins(func(pinned PinnedPassword) bool { return pinned.Source == source })
	m.dropUsage(func(use PasswordUse) bool { return use.Source == source })
	kept := m.cfg.SourceOrder[:0]
	for _, each := range m.cfg.SourceOrder {
		if each != source {
			kept = append(kept, each)
		}
	}
	m.cfg.SourceOrder = kept
}

// Usage returns the uses as saved by any window.
func (m *Manager) Usage() []PasswordUse {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = m.reload()
	return append([]PasswordUse{}, m.cfg.Usage...)
}

// SortMode is how the entries not pinned are ordered; alphabetical unless one known
// was set.
func (m *Manager) SortMode() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = m.reload()
	if validSortMode(m.cfg.SortMode) {
		return m.cfg.SortMode
	}
	return SortAlpha
}

// SetSortMode saves how the entries not pinned are ordered.
func (m *Manager) SetSortMode(mode string) error {
	if !validSortMode(mode) {
		return ErrSortMode
	}
	return m.changeIf(func() (bool, error) {
		changed := m.cfg.SortMode != mode
		m.cfg.SortMode = mode
		return changed, nil
	})
}

// SourceOrder is the order of the sources when sorted by source. A source not in it
// goes after those that are.
func (m *Manager) SourceOrder() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	_ = m.reload()
	return append([]string{}, m.cfg.SourceOrder...)
}

// SetSourceOrder saves the order of the sources. Each once: a source named twice
// would have two places.
func (m *Manager) SetSourceOrder(order []string) error {
	seen := make(map[string]bool, len(order))
	for _, source := range order {
		if source == "" || seen[source] {
			return ErrSourceOrder
		}
		seen[source] = true
	}
	return m.change(func() {
		m.cfg.SourceOrder = append([]string(nil), order...)
	})
}
