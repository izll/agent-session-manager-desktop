package dictation

/*
#cgo LDFLAGS: -ldl
#define _GNU_SOURCE
#include <dlfcn.h>
#include <stddef.h>

// XkbGetMap, answering without a display that there is no map.
//
// The hotkey library (gohook) asks for the keyboard's map in a constructor, which runs when
// the program is loaded, before main: without a display Xlib then follows a null pointer, and
// the program is gone before it can tell anyone — a headless one included, which has no use
// for hotkeys. The library takes a missing map for what it is.
//
// The program's own definition comes before libX11's. With a display it is libX11's that
// answers. Declared without Xlib's headers: pointers and an unsigned int are all it passes on.
void *XkbGetMap(void *display, unsigned int which, unsigned int device) {
	static void *(*real)(void *, unsigned int, unsigned int);
	if (display == NULL) {
		return NULL;
	}
	if (real == NULL) {
		real = (void *(*)(void *, unsigned int, unsigned int))dlsym(RTLD_NEXT, "XkbGetMap");
	}
	return real == NULL ? NULL : real(display, which, device);
}
*/
import "C"
