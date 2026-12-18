//go:build cgo

package qui

import (
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/pablo-botella/quevu/qkernel"
	"github.com/pablo-botella/quevu/qpanel"
	"github.com/pablo-botella/quevu/qtxt"
	"github.com/pablo-botella/quevu/qui/internal/testguest"
)

// hand does something a user would do, as soon as it can be done.
func hand(t *testing.T, w *Window, h testguest.Hand) (seen string) {
	t.Helper()
	for i := 0; ; i++ {
		done, s, err := h.With(w.Call)
		if err != nil {
			t.Fatal(err)
		}
		if done {
			return s
		}
		if i > 100 {
			t.Fatalf("nothing to do it to: %q, %d. On the screen:\n%s", h.Text, h.Number, hand(t, w, testguest.Screen()))
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// sees waits for some texts to be on the screen, each a whole one. One that
// begins with ! is waited for to go.
func sees(t *testing.T, w *Window, texts ...string) {
	t.Helper()
	var on string
	for range 100 {
		on = hand(t, w, testguest.Screen())
		if !slices.ContainsFunc(texts, func(s string) bool {
			s, not := strings.CutPrefix(s, "!")
			return strings.Contains("\n"+on, "\n"+s+"\n") == not
		}) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("not all of %q. On the screen:\n%s", texts, on)
}

// says waits for a part of a text.
func says(t *testing.T, w *Window, part string) {
	t.Helper()
	var on string
	for range 100 {
		if on = hand(t, w, testguest.Screen()); strings.Contains(on, part) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("no %q. On the screen:\n%s", part, on)
}

var lineText = regexp.MustCompile(`(?m)^.*\bline \d{4}\b.*$`)

// inSight are the lines of the log that can be read.
func inSight(t *testing.T, w *Window) []string {
	t.Helper()
	return lineText.FindAllString(hand(t, w, testguest.Screen()), -1)
}

// still waits for the lines in sight to stay where they are.
func still(t *testing.T, w *Window) []string {
	t.Helper()
	last := inSight(t, w)
	for range 50 {
		time.Sleep(200 * time.Millisecond)
		now := inSight(t, w)
		if slices.Equal(now, last) {
			return now
		}
		last = now
	}
	t.Fatal("the lines never stay still")
	return nil
}

// newLog makes a log that remembers little, with a history behind it. say
// writes the lines from one number to another.
func newLog(t *testing.T) (src qkernel.Source, say func(from, to int)) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "log.txt")
	file, err := qtxt.Open(path, qtxt.Options{})
	if err != nil {
		t.Fatal(err)
	}
	screen := qpanel.New("log", qpanel.WithMemory(400))
	hub, err := qkernel.NewQHub("log",
		qkernel.WithWriterOptions(screen, qkernel.WriterOptions{Name: "screen"}),
		qkernel.WithWriterOptions(file, qkernel.WriterOptions{Name: "file"}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.Close() })
	out := qkernel.NewInlet(hub)
	return qkernel.Join(screen, qkernel.Roles{Historical: qtxt.NewReader(path)}), func(from, to int) {
		var b strings.Builder
		for i := from; i <= to; i++ {
			fmt.Fprintf(&b, "\x1b[3%dmline\x1b[0m %04d\n", i%6+1, i)
		}
		if _, err := io.WriteString(out, b.String()); err != nil {
			t.Error(err)
		}
	}
}

// A console follows its log until a finger moves it, and then holds still.
func TestAConsoleFollowsAndHolds(t *testing.T) {
	w := NewWindow("qui console test")
	src, say := newLog(t)
	say(1, 1000)
	w.OpenSource(src)
	end := start(t, w)
	sees(t, w, "line 1000", "Following the live output")
	say(1001, 1001)
	sees(t, w, "line 1001")

	hand(t, w, testguest.Drag(700))
	sees(t, w, "Held. Play goes back to the live output", "!line 1001")
	held := inSight(t, w)
	say(1002, 1500)
	time.Sleep(500 * time.Millisecond)
	if now := inSight(t, w); len(now) < 10 || !slices.Equal(now, held) {
		t.Fatalf("held, the lines were\n%q\nand are\n%q", held, now)
	}

	// Further up the recent output ends, and the history is offered.
	for range 60 {
		hand(t, w, testguest.Drag(1200))
		if strings.Contains(hand(t, w, testguest.Screen()), "There is a history") {
			break
		}
	}
	sees(t, w, "This is the oldest recent output. There is a history", "History")
	oldest := inSight(t, w)[0]
	hand(t, w, testguest.Press("History"))
	sees(t, w, "!History")
	hand(t, w, testguest.Drag(700))
	until(t, "what the history had", func() bool { return inSight(t, w)[0] < oldest })

	hand(t, w, testguest.Press("Hold / follow the output"))
	sees(t, w, "line 1500", "Following the live output")
	hand(t, w, testguest.Press("Hold / follow the output"))
	sees(t, w, "line 1500", "Held. Play goes back to the live output")
	w.Quit()
	end()
}

// The search goes back step by step, into the history only if it is told
// to, and stays within a range of time.
func TestASearch(t *testing.T) {
	const marked = " {514810}"
	w := NewWindow("qui search test")
	src, say := newLog(t)
	say(1, 1000)
	w.OpenSource(src)
	w.SetFindBudget(100)
	end := start(t, w)
	sees(t, w, "line 1000")

	hand(t, w, testguest.Press("Find..."))
	sees(t, w, "Find older", "Find newer")
	hand(t, w, testguest.Write("line 0950"))
	hand(t, w, testguest.Enter())
	sees(t, w, "line 0950"+marked)
	says(t, w, `Found "line 0950" at 20`)

	// Each step has a limit, and then it is for the user to go on.
	hand(t, w, testguest.Write("line 0750"))
	hand(t, w, testguest.Press("Find older"))
	says(t, w, `No "line 0750" in 100 lines`)
	hand(t, w, testguest.Press("Find older"))
	sees(t, w, "line 0750"+marked)
	hand(t, w, testguest.Write("line 0800"))
	hand(t, w, testguest.Press("Find newer"))
	sees(t, w, "line 0800"+marked, "!line 0750"+marked)

	// The history, with leave.
	w.SetFindBudget(5000)
	hand(t, w, testguest.Write("line 0100"))
	hand(t, w, testguest.Press("Find older"))
	sees(t, w, "History")
	hand(t, w, testguest.Press("History"))
	sees(t, w, "line 0100"+marked)

	// A range of time. The log is of today: going back from here it is
	// left behind at once.
	hand(t, w, testguest.Press("From - To"))
	sees(t, w, "From: —", "To: —")
	hand(t, w, testguest.Press("From: —"))
	// The dialogs are of the system, and speak the language of the device.
	ok := hand(t, w, testguest.Word("ok"))
	hand(t, w, testguest.Date(20990203))
	hand(t, w, testguest.Press(ok))
	hand(t, w, testguest.Clock(405))
	hand(t, w, testguest.Press(ok))
	sees(t, w, "From: 2099-02-03 04:05", "To: —")
	hand(t, w, testguest.Write("line 0050"))
	hand(t, w, testguest.Press("Find older"))
	says(t, w, `No "line 0050" within the time range (1 lines examined)`)
	// Out of sight, it does not count.
	hand(t, w, testguest.Press("From - To"))
	sees(t, w, "!To: —")
	hand(t, w, testguest.Press("Find older"))
	sees(t, w, "line 0050"+marked)
	// And it can be taken away.
	hand(t, w, testguest.Press("From - To"))
	hand(t, w, testguest.Press("From: 2099-02-03 04:05"))
	hand(t, w, testguest.Press("✕"))
	sees(t, w, "From: —", "To: —")

	// The search does not go with the screen.
	g := testguest.New(0)
	do(t, w, g, testguest.Remake)
	time.Sleep(time.Second)
	sees(t, w, "line 0050", "line 0050"+marked, "To: —")

	// Closed, nothing is left of it. Back on the live output, neither.
	hand(t, w, testguest.Press("Find..."))
	sees(t, w, "!Find older", "!To: —")
	if on := hand(t, w, testguest.Screen()); strings.Contains(on, "Found") {
		t.Fatalf("the search is over, and the screen says\n%s", on)
	}
	hand(t, w, testguest.Press("Hold / follow the output"))
	sees(t, w, "line 1000", "Following the live output")
	w.Quit()
	end()
	g.Free()
}

// Lines are picked with the finger and copied as they were written.
func TestCopyingLines(t *testing.T) {
	const picked = " {264f78}"
	w := NewWindow("qui copy test")
	src, say := newLog(t)
	say(1, 1000)
	tab := w.OpenSource(src)
	tab.ShowTime(true)
	end := start(t, w)
	until(t, "the time of each line", func() bool {
		ls := inSight(t, w)
		return len(ls) > 10 && regexp.MustCompile(`^\d\d:\d\d:\d\d line \d{4}$`).MatchString(ls[5])
	})
	plain := func(s string) string { return s[strings.Index(s, "line "):][:len("line 0000")] }

	before := still(t, w)
	hand(t, w, testguest.Pick(3))
	sees(t, w, "Copy (1)")
	say(1001, 1100) // it holds still
	hand(t, w, testguest.Tap(6))
	sees(t, w, "Copy (4)")
	now := inSight(t, w)
	want := make([]string, 4)
	for i := range want {
		want[i] = plain(before[3+i])
		if !strings.HasSuffix(now[3+i], picked) || plain(now[3+i]) != want[i] {
			t.Fatalf("picked %q of\n%q", now[3+i], now)
		}
	}
	hand(t, w, testguest.Press("Copy (4)"))
	sees(t, w, "!Copy (4)")
	if got := hand(t, w, testguest.Clip()); got != strings.Join(want, "\n") {
		t.Fatalf("copied %q, want %q", got, want)
	}

	// All of it, and nothing after all.
	hand(t, w, testguest.Pick(0))
	// The console takes these two words from the system.
	all := hand(t, w, testguest.Word("selectAll"))
	hand(t, w, testguest.Press(all))
	hand(t, w, testguest.Press(hand(t, w, testguest.Word("cancel"))))
	sees(t, w, "!"+all, "Held. Play goes back to the live output")
	tab.ShowTime(false)
	until(t, "the lines alone", func() bool { return strings.HasPrefix(inSight(t, w)[5], "line ") })
	w.Quit()
	end()
}

// The words of a console are the ones of the program.
func TestTheWordsOfAConsole(t *testing.T) {
	w := NewWindow("qui words test")
	src, say := newLog(t)
	say(1, 1000)
	tab := w.OpenSource(src, Named("Registro"))
	w.SetText(TextFollowing, "Siguiendo la salida")
	end := start(t, w)
	sees(t, w, "line 1000", "Siguiendo la salida")
	w.SetText(TextMenuFind, "&Buscar...\tCtrl+B")
	w.SetText(TextFindCue, "Buscar en este registro")
	w.SetText(TextMenuHold, "")
	hand(t, w, testguest.Press("Buscar..."))
	hand(t, w, testguest.Press("⋮"))
	// An entry with no words is not there.
	sees(t, w, "Buscar...", "Show the time of each line\n[ ]", "!Hold / follow the output")
	hand(t, w, testguest.Press("Show the time of each line"))
	until(t, "the time", func() bool { return !strings.HasPrefix(inSight(t, w)[5], "line ") })

	// While all goes as usual, which a button says already, the strip is for
	// the note of the tab.
	uiTabNote(tab.id, "nothing lost")
	sees(t, w, "nothing lost", "!Siguiendo la salida")
	hand(t, w, testguest.Drag(300))
	says(t, w, "Held. Play goes back to the live output\nnothing lost")
	w.Quit()
	end()
}
