//go:build cgo

package qui

import (
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/pablo-botella/quevu/qkernel"
)

// fakeSource records the requests a console sends up its feed and answers
// the first follow.
type fakeSource struct {
	name string
	mu   sync.Mutex
	reqs []qkernel.Request
	got  chan qkernel.Request
}

func (s *fakeSource) Name() string {
	if s.name != "" {
		return s.name
	}
	return "out"
}

func (s *fakeSource) Tail(int) ([]qkernel.Chunk, error)           { return nil, nil }
func (s *fakeSource) Before(uint64, int) ([]qkernel.Chunk, error) { return nil, nil }
func (s *fakeSource) After(uint64, int) ([]qkernel.Chunk, error)  { return nil, nil }
func (s *fakeSource) Stats() []qkernel.WriterStats                { return nil }
func (s *fakeSource) Subscribe(int) *qkernel.Feed {
	data := make(chan qkernel.Delivery)
	req := make(chan qkernel.Request, 16)
	done := make(chan struct{})
	go func() {
		defer close(data)
		for {
			select {
			case <-done:
				return
			case r := <-req:
				s.got <- r
				d := qkernel.Delivery{Op: r.Op}
				if r.Op == qkernel.OpFollow {
					d.Chunks = []qkernel.Chunk{
						{Seq: 1, Time: time.Now(), Data: []byte("first line")},
						{Seq: 2, Time: time.Now(), Data: nil},
						{Seq: 3, Time: time.Now(), Data: []byte("tab\there \x1b[31mred\x1b[0m \xff")},
					}
				}
				select {
				case data <- d:
				case <-done:
					return
				}
			}
		}
	}()
	return qkernel.NewFeed(data, req, func() { close(done) })
}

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

