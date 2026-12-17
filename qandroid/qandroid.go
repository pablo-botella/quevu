// Package qandroid is for what a program can only ask of Android. The
// window of quevu needs none of it: a program imports this package if it
// has a use for it, and what it does is the program's to answer for.
//
// There is one thing so far: to go on running without a screen. Android
// ends a program when the user slides it out of the list of recent ones,
// and whenever it wants the memory of one that is not in sight. It leaves
// alone a program that says it is working, with a notice that is there all
// the time:
//
//	err := qandroid.KeepRunning(qandroid.Notice{
//		Title:  "Shop",
//		Text:   "Watching the orders",
//		Stop:   "Stop",
//		Ask:    "Go on watching the orders when this screen is closed?",
//		OnStop: win.Quit,
//	})
//
// It is the user who decides. KeepRunning asks, with the words of Ask, and
// on Android 13 and later Android asks too, whether the notice may be
// shown; with a no to either, nothing runs. The notice carries a button
// to stop, and nothing is ever started again by itself: neither after
// that, nor when the phone is turned on.
//
// The package has to be built for it, saying what for:
//
//	quevu-apk -background "Watches the orders of the shop" ...
//
// Android can still end the program: the user can force it to stop in the
// settings, and some makers add savings of their own. What matters has to
// be on disk as it happens.
package qandroid

import "errors"

// Notice is what the user sees while the program runs without a screen.
type Notice struct {
	// Title and Text are the words of the notice. They should say what the
	// program is doing.
	Title, Text string
	// Stop is the word on its button. Empty: "Stop".
	Stop string
	// OnStop runs when the user presses the button, on a goroutine of its
	// own. It is expected to end the program, by closing its window for
	// instance. Nil: the program ends there and then.
	OnStop func()
	// Ask is the question put to the user first, with Yes and No below
	// it. Leave it empty only if the user has just asked for this, in a
	// menu for instance.
	Ask string
	// Yes and No are the words of the two answers. Empty: "Yes" and "No".
	Yes, No string
	// Awake keeps the processor going while the phone sleeps. Without it
	// the program is still there, but stands still for long stretches. It
	// takes battery.
	Awake bool
}

var (
	// ErrRefused: the user said no.
	ErrRefused = errors.New("qandroid: the user does not want it")
	// ErrNoScreen: there is no screen to ask on. Android also lets no
	// program begin this from behind.
	ErrNoScreen = errors.New("qandroid: it can only be asked for with the screen open")
	// ErrNotBuilt: the package was built without -background.
	ErrNotBuilt = errors.New("qandroid: this package was not built with -background")
	// ErrNotAndroid: the program is running somewhere else, where nobody
	// ends it for having no window.
	ErrNotAndroid = errors.New("qandroid: this is not Android")
	// ErrBusy: an earlier call is still waiting for an answer.
	ErrBusy = errors.New("qandroid: it is being asked already")
	// ErrFailed: Android did not allow it. Its log says why.
	ErrFailed = errors.New("qandroid: Android did not allow it")
)

// KeepRunning asks for the program to go on without a screen, and returns
// when it is settled: nil if it will. It waits for the user, so it is not
// for the goroutine that has to call Run. Called again while it is on, it
// changes the notice and asks nothing.
func KeepRunning(n Notice) error {
	def := func(s *string, d string) {
		if *s == "" {
			*s = d
		}
	}
	def(&n.Stop, "Stop")
	def(&n.Yes, "Yes")
	def(&n.No, "No")
	return keepRunning(n)
}

// Release ends what KeepRunning began: the notice goes, and the program
// lives as long as any other. It does nothing if there was none.
func Release() { release() }
