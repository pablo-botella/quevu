package qui

import (
	"errors"
	"fmt"
	"sync"
	"unsafe"
)

// ErrNotOpen is what a call returns when there is no window, or no guest,
// to run it: the window is not on the screen yet, or it is over, or the
// tab is. The function did not run and never will.
var ErrNotOpen = errors.New("qui: the window is not open")

// ErrNoGuests means that the window of this program lends no tabs and
// runs no calls: it was built without cgo. It is also what a
// host tab ends with when its guest was built for another version of
// quevu_guest.h.
var ErrNoGuests = errors.New("qui: this window takes no guests")

// GuestError is how a host tab ends when its guest could not be created.
// Code is what the guest returned, and only the guest knows what it means.
type GuestError struct{ Code int }

func (e *GuestError) Error() string {
	return fmt.Sprintf("qui: the guest of the tab could not be created (code %d)", e.Code)
}

// HostTab is a tab lent to a guest: a component that fills it with
// whatever it likes, with native code of its own. The window knows
// nothing about what is inside.
type HostTab struct {
	w    *Window
	id   uint32
	done chan struct{}
	end  sync.Once
	err  error // written before done is closed

	mu    sync.Mutex
	sent  []GuestEvent  // what the guest sent and nobody has read yet
	fresh chan struct{} // holds one when sent may have something new
}

// GuestEvent is something a guest sent with the emit of its site. What Op
// and Data mean is between the two ends of the component.
type GuestEvent struct {
	Op   uint32
	Data []byte // a copy; nil if there were no bytes
}

// OpenHost opens a tab and lends it to a guest. It is the way in for
// components that bring their own native code, and not something an
// application calls by itself.
//
// guest points to a quevu_guest, in C memory, as quevu_guest.h describes
// it. The table is copied; what its ctx points at has to live until Done
// is closed. The guest is created on the thread of the window, some time
// after this returns: if that fails the tab closes and Err says why.
func (w *Window) OpenHost(name string, guest unsafe.Pointer, opts ...TabOption) *HostTab {
	cfg := tabConfig{name: name}
	for _, o := range opts {
		o(&cfg)
	}
	t := &HostTab{w: w, done: make(chan struct{}), fresh: make(chan struct{}, 1)}
	// The lock is held while the tab is opened so that its end cannot be
	// read before the tab is known.
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.ended {
		t.finish(ErrNotOpen)
		return t
	}
	if t.id = uiHostAdd(cfg.name, int32(cfg.weight), guest); t.id == 0 {
		t.finish(ErrNoGuests)
		return t
	}
	w.hosts[t.id] = t
	w.closable(t.id, &cfg)
	return t
}

// Rename changes the name of the tab.
func (t *HostTab) Rename(name string) { uiTabTitle(t.id, name) }

// Select brings the tab to the front and gives the keyboard to its guest.
// If the guest waits for its turn to be created, behind a dialog as
// Window.Call says, the tab comes when that turn does, unless another tab
// is chosen in the meantime: a page that would stay empty is not put in
// front.
func (t *HostTab) Select() { uiTabSelect(t.id) }

// ID is what tells this tab from every other of the window. It is zero
// if the tab could not be opened.
func (t *HostTab) ID() TabID { return TabID(t.id) }

// IsFront reports whether the tab is the one in front, as ControlTab.IsFront
// says.
func (t *HostTab) IsFront() bool { return t.w.isFront(t.id) }

// Close closes the tab. It does not wait: Done tells when the guest is
// gone. If something of the guest is running, the tab goes when it
// returns.
func (t *HostTab) Close() { uiTabRemove(t.id) }

// Done is closed when the tab is over, whatever the cause: Close, the end
// of the window, a guest that could not be created or a window that never
// opened. From then on nothing of the guest runs, and what it used can be
// freed.
//
// A tab opened on a window whose Run is never called is never over.
func (t *HostTab) Done() <-chan struct{} { return t.done }

// Next waits for the next thing the guest sends and returns it, in the
// order it was sent. It returns false when the tab is over and everything
// the guest sent has been read, so a component needs only a loop:
//
//	for ev, ok := tab.Next(); ok; ev, ok = tab.Next() {
//		...
//	}
//
// Nothing is dropped and nobody is kept waiting: what is not read stays in
// memory, and the window and the other tabs go on. It is meant for one
// goroutine.
func (t *HostTab) Next() (GuestEvent, bool) {
	for {
		// Done is looked at first: what was sent is here before it.
		over := false
		select {
		case <-t.done:
			over = true
		default:
		}
		t.mu.Lock()
		if len(t.sent) > 0 {
			ev := t.sent[0]
			t.sent[0] = GuestEvent{}
			if t.sent = t.sent[1:]; len(t.sent) == 0 {
				t.sent = nil
			}
			t.mu.Unlock()
			return ev, true
		}
		t.mu.Unlock()
		if over {
			return GuestEvent{}, false
		}
		select {
		case <-t.fresh:
		case <-t.done:
		}
	}
}

