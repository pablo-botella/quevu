//go:build cgo

package qui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/pablo-botella/quevu/qui/internal/testguest"
)

// expect waits for one thing to be said on a channel of the test.
func expect(t *testing.T, got <-chan string, want string) {
	t.Helper()
	select {
	case s := <-got:
		if s != want {
			t.Fatalf("got %q, want %q", s, want)
		}
	case <-time.After(10 * time.Second):
		t.Fatalf("%q never happened", want)
	}
}

// inOrder waits for some whole texts to be on the screen in this order.
func inOrder(t *testing.T, w *Window, texts ...string) {
	t.Helper()
	want := "\n" + strings.Join(texts, "\n") + "\n"
	var on string
	for range 100 {
		on = "\n" + hand(t, w, testguest.Screen())
		if strings.Contains(on, want) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("not %q in a row. On the screen:%s", texts, on)
}

// place says where something is: left, top, width and height.
func place(t *testing.T, w *Window, text string) (p [4]int) {
	t.Helper()
	if _, err := fmt.Sscan(hand(t, w, testguest.Where(text)), &p[0], &p[1], &p[2], &p[3]); err != nil {
		t.Fatal(err)
	}
	return p
}

// The window as the user sees it and drives it: it shows what the
// application says, in the order the application says, and tells it what
// was pressed. It decides nothing.
func TestTheWindowIsWhatTheApplicationSays(t *testing.T) {
	w := NewWindow("qui window test")
	said := make(chan string, 16)
	say := func(s string) func() { return func() { said <- s } }

	// Opened before the window exists, and not in the order of the row.
	src, write := newLog(t)
	write(1, 10)
	w.OpenSource(src, Weight(10))
	services := w.OpenControls("Services", Weight(100))
	web := services.Add("Web server")
	web.Set(State{Color: Green, Text: "listening on port 8443"})
	mail := services.Add("Mail")
	mail.Set(State{Color: Gray, Hollow: true, Text: "stopped", Verbs: []Verb{{Label: "Start", Do: say("mail start")}}})
	watcher := services.Add("Folder watcher")
	watcher.Set(State{Color: Red, Text: "cannot watch the folder", Verbs: []Verb{{Label: "Restart", Do: say("restart"), Disabled: true}}})
	services.SetVerbs(Verb{Label: "Stop all", Do: say("stop all")})
	services.SetNote("3 services")
	quit := w.Menu("&Quit")
	normal := quit.Add("&Normal", say("normal"))
	quit.Separator()
	forced := quit.Add("&Forced\tCtrl+Q", say("forced"))
	w.Menu("&Help").Add("&About", say("about"))
	end := start(t, w)

	// The heavier tab goes first, and the first one opened is in front.
	inOrder(t, w, "Services", "log [sel]")
	sees(t, w, "line 0010")
	services.Select()
	inOrder(t, w, "Services [sel]", "log")
	inOrder(t, w, "Web server", "listening on port 8443", "Mail", "stopped", "Start")
	sees(t, w, "Stop all", "3 services", "Folder watcher", "cannot watch the folder", "Restart [off]")

	// A verb pressed is only told. One that is disabled cannot be.
	hand(t, w, testguest.Press("Start"))
	expect(t, said, "mail start")
	if done, _, err := testguest.Press("Restart").With(w.Call); done || err != nil {
		t.Fatalf("a disabled verb was pressed: %v", err)
	}
	hand(t, w, testguest.Press("Stop all"))
	expect(t, said, "stop all")

	// The state is whatever the application says next, verbs included.
	sending := func(text string) {
		mail.Set(State{Color: Amber, Blink: true, Text: text, Verbs: []Verb{{Label: "Stop", Do: say("mail stop")}, {Label: "Kick", Do: say("mail kick")}}})
	}
	sending("sending 3 of 40")
	sees(t, w, "sending 3 of 40", "Kick", "!Start")
	hand(t, w, testguest.Press("Kick"))
	expect(t, said, "mail kick")

	// A text that changes does not make the buttons jump: the room a
	// state had is kept.
	short := place(t, w, "Kick")
	sending(strings.Repeat("a text long enough for two lines, ", 3))
	sees(t, w, "!sending 3 of 40")
	long := place(t, w, "Kick")
	if long[1] <= short[1] {
		t.Fatalf("a longer text, and the button is at %v; it was at %v", long, short)
	}
	sending("sending 4 of 40")
	sees(t, w, "sending 4 of 40")
	if again := place(t, w, "Kick"); again != long {
		t.Fatalf("a shorter text, and the button moved from %v to %v", long, again)
	}
	// A finger on a button while the text changes still presses it.
	hand(t, w, testguest.Down("Kick"))
	sending("sending 5 of 40")
	sees(t, w, "sending 5 of 40")
	hand(t, w, testguest.Up())
	expect(t, said, "mail kick")

	// The menu is the application's, and choosing changes nothing by
	// itself. Android has a button for it.
	hand(t, w, testguest.Press("⋮"))
	inOrder(t, w, "Quit", "Help")
	hand(t, w, testguest.Press("Quit"))
	inOrder(t, w, "Normal", "Forced")
	hand(t, w, testguest.Press("Normal"))
	expect(t, said, "normal")
	normal.SetChecked(true)
	forced.SetDisabled(true)
	time.Sleep(300 * time.Millisecond)
	hand(t, w, testguest.Press("⋮"))
	hand(t, w, testguest.Press("Quit"))
	inOrder(t, w, "Normal", "[x]", "Forced [off]")
	if done, _, err := testguest.Press("Forced").With(w.Call); done || err != nil {
		t.Fatalf("a disabled entry was chosen: %v", err)
	}
	hand(t, w, testguest.Press("Normal"))
	expect(t, said, "normal")
	forced.Remove()
	time.Sleep(300 * time.Millisecond)
	hand(t, w, testguest.Press("⋮"))
	hand(t, w, testguest.Press("Quit"))
	sees(t, w, "Normal", "!Forced [off]")
	hand(t, w, testguest.Press("Normal"))
	expect(t, said, "normal")

	// Tabs open while the window is there, each where its weight says.
	jobs := w.OpenControls("Jobs", Weight(90))
	inOrder(t, w, "Services [sel]", "Jobs", "log")
	debug := w.OpenSource(src, Named("debug"), Weight(-1))
	plain := w.OpenControls("Plain")
	inOrder(t, w, "Services [sel]", "Jobs", "log", "Plain", "debug")
	job := jobs.Add("Report 12")
	job.Set(State{Color: Blue, Blink: true, Text: "340 of 2000 orders"})
	jobs.Add("Report 13").Set(State{Color: Gray, Hollow: true, Text: "queued"})
	jobs.Select()
	inOrder(t, w, "Report 12", "340 of 2000 orders", "Report 13", "queued")
	job.Remove()
	sees(t, w, "!Report 12", "Report 13")
	plain.Rename("Renamed")
	inOrder(t, w, "Services", "Jobs [sel]", "log", "Renamed", "debug")

	// What a console says while it is behind is marked, until it is seen.
	write(11, 12)
	inOrder(t, w, "Services", "Jobs [sel]", "log •", "Renamed", "debug •")
	hand(t, w, testguest.Press("log •"))
	inOrder(t, w, "Services", "Jobs", "log [sel]", "Renamed", "debug •")
	sees(t, w, "line 0012")

	// And close, taking what is on them along.
	jobs.Close()
	plain.Close()
	debug.Close()
	inOrder(t, w, "Services", "log [sel]")
	sees(t, w, "!Jobs", "!Renamed", "!debug •")

	// A verb with a box is a button like any other: it is only told, and
	// its mark is the application's to move.
	services.Select()
	services.SetVerbs(Verb{Label: "To tray", Do: say("to tray"), Checkable: true})
	hand(t, w, testguest.Press("☐ To tray"))
	expect(t, said, "to tray")
	sees(t, w, "☐ To tray", "!☑ To tray")
	services.SetVerbs(Verb{Label: "To tray", Do: say("to tray"), Checked: true})
	sees(t, w, "☑ To tray")
	w.Quit()
	end()
}
