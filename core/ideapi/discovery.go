package ideapi

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// How a client finds the server: a file per running instance, named by its PID, in
// the desktop app's config folder.

// Info is what a discovery file holds; the token makes it the user's alone to read.
type Info struct {
	PID     int    `json:"pid"`
	Port    int    `json:"port"`
	Token   string `json:"token"`
	Version string `json:"version"`
	API     int    `json:"api"`
	// Headless: started with --serve, no window. Such an instance gives the
	// project up to a window started after it (POST /v1/shutdown).
	Headless bool `json:"headless"`
}

// File is a written discovery file.
type File struct{ Path string }

// Folder is where instances write their files: beside the desktop app's storage,
// which is ~/.config/agent-session-manager-desktop on every system, macOS
// included, whatever XDG_CONFIG_HOME says (session.NewStorage).
func Folder() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "agent-session-manager-desktop", "ide"), nil
}

// Write writes info as <pid>.json in dir, readable by the user alone.
func Write(dir string, info Info) (File, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return File{}, err
	}
	data, err := json.Marshal(info)
	if err != nil {
		return File{}, err
	}
	path := filepath.Join(dir, strconv.Itoa(info.PID)+".json")
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return File{}, err
	}
	// Whole or not at all: a client never reads half a file.
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return File{}, err
	}
	return File{Path: path}, nil
}

// Remove takes the file away, on the instance's way out.
func (f File) Remove() {
	if f.Path != "" {
		os.Remove(f.Path)
	}
}

// Read reads the file of the instance with pid. Whether that process is alive
// is the caller's to know — the project lock it holds says so.
func Read(dir string, pid int) (Info, bool) {
	data, err := os.ReadFile(filepath.Join(dir, strconv.Itoa(pid)+".json"))
	if err != nil {
		return Info{}, false
	}
	var info Info
	if json.Unmarshal(data, &info) != nil || info.PID != pid || info.Port <= 0 {
		return Info{}, false
	}
	return info, true
}

// RequestShutdown asks the instance info describes to end. Only a headless one
// agrees; it answers first and ends after.
func RequestShutdown(ctx context.Context, info Info) error {
	url := "http://127.0.0.1:" + strconv.Itoa(info.Port) + "/v1/shutdown"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+info.Token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusNoContent {
		var body struct{ Error string }
		_ = json.NewDecoder(res.Body).Decode(&body)
		return fmt.Errorf("shutdown refused: %d %s", res.StatusCode, body.Error)
	}
	return nil
}
