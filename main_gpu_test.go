package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/options/linux"
)

// An explicit ASMGR_GPU must never be overwritten by the fallback: the user
// (or a launcher script) chose it deliberately.
func TestGpuFallbackRespectsExplicitChoice(t *testing.T) {
	t.Setenv("ASMGR_GPU", "always")
	t.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "")

	applyGpuFallback()

	if got := os.Getenv("ASMGR_GPU"); got != "always" {
		t.Fatalf("ASMGR_GPU = %q, want it left as \"always\"", got)
	}
	if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "1" {
		t.Fatal("fallback disabled the DMABUF renderer despite an explicit choice")
	}
}

func TestGpuFallbackSkipsNonLinuxPlatforms(t *testing.T) {
	t.Setenv("ASMGR_GPU", "")
	t.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "")

	// A non-Linux startup must not launch a second Wails application merely to
	// probe Linux's GBM/EGL stack.
	applyGpuFallbackForOS("windows")
	applyGpuFallbackForOS("darwin")

	if got := os.Getenv("ASMGR_GPU"); got != "" {
		t.Fatalf("non-Linux fallback changed ASMGR_GPU to %q", got)
	}
	if got := os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER"); got != "" {
		t.Fatalf("non-Linux fallback changed WebKitGTK environment to %q", got)
	}
}

// A probe that can't run (here: the test binary has no probe dispatch path and
// is detected before re-execution) must leave the rendering default alone
// rather than wrongly declaring the GPU broken and downgrading everyone to
// software rendering.
func TestGpuFallbackKeepsDefaultWhenProbeCannotRun(t *testing.T) {
	t.Setenv("ASMGR_GPU", "")
	t.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "")
	fakeGpuDevices(t, "/dev/dri/renderD128")

	applyGpuFallback()

	if got := os.Getenv("ASMGR_GPU"); got != "" {
		t.Fatalf("ASMGR_GPU = %q, want it left empty when the probe is inconclusive", got)
	}
}

func TestGpuPolicyFromEnv(t *testing.T) {
	cases := map[string]string{
		"never": "never", "off": "never", "software": "never",
		"always": "always", "force": "always",
		"": "ondemand", "garbage": "ondemand", "  Always  ": "always",
	}
	for in, want := range cases {
		t.Setenv("ASMGR_GPU", in)
		got := gpuPolicyFromEnv()
		var name string
		switch got {
		case linux.WebviewGpuPolicyAlways:
			name = "always"
		case linux.WebviewGpuPolicyOnDemand:
			name = "ondemand"
		case linux.WebviewGpuPolicyNever:
			name = "never"
		}
		if name != want {
			t.Errorf("ASMGR_GPU=%q → %s, want %s", in, name, want)
		}
	}
}

// fakeGpuDevices makes the device search find only the given paths.
func fakeGpuDevices(t *testing.T, present ...string) {
	t.Helper()
	old := gpuDeviceGlob
	gpuDeviceGlob = func(pattern string) ([]string, error) {
		var found []string
		for _, path := range present {
			if ok, _ := filepath.Match(pattern, path); ok {
				found = append(found, path)
			}
		}
		return found, nil
	}
	t.Cleanup(func() { gpuDeviceGlob = old })
}

// A machine with nothing that renders — a VM without 3D, like Hyper-V's
// hyperv_drm, which only drives the display — gets OpenGL from llvmpipe, on the
// CPU. Measured there: the web process at 107% of a core with compositing on,
// 33% with it off.
func TestSoftwareOnlyGLIsToldByItsDevices(t *testing.T) {
	for _, tc := range []struct {
		name    string
		devices []string
		want    bool
	}{
		{"a display-only VM", []string{"/dev/dri/card1"}, true},
		{"nothing at all", nil, true},
		{"Intel or AMD, or a VM with 3D", []string{"/dev/dri/card0", "/dev/dri/renderD128"}, false},
		{"NVIDIA without a render node", []string{"/dev/nvidia0", "/dev/nvidiactl"}, false},
	} {
		fakeGpuDevices(t, tc.devices...)
		if got := softwareOnlyGL(); got != tc.want {
			t.Errorf("%s: softwareOnlyGL() = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// There it starts on the software path straight away, without the probe.
func TestGpuFallbackGoesSoftwareWithoutARenderingDevice(t *testing.T) {
	t.Setenv("ASMGR_GPU", "")
	t.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "")
	t.Setenv("WEBKIT_DISABLE_COMPOSITING_MODE", "")
	fakeGpuDevices(t, "/dev/dri/card1")

	applyGpuFallbackForOS("linux")

	if got := os.Getenv("ASMGR_GPU"); got != "never" {
		t.Fatalf("ASMGR_GPU = %q, want never", got)
	}
	if os.Getenv("WEBKIT_DISABLE_COMPOSITING_MODE") != "1" || os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") != "1" {
		t.Fatal("compositing and the DMABUF renderer were left on")
	}
}
