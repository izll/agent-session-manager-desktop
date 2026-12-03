package ideapi

import (
	"context"
	"encoding/json"
	"net"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// Written where the plugin looks, readable by the user alone (it holds the token),
// in the shape the plugin reads; gone when the instance ends.
func TestTheFileIsWrittenAndRemoved(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "ide")
	file, err := Write(dir, Info{PID: os.Getpid(), Port: 51873, Token: "secret", Version: "1.2.0", API: 1, Headless: true})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(file.Path) != strconv.Itoa(os.Getpid())+".json" {
		t.Fatalf("name %s", file.Path)
	}
	info, err := os.Stat(file.Path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
	var got map[string]any
	data, _ := os.ReadFile(file.Path)
	if err := json.Unmarshal(data, &got); err != nil || got["port"] != float64(51873) || got["token"] != "secret" ||
		got["pid"] != float64(os.Getpid()) || got["api"] != float64(1) || got["version"] != "1.2.0" || got["headless"] != true {
		t.Fatalf("content %s, %v", data, err)
	}
	if read, ok := Read(dir, os.Getpid()); !ok || read.Token != "secret" || !read.Headless {
		t.Fatalf("read back %+v, %v", read, ok)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 1 {
		t.Fatalf("left %d files; the temporary one stayed", len(entries))
	}
	file.Remove()
	if _, err := os.Stat(file.Path); !os.IsNotExist(err) {
		t.Fatal("left behind")
	}
	if _, ok := Read(dir, os.Getpid()); ok {
		t.Fatal("read a removed file")
	}
}

// Another instance's file is read by its PID only, and one that names another PID
// or no port is no instance's.
func TestReadTakesOnlyTheFileOfThatPID(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "42.json"), []byte(`{"pid":43,"port":1,"token":"x"}`), 0o600)
	os.WriteFile(filepath.Join(dir, "44.json"), []byte(`{"pid":44,"token":"x"}`), 0o600)
	os.WriteFile(filepath.Join(dir, "45.json"), []byte(`not json`), 0o600)
	for _, pid := range []int{42, 44, 45, 46} {
		if info, ok := Read(dir, pid); ok {
			t.Errorf("pid %d: read %+v", pid, info)
		}
	}
}

func TestTheFolderIsTheDesktopAppsConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", "/elsewhere")
	got, err := Folder()
	if err != nil || got != filepath.Join(home, ".config", "agent-session-manager-desktop", "ide") {
		t.Fatalf("got %s, %v", got, err)
	}
}

func portOf(t *testing.T, server *httptest.Server) int {
	t.Helper()
	return server.Listener.Addr().(*net.TCPAddr).Port
}

// Asking a headless instance to end: with its token, and a refusal said as one.
func TestRequestShutdown(t *testing.T) {
	backend := &fakeBackend{}
	server := serve(t, backend)
	if err := RequestShutdown(context.Background(), Info{Port: portOf(t, server), Token: "secret"}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(backend.calls, "|") != "shutdown" {
		t.Fatalf("calls: %v", backend.calls)
	}
	if err := RequestShutdown(context.Background(), Info{Port: portOf(t, server), Token: "wrong"}); err == nil {
		t.Fatal("a wrong token was taken")
	}
	refusing := serve(t, &fakeBackend{refuse: ErrNotHeadless})
	err := RequestShutdown(context.Background(), Info{Port: portOf(t, refusing), Token: "secret"})
	if err == nil || !strings.Contains(err.Error(), "not-headless") {
		t.Fatalf("a window agreed to end: %v", err)
	}
}
