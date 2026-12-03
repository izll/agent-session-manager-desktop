package main

import (
	"github.com/izll/agent-session-manager-desktop/core/tabmodel"
)

// Which model a tab's agent uses, for the status bar. The reading lives in
// core/tabmodel, so a headless daemon gives the same answer.

// TabModel is a tab's model, as far as its log tells. A defined type rather
// than an alias, so the bindings keep calling it main.TabModel (see core/view).
type TabModel tabmodel.Model

// GetTabModel reads the model of one tab's agent.
func (a *App) GetTabModel(sessionID string, windowIdx int) TabModel {
	return TabModel(tabmodel.ForTab(a.storage, sessionID, windowIdx))
}

// normalStatusModelDisplay keeps the setting to what the status bar knows; anything
// else is the default, highlighted, stored as empty.
func normalStatusModelDisplay(mode string) string {
	switch mode {
	case "plain", "off":
		return mode
	}
	return ""
}