// static waits for a label of the window to read as given.
func static(t *testing.T, top uintptr, text string) {
	t.Helper()
	for i := 0; i < 500; i++ {
		for _, h := range descendants(top) {
			if className(h) == "Static" && visible(h) && windowText(h) == text {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("nothing on the window reads %q", text)
}

// The window built into this program, as a real window, driven from outside the way a user
// would: the window shows what the application says, in the order the
// application says, and tells it what was pressed. It decides nothing.
func TestTheWindowIsWhatTheApplicationSays(t *testing.T) {
	const title = "qui window test"
	w := NewWindow(title)
	w.SetStats(0, nil)
	w.SetText(TextFollowing, "Siguiendo la salida")

	said := make(chan string, 16)
	say := func(s string) func() { return func() { said <- s } }

	// Opened before the window exists, and not in the order of the row.
	src := &fakeSource{name: "log", got: make(chan qkernel.Request, 16)}
	logTab := w.OpenSource(src, Weight(10))
	logTab.ShowTime(true)
	services := w.OpenControls("Services", Weight(100))
	web := services.Add("Web server")
	web.Set(State{Color: Green, Text: "listening on 127.0.0.1:8443"})
	mail := services.Add("Mail")
	mail.Set(State{Color: Gray, Hollow: true, Text: "stopped", Verbs: []Verb{{Label: "Start", Do: say("mail start")}}})
	watcher := services.Add("Folder watcher")
	watcher.Set(State{Color: Red, Text: "cannot watch the folder: access denied", Verbs: []Verb{{Label: "Start", Do: say("watcher start"), Disabled: true}}})
	services.SetVerbs(Verb{Label: "Stop all", Do: say("stop all")})
	services.SetNote("3 services")

	quit := w.Menu("Quit")
	normal := quit.Add("Normal", say("normal"))
	quit.Separator()
	forced := quit.Add("Forced", say("forced"))

	// The icon of the program, given before there is a window.
	w.Icon(testIcon(16, 32))

	// Told every time another tab comes to the front.
	fronts := make(chan TabID, 64)
	w.OnFront(func(front TabID) {
		select {
		case fronts <- front:
		default:
		}
	})
	w.OnClose(say("close"))
	w.OnReady(say("ready"))

	ran := make(chan error, 1)
	go func() {
		// A window lives and dies on one thread.
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		ran <- w.Run()
	}()
	expect(t, said, "ready")
	top := topWindow(t, title)

	// The window has the icon it was given, in its two sizes. Without one,
	// or with something that is not one, it has the system's: none of its
	// own. Bytes that lie about what they hold do no harm.
	waitIcon(t, top, true)
	w.Icon(nil)
	waitIcon(t, top, false)
	w.Icon(testIcon(32))
	waitIcon(t, top, true)
	w.Icon([]byte("this is not an icon"))
	waitIcon(t, top, false)
	lies := testIcon(16)
	lies[14], lies[15], lies[16], lies[17] = 0xff, 0xff, 0xff, 0x7f // its size
	w.Icon(lies)
	w.Icon(testIcon(16, 32)[:40])
	w.Icon(testIcon(16, 32))
	waitIcon(t, top, true)

	// The heavier tab goes first, whatever the order they were opened in.
	waitTabs(t, top, "Services", "log")
	if _, front := tabTitles(top); front != 1 {
		t.Fatalf("the tab in front is %d: the first one opened should be", front)
	}
	services.Select()
	static(t, top, "3 services")
	shot(top, "1-services")

	// A verb pressed is only told. One that is disabled cannot be.
	start := waitButton(t, top, "Start", true)
	if !enabled(start) {
		t.Fatal("the verb of Mail is disabled")
	}
	click(start)
	expect(t, said, "mail start")

	// The state is whatever the application says next, verbs included.
	mail.Set(State{Color: Amber, Blink: true, Text: "sending 3 of 40", Verbs: []Verb{{Label: "Stop", Do: say("mail stop")}, {Label: "Kick", Do: say("mail kick")}}})
	click(waitButton(t, top, "Kick", true))
	expect(t, said, "mail kick")
	shot(top, "2-services-sending")
	click(waitButton(t, top, "Stop all", true))
	expect(t, said, "stop all")

	// The menu is the application's, and choosing changes nothing by
	// itself.
	choose(top, waitMenu(t, top, "Quit", "Normal"))
	expect(t, said, "normal")
	if l := waitMenu(t, top, "Quit", "Normal"); l.checked {
		t.Fatal("choosing an entry marked it")
	}
	normal.SetChecked(true)
	forced.SetDisabled(true)
	for i := 0; ; i++ {
		if waitMenu(t, top, "Quit", "Normal").checked && waitMenu(t, top, "Quit", "Forced").grayed {
			break
		}
		if i > 500 {
			t.Fatal("the entries did not take their mark and their gray")
		}
		time.Sleep(10 * time.Millisecond)
	}
	forced.Remove()
	for i := 0; len(menuLines(waitMenu(t, top, "Quit").sub)) != 2; i++ {
		if i > 500 {
			t.Fatalf("the menu has %d entries after removing one of three", len(menuLines(waitMenu(t, top, "Quit").sub)))
		}
		time.Sleep(10 * time.Millisecond)
	}

	// Tabs open while the window is there, each where its weight says.
	jobs := w.OpenControls("Jobs", Weight(90))
	waitTabs(t, top, "Services", "Jobs", "log")
	debug := w.OpenSource(&fakeSource{name: "raw", got: make(chan qkernel.Request, 16)}, Named("debug"), Weight(-1))
	plain := w.OpenControls("Plain")
	waitTabs(t, top, "Services", "Jobs", "log", "Plain", "debug")
	job := jobs.Add("Report 12")
	job.Set(State{Color: Blue, Blink: true, Text: "340 of 2000 orders"})
	jobs.Add("Report 13").Set(State{Color: Gray, Hollow: true, Text: "queued"})
	jobs.Select()
	shot(top, "3-jobs")
	job.Remove()
	plain.Rename("Renamed")
	waitTabs(t, top, "Services", "Jobs", "log", "Renamed", "debug")

	// And close, taking what is on them along.
	jobs.Close()
	plain.Close()
	debug.Close()
	waitTabs(t, top, "Services", "log")

	// A tab may carry a mark to ask for it to be closed. Pressing it only
	// tells the application: the tab neither goes nor comes to the front.
	// Pressing its name is what it always was.
	temp := w.OpenControls("Temp", Weight(-5), Closable(say("temp close")))
	waitTabs(t, top, "Services", "log", "Temp")
	shot(top, "3b-closable")
	waitFront(t, top, 1)
	pressTab(top, 2, true)
	expect(t, said, "temp close")
	waitTabs(t, top, "Services", "log", "Temp")
	waitFront(t, top, 1)
	// The application knows which tab is in front, and hears when the
	// user brings another.
	isFront(t, logTab.IsFront, true)
	isFront(t, temp.IsFront, false)
	for len(fronts) > 0 {
		<-fronts
	}
	pressTab(top, 2, false)
	waitFront(t, top, 2)
	select {
	case front := <-fronts:
		if front != temp.ID() || front == logTab.ID() || front == 0 {
			t.Fatalf("told that tab %d is in front, want %d", front, temp.ID())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("another tab came to the front and nobody was told")
	}
	isFront(t, temp.IsFront, true)
	isFront(t, logTab.IsFront, false)
	// So it does when the application brings one.
	services.Select()
	isFront(t, services.IsFront, true)
	isFront(t, temp.IsFront, false)
	temp.Select()
	isFront(t, temp.IsFront, true)
	// A tab without the mark says nothing where the mark would be.
	pressTab(top, 0, true)
	waitFront(t, top, 0)
	pressTab(top, 1, false)
	waitFront(t, top, 1)
	select {
	case s := <-said:
		t.Fatalf("nothing was asked, and %q was heard", s)
	case <-time.After(200 * time.Millisecond):
	}
	// The application closes it when it sees fit.
	temp.Close()
	waitTabs(t, top, "Services", "log")
	isFront(t, logTab.IsFront, true)
	isFront(t, temp.IsFront, false)

	// The console of a source tab asked for its first page by itself and
	// says, in the words it was given, that it follows.
	select {
	case r := <-src.got:
		if r.Op != qkernel.OpFollow || r.N <= 0 {
			t.Fatalf("the console opened with %+v", r)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the console never asked for its first page")
	}
	logTab.Select()
	static(t, top, "Siguiendo la salida")
	shot(top, "4-log")

	// Asking to close is an event like any other: the window stays.
	askToClose(top)
	expect(t, said, "close")
	time.Sleep(100 * time.Millisecond)
	if h, _, _ := procFindWindow.Call(0, uintptr(unsafePointer(title))); h == 0 {
		t.Fatal("the window closed by itself")
	}

	// A verb with a box is a button like any other: it is only told, and
	// its mark is the application's to move.
	services.Select()
	services.SetVerbs(Verb{Label: "To tray", Do: say("to tray"), Checkable: true})
	click(waitButton(t, top, "☐ To tray", true))
	expect(t, said, "to tray")
	if button(top, "☑ To tray") != 0 {
		t.Fatal("pressing the verb marked its box")
	}
	services.SetVerbs(Verb{Label: "To tray", Do: say("to tray"), Checked: true})
	waitButton(t, top, "☑ To tray", true)
	shot(top, "5-checked")

	// Told that closing is going to the notification area, the window
	// hides and asks nobody. Commands keep their order, so once the note
	// reads as said the setting before it is in force.
	w.Settings(TrayBehavior, MinimizeToTray|CloseToTray)
	services.SetNote("to the tray")
	static(t, top, "to the tray")
	askToClose(top)
	waitVisible(t, top, false)
	select {
	case s := <-said:
		t.Fatalf("closing to the tray said %q", s)
	case <-time.After(200 * time.Millisecond):
	}

	// Hidden there, it comes back when the icon goes; and from then on
	// closing asks again.
	w.Settings(TrayBehavior, 0)
	waitVisible(t, top, true)
	askToClose(top)
	expect(t, said, "close")

	// Minimizing goes there only when that is what was said.
	w.Settings(TrayBehavior, CloseToTray)
	services.SetNote("close only")
	static(t, top, "close only")
	minimize(top)
	time.Sleep(200 * time.Millisecond)
	if !visible(top) {
		t.Fatal("minimizing hid the window, and only closing should")
	}
	w.Show(true)
	w.Settings(TrayBehavior, MinimizeToTray)
	services.SetNote("minimize only")
	static(t, top, "minimize only")
	minimize(top)
	waitVisible(t, top, false)
	w.Tray(false)
	waitVisible(t, top, true)

	// With nothing on it the window is still a window.
	services.Close()
	logTab.Close()
	waitTabs(t, top)
	shot(top, "6-empty")

	// It goes when the application says so.
	w.Quit()
	select {
	case err := <-ran:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the window did not close")
	}
}
