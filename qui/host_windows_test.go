//go:build cgo

package qui

import (
	"encoding/binary"
	"errors"
	"runtime"
	"testing"
	"time"
	"unsafe"

	"github.com/pablo-botella/quevu/qui/internal/testguest"
)

const (
	wmActivate   = 0x0006
	wmSetFocus   = 0x0007
	wmKeyDown    = 0x0100
	wmDPIChanged = 0x02e0
	vkTab        = 0x09
	vkReturn     = 0x0d
	vkF3         = 0x72
)

// until waits for something to become true.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; !ok(); i++ {
		if i > 500 {
			t.Fatalf("never happened: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// isDone tells whether a channel is closed.
func isDone(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func waitDone(t *testing.T, what string, c <-chan struct{}) {
	t.Helper()
	select {
	case <-c:
	case <-time.After(10 * time.Second):
		t.Fatalf("not over: %s", what)
	}
}

// start runs a window and waits for it to be on the screen. The function
// it returns waits for Run to return.
func start(t *testing.T, w *Window, title string) (top uintptr, end func()) {
	t.Helper()
	ready := make(chan struct{})
	ran := make(chan error, 1)
	w.OnReady(func() { close(ready) })
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		ran <- w.Run()
	}()
	waitDone(t, "opening the window", ready)
	return topWindow(t, title), func() {
		t.Helper()
		select {
		case err := <-ran:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Second):
			t.Fatal("the window did not close")
		}
	}
}

func key(h, vk uintptr) { procPostMessage.Call(h, wmKeyDown, vk, 0) }

// A host tab lends its place to a guest and tells it everything that
// matters: its size, whether it is seen, the keyboard, the font, the end.
func TestAHostTabLendsItsPlace(t *testing.T) {
	const title = "qui host test"
	w := NewWindow(title)
	w.SetStats(0, nil)
	if err := w.Call(testguest.Nothing(), nil); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call before the window: %v", err)
	}

	g := testguest.New(0, false)
	// Opened before the window exists, and in front.
	tab := w.OpenHost("Guest", g.Table(), Weight(10))
	table := w.OpenControls("Table")
	table.Add("Row").Set(State{Color: Green, Text: "fine"})
	top, end := start(t, w, title)
	waitTabs(t, top, "Guest", "Table")

	until(t, "the guest in its place", func() bool {
		s := g.Seen()
		return s.Creates == 1 && s.Visible && s.Width > 100 && s.Height > 100 && s.Focuses > 0
	})
	s := g.Seen()
	until(t, "the keyboard on the first field", func() bool { return g.Focused() == s.Edit })
	shot(top, "host-1")

	// Tab walks through the guest by itself, out to the row of tabs, and
	// back in through the guest's own door.
	key(s.Edit, vkTab)
	until(t, "Tab to the button", func() bool { return g.Focused() == s.Button })
	key(s.Button, vkTab)
	until(t, "Tab out of the guest", func() bool { f := g.Focused(); return f != s.Button && className(f) == "SysTabControl32" })

	// Another program comes to the front and goes: the keyboard is back
	// where it was, not on the first field.
	key(g.Focused(), vkTab)
	key(s.Edit, vkTab)
	until(t, "the button again", func() bool { return g.Focused() == s.Button })
	procSendMessage.Call(top, wmActivate, 0, 0)
	key(s.Button, vkTab)
	until(t, "the keyboard elsewhere", func() bool { return g.Focused() != s.Button })
	procSendMessage.Call(top, wmSetFocus, 0, 0)
	until(t, "the keyboard back on the button", func() bool { return g.Focused() == s.Button })
	key(s.Button, vkTab)
	until(t, "Tab out again", func() bool { return className(g.Focused()) == "SysTabControl32" })

	before := g.Seen().Focuses
	key(g.Focused(), vkTab)
	until(t, "Tab into the guest", func() bool { return g.Focused() == s.Edit && g.Seen().Focuses == before+1 })
	if f := g.Seen().LastFocus; f != 1 {
		t.Fatalf("walked in with %d, want forward", f)
	}

	// A key is the guest's before it is anybody else's.
	g.TakeKeys(true)
	keys := g.Seen().Keys
	key(s.Edit, vkReturn)
	until(t, "Enter offered", func() bool { s := g.Seen(); return s.Keys == keys+1 && s.LastKey == 1 })
	key(s.Edit, vkF3)
	until(t, "F3 offered", func() bool { s := g.Seen(); return s.Keys == keys+2 && s.LastKey == 4 })
	key(s.Edit, vkTab)
	until(t, "Tab offered", func() bool { s := g.Seen(); return s.Keys == keys+3 && s.LastKey == 3 })
	time.Sleep(50 * time.Millisecond)
	if g.Focused() != s.Edit {
		t.Fatal("Tab moved the keyboard though the guest used it")
	}
	g.TakeKeys(false)

	// Behind another tab it is told so, and Select brings the keyboard.
	table.Select()
	until(t, "hidden", func() bool { return !g.Seen().Visible })
	before = g.Seen().Focuses
	tab.Select()
	until(t, "shown and with the keyboard", func() bool { s := g.Seen(); return s.Visible && s.Focuses == before+1 })

	// Another scale: the guest hears of it, and then of its new size.
	var rc [4]int32
	procGetWindowRect.Call(top, uintptr(unsafe.Pointer(&rc[0])))
	procSendMessage.Call(top, wmDPIChanged, 144|144<<16, uintptr(unsafe.Pointer(&rc[0])))
	until(t, "the new scale", func() bool { return g.Seen().Styles == 1 })

	// A call runs where the window lives, and Call waits for it.
	if err := w.Call(testguest.Nothing(), g.Ctx()); err != nil {
		t.Fatal(err)
	}
	if err := tab.Call(testguest.Nothing(), g.Ctx()); err != nil {
		t.Fatal(err)
	}
	if n := g.Seen().Calls; n != 2 {
		t.Fatalf("%d calls ran, want 2", n)
	}

	// Closed, it hears so once, and nothing runs for it any more.
	tab.Close()
	waitDone(t, "the tab", tab.Done())
	if s := g.Seen(); s.Destroys != 1 || !s.OneThread || tab.Err() != nil {
		t.Fatalf("after closing: %+v, %v", s, tab.Err())
	}
	if err := tab.Call(testguest.Nothing(), g.Ctx()); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call to a closed tab: %v", err)
	}
	waitTabs(t, top, "Table")
	g.Free()

	// A guest that cannot be created closes its tab and says why.
	bad := testguest.New(-7, false)
	failed := w.OpenHost("Bad", bad.Table())
	waitDone(t, "the tab that failed", failed.Done())
	var ge *GuestError
	if !errors.As(failed.Err(), &ge) || ge.Code != -7 {
		t.Fatalf("the tab failed with %v", failed.Err())
	}
	if s := bad.Seen(); s.Creates != 1 || s.Destroys != 0 || s.Shows != 0 {
		t.Fatalf("a guest that failed was told %+v", s)
	}
	waitTabs(t, top, "Table")
	bad.Free()

	// One that is there when the window goes is told too.
	last := testguest.New(0, false)
	tab = w.OpenHost("Last", last.Table())
	until(t, "the last guest", func() bool { return last.Seen().Width > 0 })
	w.Quit()
	end()
	if !isDone(tab.Done()) || !isDone(w.Done()) {
		t.Fatal("Run returned and the tab or the window is not done")
	}
	if s := last.Seen(); s.Destroys != 1 || tab.Err() != nil {
		t.Fatalf("at the end: %+v, %v", s, tab.Err())
	}
	last.Free()

	// Over is over.
	if err := w.Call(testguest.Nothing(), nil); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call after the window: %v", err)
	}
	late := testguest.New(0, false)
	if tab := w.OpenHost("Late", late.Table()); !isDone(tab.Done()) || !errors.Is(tab.Err(), ErrNotOpen) {
		t.Fatal("a tab opened after the window is not over")
	}
	late.Free()
}

