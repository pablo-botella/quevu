//go:build cgo

// Package testguest is a guest for the tests of the window: an edit box
// and a button, and a record of everything it was told. It is a package of
// its own, as any guest is, so the tests also show that the contract holds
// between two cgo packages.
package testguest

/*
#cgo CFLAGS: -Wall
#cgo LDFLAGS: -landroid
#include <stdlib.h>
#include "testguest_android.h"
*/
import "C"

import "unsafe"

// Guest is one guest, with what it was told.
type Guest struct{ c *C.tg_guest }

// New returns a guest whose creation returns code.
func New(code int) *Guest { return &Guest{c: C.tg_new(C.int32_t(code))} }

// Table is what OpenHost takes.
func (g *Guest) Table() unsafe.Pointer { return unsafe.Pointer(C.tg_table(g.c)) }

// What a guest can be told to do.
type Act int

const (
	Nothing   Act = C.TG_NOTHING
	Burst     Act = C.TG_SEND   // sends Numbers events at once, with the bytes of 0, 1, 2...
	Wait      Act = C.TG_WAIT   // is not over until Release
	Nobody    Act = C.TG_NOBODY // asks for a screen that nobody has
	Ask       Act = C.TG_ASK    // opens the picker of files, and is over when that is
	Type      Act = C.TG_TYPE   // writes in the box
	Look      Act = C.TG_LOOK   // sees whether what it wrote is there, and where
	Remake    Act = C.TG_REMAKE
	Back      Act = C.TG_BACK
	Landscape Act = C.TG_LANDSCAPE
	Portrait  Act = C.TG_PORTRAIT
	Night     Act = C.TG_NIGHT
	Day       Act = C.TG_DAY
)

// Do is the function and the context of a call that does something. Only
// one can be on its way at a time.
func (g *Guest) Do(a Act) (fn, ctx unsafe.Pointer) {
	g.c.what = C.int32_t(a)
	return C.tg_do_fn(), unsafe.Pointer(g.c)
}

// What a guest sends: Created from its creation, Destroyed from its end.
const (
	Created   = C.TG_CREATED
	Destroyed = C.TG_DESTROYED
	Number    = C.TG_NUMBER
	Numbers   = C.TG_BURST
)

// Release ends the call that waits.
func (g *Guest) Release() { C.tg_release(g.c) }

// PressNow and RemakeNow are for a guest whose call waits. No other call
// runs then, a Hand neither, so the thread of the window does them from its
// loop, as it does Release: the user presses what says a text, as a tab in
// the row, or the system makes the screen again. Seen tells how many things
// were pressed.
func (g *Guest) PressNow(text string) {
	s := C.CString(text)
	defer C.free(unsafe.Pointer(s))
	C.tg_press_now(g.c, s)
}

func (g *Guest) RemakeNow() { C.tg_remake_now(g.c) }

// TakeKeys makes the guest use the keys it is offered, or let them pass.
func (g *Guest) TakeKeys(on bool) {
	v := C.int32_t(0)
	if on {
		v = 1
	}
	C.tg_take_keys(g.c, v)
}

// Seen is what the guest has been told so far.
type Seen struct {
	Creates, Destroys, Shows, Focuses, Styles, Keys int
	Visible                                         bool
	Width, Height, LastFocus, LastKey               int
	Calls                                           int
	Waiting                                         bool
	Answers, Result                                 int
	Chosen                                          bool // the answer names a file
	Opened, Typed, InPlace, Focused, OneThread      bool
	Pressed                                         int // by PressNow
}

// Seen reads the record.
func (g *Guest) Seen() Seen {
	s := C.tg_read(g.c)
	return Seen{
		Creates: int(s.creates), Destroys: int(s.destroys), Shows: int(s.shows),
		Focuses: int(s.focuses), Styles: int(s.styles), Keys: int(s.keys),
		Visible: s.visible != 0, Width: int(s.w), Height: int(s.h),
		LastFocus: int(s.last_focus), LastKey: int(s.last_key),
		Calls: int(s.calls), Waiting: s.waiting != 0, Answers: int(s.answers), Result: int(s.result), Chosen: s.chosen != 0,
		Opened: s.opened != 0, Typed: s.typed != 0, InPlace: s.in_place != 0, Focused: s.focused != 0,
		OneThread: s.strays == 0, Pressed: int(s.pressed),
	}
}

// Free frees the guest, once its tab is over.
func (g *Guest) Free() { C.tg_free(g.c) }

// API is the version of Android, by its number.
func API() int { return int(C.tg_api()) }
