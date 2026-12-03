package main

import (
	_ "embed"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/izll/agent-session-manager-desktop/core/ideapi"
)

// The app words many of its refusals as translation keys, for the window to put into
// its language: "error.tabMoveFailed|no space". The IDE has no dictionary, so it is told
// in the window's own English — the same file, so the two cannot come apart.

//go:embed frontend/src/lib/i18n/locales/en.json
var englishLocale []byte

var englishTexts = sync.OnceValue(func() map[string]string {
	texts := map[string]string{}
	// A file that cannot be read leaves the keys as they are; the tests read it too.
	_ = json.Unmarshal(englishLocale, &texts)
	return texts
})

// ideText is what the window would show for a key with its values, or text itself when
// it is no key.
func ideText(text string) string {
	key, rest, _ := strings.Cut(text, "|")
	sentence, known := englishTexts()[key]
	if !strings.HasPrefix(key, "error.") || !known {
		return text
	}
	if rest != "" {
		for i, value := range strings.Split(rest, "|") {
			sentence = strings.ReplaceAll(sentence, "{"+strconv.Itoa(i)+"}", value)
		}
	}
	return sentence
}

// refusalStatus is what a refusal is answered with where it is not simply in the way of
// what was asked, 409: a server that could not be used, something gone, something that can
// never be done.
var refusalStatus = map[string]int{
	"error.checkpointNotFound":         http.StatusNotFound,
	"error.checkpointsNotRepository":   http.StatusBadRequest,
	"error.checkpointsRemote":          http.StatusBadRequest,
	"error.couldNotReachServer":        http.StatusBadGateway,
	"error.couldNotSetUpServer":        http.StatusBadGateway,
	"error.couldNotStartHelper":        http.StatusBadGateway,
	"error.couldNotStartRemoteSession": http.StatusBadGateway,
	"error.serverNotChecked":           http.StatusBadGateway,
	"error.serverNotConnected":         http.StatusBadGateway,
	"error.sessionNoPath":              http.StatusBadRequest,
	"error.tabNeedsWorkDirOnServer":    http.StatusBadRequest,
}

// ideRefusal turns an error the app worded for its window into a refusal in words: it
// says what is in the way, not that something broke. Any other error stays as it is.
func ideRefusal(err error) error {
	if err == nil || !strings.HasPrefix(err.Error(), "error.") {
		return err
	}
	// A failed undo is joined on a line of its own, which may be worded the same way.
	lines := strings.Split(strings.TrimSpace(err.Error()), "\n")
	key, _, _ := strings.Cut(lines[0], "|")
	for i := range lines {
		lines[i] = ideText(lines[i])
	}
	status, special := refusalStatus[key]
	if !special {
		status = http.StatusConflict
	}
	return ideapi.Refusal{Status: status, Message: strings.Join(lines, "\n")}
}
