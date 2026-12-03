package dictation

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// Without a display — over SSH, in a service, on Wayland alone — the program has to get as
// far as main. The hotkey library reads the keyboard when it is loaded, before anything
// here can decide not to, and did so through a display it did not have. This test's own
// binary has the library in it.
func TestTheProgramStartsWithoutADisplay(t *testing.T) {
	if os.Getenv("ASMGR_NO_DISPLAY_CHILD") != "" {
		return
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(self, "-test.run", "^TestTheProgramStartsWithoutADisplay$")
	cmd.Env = []string{"ASMGR_NO_DISPLAY_CHILD=1", "HOME=" + t.TempDir(), "PATH=" + os.Getenv("PATH")}
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "LD_LIBRARY_PATH=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
}
