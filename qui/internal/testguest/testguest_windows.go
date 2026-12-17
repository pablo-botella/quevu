//go:build cgo

// Package testguest is a guest for the tests of the window: an edit box
// and a button in a container, and a record of everything it was told. It
// is a package of its own, as any guest is, so the tests also show that
// the contract holds between two cgo packages.
package testguest

/*
#cgo CFLAGS: -Wall -DUNICODE -D_UNICODE -D_WIN32_WINNT=0x0A00 -DWINVER=0x0A00
#cgo LDFLAGS: -luser32 -lgdi32
#include <stdlib.h>
#include "testguest.h"
*/
import "C"

import "unsafe"

// Guest is one guest, with what it was told.
type Guest struct{ c *C.tg_guest }

// New returns a guest whose creation returns code and, if loop is true,
// runs a message loop until Release.
func New(code int, loop bool) *Guest {
	l := C.int(0)
	if loop {
		l = 1
	}
	return &Guest{c: C.tg_new(C.int32_t(code), l)}
}

// Table is what OpenHost takes.
func (g *Guest) Table() unsafe.Pointer { return unsafe.Pointer(C.tg_table(g.c)) }

// Ctx is what the functions of the guest, and Loop, are given.
func (g *Guest) Ctx() unsafe.Pointer { return unsafe.Pointer(g.c) }

// Nothing is a call that returns at once; Loop one that runs a message
// loop until Release.
func Nothing() unsafe.Pointer { return C.tg_nothing_fn() }
func Loop() unsafe.Pointer    { return C.tg_loop_fn() }

// Burst is a call that makes the guest send Numbers events at once, with
// op Number and the bytes of 0, 1, 2...
func Burst() unsafe.Pointer { return C.tg_burst_fn() }

// What a guest sends: Created from its creation, Destroyed from its end.
const (
	Created   = C.TG_CREATED
	Destroyed = C.TG_DESTROYED
	Number    = C.TG_NUMBER
	Numbers   = C.TG_BURST
)

// Release ends the message loop that is running, or the next one.
func (g *Guest) Release() { C.tg_release(g.c) }

// TakeKeys makes the guest use the keys it is offered, or let them pass.
func (g *Guest) TakeKeys(on bool) {
	v := C.LONG(0)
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
	Looping                                         bool
	Calls                                           int
	OneThread                                       bool
	Edit, Button                                    uintptr
}

// Seen reads the record.
func (g *Guest) Seen() Seen {
	s := C.tg_read(g.c)
	return Seen{
		Creates: int(s.creates), Destroys: int(s.destroys), Shows: int(s.shows),
		Focuses: int(s.focuses), Styles: int(s.styles), Keys: int(s.keys),
		Visible: s.visible != 0, Width: int(s.w), Height: int(s.h),
		LastFocus: int(s.last_focus), LastKey: int(s.last_key),
		Looping: s.looping != 0, Calls: int(s.calls), OneThread: s.strays == 0,
		Edit: uintptr(unsafe.Pointer(s.edit)), Button: uintptr(unsafe.Pointer(s.button)),
	}
}

// Focused is the control with the keyboard on the thread of the window.
func (g *Guest) Focused() uintptr { return uintptr(unsafe.Pointer(C.tg_focused(g.c))) }

// Free frees the guest, once its tab is over.
func (g *Guest) Free() { C.tg_free(g.c) }
