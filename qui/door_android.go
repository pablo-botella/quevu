//go:build cgo

package qui

/*
#include <stdlib.h>

void qv_android_over(void);
*/
import "C"

import (
	"os"
	"strings"
	"time"
	_ "unsafe" // for go:linkname
)

// On Android nobody runs the program: the system opens a screen of it,
// and the program is a library that screen loads. So main is called from
// here, when the first screen is up, and goes on as anywhere else: it
// opens its tabs, calls Run, and Run returns when the window is over.

//go:linkname mainMain main.main
func mainMain()

// quevuAndroidMain starts the program. It is called once per process, on
// the thread of the window, and returns at once.
//
//export quevuAndroidMain
func quevuAndroidMain(files, cache, zone, args *C.char) {
	// The ones of the process are those of the system process it was split
	// from. These come from quevu-apk, and the first is the name.
	if os.Args = strings.Fields(C.GoString(args)); len(os.Args) == 0 {
		os.Args = []string{"quevu"}
	}
	// What a program finds anywhere else and Android does not give: a
	// folder of its own to stand in, another for what is temporary, and
	// the time of the place.
	home := C.GoString(files)
	os.Setenv("HOME", home)
	os.Setenv("TMPDIR", C.GoString(cache))
	os.Chdir(home)
	if loc, err := time.LoadLocation(C.GoString(zone)); err == nil {
		time.Local = loc
	}
	go func() {
		mainMain()
		// The end of main is the end of the program, but the screen goes
		// first: Android takes a process that dies under it for a crash.
		C.qv_android_over()
	}()
}

// On a phone there are no keys to speak of, and little room.
func init() {
	defaultTexts[TextPaused] = "Held. Play goes back to the live output"
	defaultTexts[TextPausedFull] = "Held: it fell behind. Play goes back to the live output"
	defaultTexts[TextHistoryOffer] = "This is the oldest recent output. There is a history"
	defaultTexts[TextFound] = "Found %[1]q at %[2]s. The arrows look for the next one"
	defaultTexts[TextFindHistory] = "No %[1]q in recent output (%[2]d lines). The history has not been searched"
	defaultTexts[TextFindMoreOlder] = "No %[1]q in %[2]d lines. The up arrow looks further back"
	defaultTexts[TextFindMoreNewer] = "No %[1]q in %[2]d lines. The down arrow keeps looking"
	defaultTexts[TextFindMoreOlderAt] = "No %[1]q in %[2]d lines, back to %[3]s. The up arrow looks further back"
	defaultTexts[TextFindMoreNewerAt] = "No %[1]q in %[2]d lines, up to %[3]s. The down arrow keeps looking"
}