// Err says how the tab ended: nil if it was closed, or went with its
// window. Before Done is closed it is nil.
func (t *HostTab) Err() error {
	select {
	case <-t.done:
		return t.err
	default:
		return nil
	}
}

// Call is Window.Call for what needs the guest of this tab: the function
// runs only if the guest is there, and the tab does not close while it
// runs. Otherwise it returns ErrNotOpen.
func (t *HostTab) Call(fn, ctx unsafe.Pointer) error {
	select {
	case <-t.done:
		return ErrNotOpen
	default:
	}
	return t.w.call(t.id, fn, ctx)
}

func (t *HostTab) finish(err error) {
	t.end.Do(func() {
		t.err = err
		close(t.done)
	})
}

// Call runs a C function on the thread of the window and waits for it to
// return. fn is a quevu_call, as quevu_guest.h describes it: it is given
// ctx and the native main window. It may run a message loop of its own,
// as a file dialog does; the window goes on working meanwhile.
//
// Calls run one at a time, in order, and so does the creation of guests:
// a call made while a dialog is open waits for it. A host tab opened then
// is in the row of tabs at once, and its guest comes when the dialog is
// over. Quit, asked for while a call runs, waits for it too.
//
// With an error the function did not run and never will, so once Call
// returns ctx is free either way. The window has to be open: before
// OnReady, and once the window is over, the error is ErrNotOpen.
//
// It must not be called from the thread of the window, that is, from a
// function the guest or the window runs: it would wait for itself.
func (w *Window) Call(fn, ctx unsafe.Pointer) error { return w.call(0, fn, ctx) }

func (w *Window) call(tab uint32, fn, ctx unsafe.Pointer) error {
	if !uiHasGuests() {
		return ErrNoGuests
	}
	ran := make(chan bool, 1)
	w.mu.Lock()
	if w.ended {
		w.mu.Unlock()
		return ErrNotOpen
	}
	id := uiCall(tab, fn, ctx)
	if id == 0 {
		w.mu.Unlock()
		return ErrNotOpen
	}
	w.calls[id] = ran
	w.mu.Unlock()

	var ok bool
	select {
	case ok = <-ran:
	case <-w.over:
		// Everything the window had to say was read before this: what is
		// not here by now never ran.
		select {
		case ok = <-ran:
		default:
		}
	}
	if !ok {
		return ErrNotOpen
	}
	return nil
}

// Done is closed when Run is about to return, also if the window could
// not be opened. Nothing runs on the window from then on.
func (w *Window) Done() <-chan struct{} { return w.over }

// guestSent hears from the window what a guest sent. It never waits: it
// runs where the events of the whole window are read.
func (w *Window) guestSent(ev uiEvent) {
	w.mu.Lock()
	t := w.hosts[ev.id]
	w.mu.Unlock()
	if t == nil {
		return
	}
	t.mu.Lock()
	t.sent = append(t.sent, GuestEvent{Op: ev.op, Data: ev.data})
	t.mu.Unlock()
	select {
	case t.fresh <- struct{}{}:
	default:
	}
}

// hostEnded hears from the window that a host tab is over.
func (w *Window) hostEnded(ev uiEvent) {
	w.mu.Lock()
	t := w.hosts[ev.id]
	delete(w.hosts, ev.id)
	delete(w.closes, ev.id)
	w.mu.Unlock()
	if t == nil {
		return
	}
	var err error
	if ev.op == 1 {
		err = &GuestError{Code: int(int32(ev.n))}
	}
	t.finish(err)
}

// callEnded hears from the window that a call is over.
func (w *Window) callEnded(ev uiEvent) {
	w.mu.Lock()
	ran := w.calls[ev.id]
	delete(w.calls, ev.id)
	w.mu.Unlock()
	if ran != nil {
		ran <- ev.op == 1
	}
}

// finish ends what was left waiting for a window that is gone. Everything
// it had to say has been read. err is what Run returns.
func (w *Window) finish(err error) {
	w.mu.Lock()
	w.ended = true
	left := w.hosts
	w.hosts = make(map[uint32]*HostTab)
	w.mu.Unlock()
	// No later window may find them in the queue.
	uiDropGuests()
	for _, t := range left {
		t.finish(err)
	}
	close(w.over)
}
