//go:build cgo

package qui

import (
	"encoding/binary"
	"errors"
	options "flag"
	"os"
	"testing"
	"time"

	"github.com/pablo-botella/quevu/qui/internal/testguest"
)

// These tests run in a phone, or in its emulator: quevu-apk -test makes an
// application of them.

func TestMain(m *testing.M) {
	code := m.Run()
	// What was said last is still on its way to the log.
	time.Sleep(500 * time.Millisecond)
	os.Exit(code)
}

func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for i := 0; !ok(); i++ {
		if i > 1000 {
			t.Fatalf("never happened: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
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

func isDone(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

// start runs a window and waits for it to be there. The function it
// returns waits for Run to return.
func start(t *testing.T, w *Window) (end func()) {
	t.Helper()
	ready := make(chan struct{})
	ran := make(chan error, 1)
	w.SetStats(0, nil)
	w.OnReady(func() { close(ready) })
	go func() { ran <- w.Run() }()
	t.Cleanup(func() {
		if t.Failed() {
			w.Quit() // it would be in the way of the next one
			time.Sleep(time.Second)
		}
	})
	waitDone(t, "opening the window", ready)
	return func() {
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

// do tells a guest to do something and waits for it.
func do(t *testing.T, w *Window, g *testguest.Guest, a testguest.Act) testguest.Seen {
	t.Helper()
	if err := w.Call(g.Do(a)); err != nil {
		t.Fatal(err)
	}
	return g.Seen()
}

// A host tab lends its place to a guest and tells it everything that
// matters: its size, whether it is seen, the keyboard, the end.
func TestAHostTabLendsItsPlace(t *testing.T) {
	w := NewWindow("qui host test")
	g := testguest.New(0)
	if err := w.Call(g.Do(testguest.Nothing)); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call before the window: %v", err)
	}
	// Opened before the window exists, and in front.
	tab := w.OpenHost("Guest", g.Table(), Weight(10))
	table := w.OpenControls("Table")
	table.Add("Row").Set(State{Color: Green, Text: "fine"})
	end := start(t, w)
	until(t, "the guest in its place", func() bool {
		s := g.Seen()
		return s.Creates == 1 && s.Visible && s.Width > 100 && s.Height > 100 && s.Focuses == 1
	})
	if s := do(t, w, g, testguest.Look); !s.InPlace || !s.Focused {
		t.Fatalf("where it is: %+v", s)
	}

	// Behind another tab it is told so and keeps its size, and Select
	// brings the keyboard. Where the keyboard is on the screen it leaves
	// with the guest, and the place grows by what it took.
	size := g.Seen()
	table.Select()
	until(t, "hidden", func() bool { return !g.Seen().Visible })
	if s := do(t, w, g, testguest.Look); s.Focused || s.Width != size.Width || s.Height < size.Height {
		t.Fatalf("behind another tab: %+v", s)
	}
	tab.Select()
	until(t, "shown and with the keyboard", func() bool { s := g.Seen(); return s.Visible && s.Focuses == 2 })
	if s := do(t, w, g, testguest.Look); !s.Focused || s.LastFocus != 0 {
		t.Fatalf("in front again: %+v", s)
	}

	// One that is opened behind knows its size from the start.
	behind := testguest.New(0)
	second := w.OpenHost("Behind", behind.Table())
	until(t, "the size of one that is behind", func() bool {
		s := behind.Seen()
		return s.Creates == 1 && s.Width == g.Seen().Width && s.Height > 100 && !s.Visible && s.Focuses == 0
	})
	second.Close()
	waitDone(t, "the one behind", second.Done())
	behind.Free()

	// Closed, it hears so once, and nothing runs for it any more.
	calls := g.Seen().Calls
	if err := tab.Call(g.Do(testguest.Nothing)); err != nil || g.Seen().Calls != calls+1 {
		t.Fatalf("a call of the tab: %v", err)
	}
	tab.Close()
	waitDone(t, "the tab", tab.Done())
	if s := g.Seen(); s.Destroys != 1 || !s.OneThread || tab.Err() != nil {
		t.Fatalf("after closing: %+v, %v", s, tab.Err())
	}
	if err := tab.Call(g.Do(testguest.Nothing)); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call to a closed tab: %v", err)
	}
	g.Free()

	// A guest that cannot be created closes its tab and says why.
	bad := testguest.New(-7)
	failed := w.OpenHost("Bad", bad.Table())
	waitDone(t, "the tab that failed", failed.Done())
	var ge *GuestError
	if !errors.As(failed.Err(), &ge) || ge.Code != -7 {
		t.Fatalf("the tab failed with %v", failed.Err())
	}
	if s := bad.Seen(); s.Creates != 1 || s.Destroys != 0 || s.Shows != 0 {
		t.Fatalf("a guest that failed was told %+v", s)
	}
	bad.Free()

	// One that is there when the window goes is told too.
	last := testguest.New(0)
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

	// Over is over.
	if err := w.Call(last.Do(testguest.Nothing)); !errors.Is(err, ErrNotOpen) {
		t.Fatalf("a call after the window: %v", err)
	}
	last.Free()
}

// What a guest sends arrives whole, in order and before the end of its tab.
func TestAGuestSpeaksToItsProgram(t *testing.T) {
	w := NewWindow("qui host emit test")
	end := start(t, w)
	g := testguest.New(0)
	tab := w.OpenHost("Guest", g.Table())
	if ev, ok := tab.Next(); !ok || ev.Op != testguest.Created || string(ev.Data) != "created" {
		t.Fatalf("the first word of the guest: %v, %v", ev, ok)
	}
	if err := tab.Call(g.Do(testguest.Burst)); err != nil {
		t.Fatal(err)
	}
	tab.Close()
	waitDone(t, "the tab", tab.Done())
	for i := range uint32(testguest.Numbers) {
		ev, ok := tab.Next()
		if !ok || ev.Op != testguest.Number || len(ev.Data) != 4 || binary.NativeEndian.Uint32(ev.Data) != i {
			t.Fatalf("number %d: %v, %v", i, ev, ok)
		}
	}
	if ev, ok := tab.Next(); !ok || ev.Op != testguest.Destroyed || ev.Data != nil {
		t.Fatalf("the last word of the guest: %v, %v", ev, ok)
	}
	if ev, ok := tab.Next(); ok {
		t.Fatalf("after the last word: %v", ev)
	}
	w.Quit()
	end()
	g.Free()
}

// A call that waits holds back the next one, the end of its tab and the end
// of the window, and nothing else.
func TestACallThatWaits(t *testing.T) {
	w := NewWindow("qui hold test")
	end := start(t, w)
	g, other := testguest.New(0), testguest.New(0)
	tab := w.OpenHost("Guest", g.Table())
	until(t, "the guest", func() bool { return g.Seen().Visible })

	// The first one waits; the others, for it.
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- tab.Call(g.Do(testguest.Wait)) }()
	until(t, "the call that waits", func() bool { return g.Seen().Waiting })
	go func() { second <- w.Call(other.Do(testguest.Nothing)) }()
	tab.Close()
	table := w.OpenControls("Table")
	table.Select()
	until(t, "a tab opened in the meantime", func() bool { return !g.Seen().Visible })
	if s := g.Seen(); s.Destroys != 0 || other.Seen().Calls != 0 || isDone(tab.Done()) {
		t.Fatalf("while a call waits: %+v", s)
	}
	g.Release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	if err := <-second; err != nil || other.Seen().Calls != 1 {
		t.Fatalf("the call that came after: %v", err)
	}
	waitDone(t, "the tab", tab.Done())
	if s := g.Seen(); s.Destroys != 1 || !s.OneThread {
		t.Fatalf("after it: %+v", s)
	}

	// A screen nobody has: there is an answer too, and only one.
	if s := do(t, w, other, testguest.Nobody); s.Opened || s.Answers != 1 || s.Result != 0 {
		t.Fatalf("with nobody to open it: %+v", s)
	}

	// The end of the window waits as well.
	go func() { first <- w.Call(other.Do(testguest.Wait)) }()
	until(t, "the last call", func() bool { return other.Seen().Waiting })
	w.Quit()
	time.Sleep(200 * time.Millisecond)
	if isDone(w.Done()) {
		t.Fatal("the window went under a call")
	}
	other.Release()
	if err := <-first; err != nil {
		t.Fatal(err)
	}
	end()
	g.Free()
	other.Free()
}

// A tab asked to the front while its guest waits behind a call does not
// show an empty page: it comes when the guest is in, unless another tab is
// asked for, or chosen, in the meantime.
func TestATabComesToTheFrontWithItsGuest(t *testing.T) {
	w := NewWindow("qui front test")
	g := testguest.New(0)
	w.OpenHost("Guest", g.Table(), Weight(10))
	table := w.OpenControls("Table")
	end := start(t, w)
	until(t, "the guest", func() bool { s := g.Seen(); return s.Visible && s.Focuses == 1 })

	// holds starts a call that waits, and goesOn ends it. What is opened
	// between them waits for its guest: the call has to end first.
	ran := make(chan error, 1)
	holds := func() {
		t.Helper()
		go func() { ran <- w.Call(g.Do(testguest.Wait)) }()
		until(t, "the call that waits", func() bool { return g.Seen().Waiting })
	}
	goesOn := func() {
		t.Helper()
		g.Release()
		if err := <-ran; err != nil {
			t.Fatal(err)
		}
	}
	// applied waits for the window to have done all it was told so far. No
	// call would say so now, but the end of a tab does: one closed before
	// its turn ends without its guest having been created.
	applied := func() {
		t.Helper()
		m := testguest.New(0)
		mark := w.OpenHost("Mark", m.Table())
		mark.Close()
		waitDone(t, "a tab closed before its turn", mark.Done())
		if s := m.Seen(); s.Creates != 0 {
			t.Fatalf("a guest closed before its turn was told %+v", s)
		}
		m.Free()
	}
	// opened opens a tab under the call and asks for it to come to the front.
	opened := func(name string) (*HostTab, *testguest.Guest) {
		t.Helper()
		guest := testguest.New(0)
		tab := w.OpenHost(name, guest.Table())
		tab.Select()
		return tab, guest
	}
	behind := func(what string, guest *testguest.Guest) {
		t.Helper()
		until(t, what, func() bool { s := guest.Seen(); return s.Creates == 1 && s.Width > 0 })
		if s := guest.Seen(); s.Visible || s.Focuses != 0 {
			t.Fatalf("%s: %+v", what, s)
		}
	}
	inFront := func(what string, guest *testguest.Guest) {
		t.Helper()
		until(t, what, func() bool { s := guest.Seen(); return s.Creates == 1 && s.Visible && s.Focuses == 1 })
		if s := do(t, w, guest, testguest.Look); !s.InPlace || !s.Focused {
			t.Fatalf("%s: %+v", what, s)
		}
	}

	// Under the call the tab is in the row, but what was in front stays.
	holds()
	_, late := opened("Late")
	applied()
	if s := g.Seen(); !s.Visible || late.Seen().Creates != 0 {
		t.Fatalf("under the call the guest in front was told %+v, and the one that waits %+v", s, late.Seen())
	}
	goesOn()
	inFront("the tab that waited for its guest", late)
	inOrder(t, w, "Guest", "Table", "Late [sel]")
	if g.Seen().Visible {
		t.Fatal("the guest that was in front is still seen")
	}

	// If another tab is asked for in the meantime, that one stays.
	holds()
	_, later := opened("Later")
	table.Select()
	until(t, "the table in front", func() bool { return !late.Seen().Visible })
	goesOn()
	behind("a guest behind the tab that was asked for", later)
	inOrder(t, w, "Guest", "Table [sel]", "Late", "Later")

	// Even if that one was in front already.
	holds()
	_, same := opened("Same")
	table.Select()
	applied()
	goesOn()
	behind("a guest behind the tab that was asked for again", same)
	inOrder(t, w, "Table [sel]", "Late", "Later", "Same")

	// The user chooses a tab under the call: that one stays too.
	holds()
	_, third := opened("Third")
	applied()
	g.PressNow("Guest")
	until(t, "the tab the user chose", func() bool { s := g.Seen(); return s.Pressed == 1 && s.Visible })
	goesOn()
	behind("a guest behind the tab the user chose", third)
	inOrder(t, w, "Guest [sel]", "Table", "Late", "Later", "Same", "Third")

	// A screen made again is no choice of anybody: the tab still comes.
	holds()
	_, fourth := opened("Fourth")
	applied()
	focuses := g.Seen().Focuses
	g.RemakeNow()
	until(t, "a screen made again under the call", func() bool { return g.Seen().Focuses == focuses+1 })
	goesOn()
	inFront("the tab that waited under another screen", fourth)
	inOrder(t, w, "Guest", "Table", "Late", "Later", "Same", "Third", "Fourth [sel]")

	// Closed before its turn, it never comes.
	holds()
	tab, fifth := opened("Fifth")
	tab.Close()
	waitDone(t, "the tab that waited", tab.Done())
	goesOn()
	sees(t, w, "Fourth [sel]", "!Fifth")
	if s := fifth.Seen(); s.Creates != 0 || !fourth.Seen().Visible {
		t.Fatalf("a guest closed before its turn was told %+v", s)
	}

	// One that cannot be created comes and goes: its neighbour is in front.
	holds()
	bad := testguest.New(-7)
	failed := w.OpenHost("Bad", bad.Table())
	failed.Select()
	goesOn()
	waitDone(t, "the tab that failed", failed.Done())
	var ge *GuestError
	if !errors.As(failed.Err(), &ge) || ge.Code != -7 {
		t.Fatalf("the tab failed with %v", failed.Err())
	}
	sees(t, w, "Fourth [sel]", "!Bad")
	if s := bad.Seen(); s.Creates != 1 || s.Shows != 0 || !fourth.Seen().Visible {
		t.Fatalf("a guest that failed was told %+v, and its neighbour %+v", s, fourth.Seen())
	}
	bad.Free()

	w.Quit()
	end()
	for _, guest := range []*testguest.Guest{g, late, later, same, third, fourth, fifth} {
		if s := guest.Seen(); !s.OneThread {
			t.Fatalf("a guest heard from another thread: %+v", s)
		}
		guest.Free()
	}
}

// What was left to do when a window ended is not done to the next one.
func TestTheNextWindowStartsAnew(t *testing.T) {
	w := NewWindow("qui first window")
	end := start(t, w)
	g := testguest.New(0)
	tab := w.OpenHost("Guest", g.Table())
	until(t, "the guest", func() bool { return g.Seen().Visible })
	// A call that waits, on a tab that is closed, in a window that ends.
	ran := make(chan error, 1)
	go func() { ran <- tab.Call(g.Do(testguest.Wait)) }()
	until(t, "the call that waits", func() bool { return g.Seen().Waiting })
	tab.Close()
	w.Quit()
	time.Sleep(200 * time.Millisecond)
	g.Release()
	if err := <-ran; err != nil {
		t.Fatal(err)
	}
	end()
	g.Free()

	w = NewWindow("qui second window")
	end = start(t, w)
	g = testguest.New(0)
	tab = w.OpenHost("Guest", g.Table())
	until(t, "the guest of the second window", func() bool { return g.Seen().Visible })
	do(t, w, g, testguest.Nothing)
	time.Sleep(300 * time.Millisecond)
	if isDone(tab.Done()) {
		t.Fatal("a tab of the second window closed by itself")
	}
	w.Quit()
	end()
	g.Free()
}

// Quit does not wait for a user who is choosing in a screen of somebody else.
func TestQuitClosesWhatIsOpen(t *testing.T) {
	w := NewWindow("qui answer test")
	end := start(t, w)
	g := testguest.New(0)
	ran := make(chan error, 1)
	go func() { ran <- w.Call(g.Do(testguest.Ask)) }()
	until(t, "the picker of the system", func() bool { return g.Seen().Opened })
	time.Sleep(2 * time.Second)
	if s := g.Seen(); s.Answers != 0 || !s.Waiting {
		t.Fatalf("while it is open: %+v", s)
	}
	w.Quit()
	end()
	if err := <-ran; err != nil {
		t.Fatal(err)
	}
	if s := g.Seen(); s.Answers != 1 || s.Result != 0 {
		t.Fatalf("after it: %+v", s)
	}
	time.Sleep(time.Second) // our screen is back
	g.Free()
}

var byHand = options.Bool("byhand", false, "run the tests that somebody has to look after")

// Somebody chooses a file. With "do not keep activities" among the options
// for developers the screen of the program is gone by then, and the one
// that hears the answer is another.
func TestAnAnswerByHand(t *testing.T) {
	if !*byHand {
		t.Skip("somebody has to choose a file: -byhand")
	}
	w := NewWindow("qui file test")
	g := testguest.New(0)
	tab := w.OpenHost("Guest", g.Table())
	end := start(t, w)
	until(t, "the guest", func() bool { return g.Seen().Width > 0 })
	do(t, w, g, testguest.Type)
	ran := make(chan error, 1)
	go func() { ran <- tab.Call(g.Do(testguest.Ask)) }()
	select {
	case err := <-ran:
		if s := g.Seen(); err != nil || s.Answers != 1 || s.Result != -1 || !s.Chosen {
			t.Fatalf("the answer: %v, %+v", err, s)
		}
	case <-time.After(time.Minute):
		t.Fatalf("no answer: %+v", g.Seen())
	}
	if s := do(t, w, g, testguest.Look); !s.InPlace || !s.Typed || s.Creates != 1 || s.Destroys != 0 || !s.OneThread {
		t.Fatalf("after it: %+v", s)
	}
	w.Quit()
	end()
	g.Free()
}

// A guest does not notice that its screen is another: it is in its place,
// with what was written and with the keyboard.
func TestTheScreenIsMadeAgain(t *testing.T) {
	w := NewWindow("qui screen test")
	g := testguest.New(0)
	tab := w.OpenHost("Guest", g.Table())
	end := start(t, w)
	until(t, "the guest", func() bool { return g.Seen().Width > 0 })
	do(t, w, g, testguest.Type)
	whole := func(what string) testguest.Seen {
		t.Helper()
		until(t, what, func() bool { s := do(t, w, g, testguest.Look); return s.InPlace })
		until(t, what+", the keyboard", func() bool { return do(t, w, g, testguest.Look).Focused })
		s := g.Seen()
		if !s.Typed || !s.Visible || s.Creates != 1 || s.Destroys != 0 {
			t.Fatalf("%s: %+v", what, s)
		}
		return s
	}
	// A new screen: qui gives the guest the keyboard, as when its tab is
	// chosen, and only once.
	given := func(what string, before int) {
		t.Helper()
		until(t, what, func() bool { return g.Seen().Focuses > before })
		if s := g.Seen(); s.Focuses != before+1 || s.LastFocus != 0 {
			t.Fatalf("%s: %+v", what, s)
		}
	}
	whole("at first")
	focuses := g.Seen().Focuses
	do(t, w, g, testguest.Remake)
	time.Sleep(time.Second)
	whole("in a screen made again")
	given("the keyboard in a screen made again", focuses)

	// Turned, it is the same screen with another shape.
	do(t, w, g, testguest.Landscape)
	until(t, "a wide screen", func() bool { s := g.Seen(); return s.Width > s.Height })
	whole("lying down")
	do(t, w, g, testguest.Portrait)
	until(t, "a tall screen", func() bool { s := g.Seen(); return s.Width < s.Height })
	if s := whole("standing"); s.Styles != 0 {
		t.Fatalf("other colors, for a phone that turns: %+v", s)
	}

	// The dark theme: the guest hears of it.
	if testguest.API() >= 31 {
		do(t, w, g, testguest.Day)
		time.Sleep(time.Second)
		styles, focuses := g.Seen().Styles, g.Seen().Focuses
		do(t, w, g, testguest.Night)
		until(t, "the dark theme", func() bool { return g.Seen().Styles == styles+1 })
		whole("in the dark")
		given("the keyboard in the dark", focuses)
		focuses = g.Seen().Focuses
		do(t, w, g, testguest.Day)
		until(t, "the light theme", func() bool { return g.Seen().Styles == styles+2 })
		whole("in the light")
		given("the keyboard in the light", focuses)
	}
	tab.Close()
	waitDone(t, "the tab", tab.Done())
	w.Quit()
	end()
	g.Free()
}

// Back is for the guest first, then for the tabs, and then for the program.
func TestBack(t *testing.T) {
	w := NewWindow("qui back test")
	closing := make(chan struct{}, 10)
	w.OnClose(func() { closing <- struct{}{} })
	table := w.OpenControls("Table", Weight(10))
	g := testguest.New(0)
	tab := w.OpenHost("Guest", g.Table())
	end := start(t, w)
	tab.Select()
	until(t, "the guest", func() bool { return g.Seen().Visible })

	g.TakeKeys(true)
	if s := do(t, w, g, testguest.Back); s.Keys != 1 || s.LastKey != 6 || !s.Visible {
		t.Fatalf("Back, for a guest that wants it: %+v", s)
	}
	g.TakeKeys(false)
	if s := do(t, w, g, testguest.Back); s.Keys != 2 || s.Visible {
		t.Fatalf("Back, for a guest that does not: %+v", s)
	}
	select {
	case <-closing:
		t.Fatal("Back closed the window from the second tab")
	case <-time.After(200 * time.Millisecond):
	}
	if s := do(t, w, g, testguest.Back); s.Keys != 2 {
		t.Fatalf("Back, for a guest that is behind: %+v", s)
	}
	select {
	case <-closing:
	case <-time.After(5 * time.Second):
		t.Fatal("Back from the first tab is not OnClose")
	}
	table.Close()
	w.Quit()
	end()
	g.Free()
}