// What a guest sends arrives whole, in order and before the end of its tab,
// however late it is read, and nobody else waits for it.
func TestAGuestSpeaksToItsProgram(t *testing.T) {
	const title = "qui host emit test"
	w := NewWindow(title)
	w.SetStats(0, nil)
	table := w.OpenControls("Table", Weight(100))
	top, end := start(t, w, title)

	// Read as it comes.
	g := testguest.New(0, false)
	tab := w.OpenHost("Guest", g.Table())
	if ev, ok := tab.Next(); !ok || ev.Op != testguest.Created || string(ev.Data) != "created" {
		t.Fatalf("the first word of the guest: %v, %v", ev, ok)
	}

	// Nobody reads, and the window goes on.
	if err := tab.Call(testguest.Burst(), g.Ctx()); err != nil {
		t.Fatal(err)
	}
	if err := tab.Call(testguest.Nothing(), g.Ctx()); err != nil {
		t.Fatal(err)
	}
	table.Rename("Still here")
	waitTabs(t, top, "Still here", "Guest")
	tab.Close()
	waitDone(t, "the tab", tab.Done())

	// All of it is there after the end, and then no more.
	for i := range uint32(testguest.Numbers) {
		ev, ok := tab.Next()
		if !ok || ev.Op != testguest.Number || len(ev.Data) != 4 || binary.NativeEndian.Uint32(ev.Data) != i {
			t.Fatalf("number %d: %v, %v", i, ev, ok)
		}
	}
	if ev, ok := tab.Next(); !ok || ev.Op != testguest.Destroyed || ev.Data != nil {
		t.Fatalf("the last word of the guest: %v, %v", ev, ok)
	}
	for range 2 {
		if ev, ok := tab.Next(); ok {
			t.Fatalf("after the last word: %v", ev)
		}
	}
	g.Free()

	// A guest that fails may say something first.
	bad := testguest.New(-7, false)
	failed := w.OpenHost("Bad", bad.Table())
	if ev, ok := failed.Next(); !ok || ev.Op != testguest.Created {
		t.Fatalf("the guest that failed: %v, %v", ev, ok)
	}
	if ev, ok := failed.Next(); ok || failed.Err() == nil {
		t.Fatalf("the guest that failed: %v, %v", ev, failed.Err())
	}
	bad.Free()

	// Whoever waits is let go when the window ends.
	last := testguest.New(0, false)
	tab = w.OpenHost("Last", last.Table())
	heard := make(chan int, 1)
	go func() {
		n := 0
		for _, ok := tab.Next(); ok; _, ok = tab.Next() {
			n++
		}
		heard <- n
	}()
	until(t, "the last guest", func() bool { return last.Seen().Width > 0 })
	w.Quit()
	end()
	select {
	case n := <-heard:
		if n != 2 {
			t.Fatalf("the last guest was heard %d times, want 2", n)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("still waiting for a guest that is gone")
	}

	// A tab that never was has nothing to say.
	if _, ok := w.OpenHost("Late", last.Table()).Next(); ok {
		t.Fatal("a tab opened after the window said something")
	}
	last.Free()
}

// While something runs a message loop on top of the window, the window
// goes on: commands are applied as they come and in order. Only what would
// take the ground from under it waits.
func TestTheWindowWorksUnderADialog(t *testing.T) {
	const title = "qui host loop test"
	w := NewWindow(title)
	w.SetStats(0, nil)
	table := w.OpenControls("Table", Weight(100))
	top, end := start(t, w, title)

	// A guest that runs a loop while it is created, as a web engine does.
	// Closing its tab waits for it.
	slow := testguest.New(0, true)
	tab := w.OpenHost("Slow", slow.Table())
	until(t, "the loop of create", func() bool { return slow.Seen().Looping })
	table.Rename("One")
	table.Rename("Two")
	waitTabs(t, top, "Two", "Slow")
	tab.Close()
	table.Rename("Three")
	waitTabs(t, top, "Three", "Slow")
	if isDone(tab.Done()) {
		t.Fatal("the tab is over with its guest half created")
	}
	slow.Release()
	waitDone(t, "the slow tab", tab.Done())
	if s := slow.Seen(); s.Creates != 1 || s.Destroys != 1 {
		t.Fatalf("the slow guest was told %+v", s)
	}
	waitTabs(t, top, "Three")
	slow.Free()

	// A dialog of a tab: closing the tab waits, and a second call too.
	g := testguest.New(0, false)
	tab = w.OpenHost("Form", g.Table())
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- tab.Call(testguest.Loop(), g.Ctx()) }()
	until(t, "the dialog", func() bool { return g.Seen().Looping })
	tab.Close()
	go func() { second <- tab.Call(testguest.Nothing(), g.Ctx()) }()
	table.Rename("Four")
	waitTabs(t, top, "Four", "Form")
	if s := g.Seen(); s.Destroys != 0 || s.Calls != 0 {
		t.Fatalf("under the dialog: %+v", s)
	}
	g.Release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	waitDone(t, "the tab of the dialog", tab.Done())
	if err := <-second; !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call waiting for a tab that closed: %v", err)
	}
	if s := g.Seen(); s.Destroys != 1 || s.Calls != 1 {
		t.Fatalf("after the dialog: %+v", s)
	}
	g.Free()

	// A tab asked to the front while its guest waits behind a dialog does
	// not show an empty page: it comes when the guest is in.
	d := testguest.New(0, false)
	go func() { first <- w.Call(testguest.Loop(), d.Ctx()) }()
	until(t, "the dialog in front of a new tab", func() bool { return d.Seen().Looping })
	late := testguest.New(0, false)
	tab = w.OpenHost("Late", late.Table())
	tab.Select()
	waitTabs(t, top, "Four", "Late")
	time.Sleep(100 * time.Millisecond)
	if _, front := tabTitles(top); front != 0 || late.Seen().Creates != 0 {
		t.Fatalf("under the dialog the tab in front is %d and the guest was told %+v", front, late.Seen())
	}
	d.Release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	until(t, "the new tab in front", func() bool {
		_, front := tabTitles(top)
		return front == 1 && late.Seen().Visible
	})
	tab.Close()
	waitDone(t, "the late tab", tab.Done())
	late.Free()

	// If another tab is asked for in the meantime, that one stays.
	go func() { first <- w.Call(testguest.Loop(), d.Ctx()) }()
	until(t, "the dialog in front of another new tab", func() bool { return d.Seen().Looping })
	late = testguest.New(0, false)
	tab = w.OpenHost("Later", late.Table())
	tab.Select()
	table.Select()
	waitTabs(t, top, "Four", "Later")
	d.Release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	until(t, "the guest of the other tab", func() bool { return late.Seen().Creates == 1 })
	time.Sleep(100 * time.Millisecond)
	if _, front := tabTitles(top); front != 0 || late.Seen().Visible {
		t.Fatalf("the tab in front is %d, and the guest that waited is seen: %v", front, late.Seen().Visible)
	}
	tab.Close()
	waitDone(t, "the later tab", tab.Done())
	late.Free()
	d.Free()

	// Quit under a dialog: the window goes when it returns. The call that
	// was waiting never runs.
	d = testguest.New(0, false)
	go func() { first <- w.Call(testguest.Loop(), d.Ctx()) }()
	until(t, "the last dialog", func() bool { return d.Seen().Looping })
	go func() { second <- w.Call(testguest.Nothing(), d.Ctx()) }()
	time.Sleep(100 * time.Millisecond)
	w.Quit()
	time.Sleep(100 * time.Millisecond)
	if isDone(w.Done()) {
		t.Fatal("the window went with a dialog on top")
	}
	d.Release()
	end()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call dropped by the end of the window: %v", err)
	}
	if n := d.Seen().Calls; n != 1 {
		t.Fatalf("%d calls ran, want 1", n)
	}
	d.Free()
}
