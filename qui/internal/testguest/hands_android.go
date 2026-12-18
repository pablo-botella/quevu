//go:build cgo

package testguest

/*
#include <stdlib.h>
#include "hands_android.h"
*/
import "C"

import "unsafe"

// A Hand is something a user can do, or see, on the screen.
type Hand struct {
	fn     unsafe.Pointer
	Text   string // what to press, or to write
	Number int    // which line of those in sight, how many pixels, or a moment
}

// Screen reads every text in sight, one in each line, the windows on top
// first; after it, [x] or [ ] for a box, [off] for what is disabled and
// [sel] for a button that is selected, like the tab in front. Press presses what says a text, in any window; with Down and Up
// the finger stays there for a while, and Where is its left, its top, its
// width and its height. The rest are for a console: Write writes in its
// box, and Enter is the key to search; Date(20010203) and Clock(405) choose
// in the dialogs of the range; Pick keeps the finger on a line, Tap taps
// on it, and Drag moves them, never by more than a screen. Clip reads what
// was copied, and Word a word of the system as the device says it, by its
// name there ("ok", "cancel", "selectAll"): the dialogs of the system and
// what the console takes from it are in the language of the device.
func Screen() Hand           { return Hand{fn: C.tg_screen_fn()} }
func Press(text string) Hand { return Hand{fn: C.tg_press_fn(), Text: text} }
func Write(text string) Hand { return Hand{fn: C.tg_write_fn(), Text: text} }
func Enter() Hand            { return Hand{fn: C.tg_enter_fn()} }
func Pick(line int) Hand     { return Hand{fn: C.tg_pick_fn(), Number: line} }
func Tap(line int) Hand      { return Hand{fn: C.tg_tap_fn(), Number: line} }
func Drag(pixels int) Hand   { return Hand{fn: C.tg_drag_fn(), Number: pixels} }
func Clip() Hand             { return Hand{fn: C.tg_clip_fn()} }
func Word(name string) Hand  { return Hand{fn: C.tg_word_fn(), Text: name} }
func Down(text string) Hand  { return Hand{fn: C.tg_down_fn(), Text: text} }
func Up() Hand               { return Hand{fn: C.tg_up_fn()} }
func Where(text string) Hand { return Hand{fn: C.tg_where_fn(), Text: text} }
func Date(day int) Hand      { return Hand{fn: C.tg_day_fn(), Number: day} }
func Clock(hour int) Hand    { return Hand{fn: C.tg_hour_fn(), Number: hour} }

// With does it: call is the Call of the window. It says whether there was
// something to do it to, and what was read.
func (h Hand) With(call func(fn, ctx unsafe.Pointer) error) (done bool, seen string, err error) {
	c := (*C.tg_hand)(C.calloc(1, C.sizeof_tg_hand))
	c.text = C.CString(h.Text)
	c.number = C.int32_t(h.Number)
	defer func() {
		C.free(unsafe.Pointer(c.text))
		C.free(unsafe.Pointer(c.seen))
		C.free(unsafe.Pointer(c))
	}()
	if err := call(h.fn, unsafe.Pointer(c)); err != nil {
		return false, "", err
	}
	return c.done != 0, C.GoString(c.seen), nil
}
