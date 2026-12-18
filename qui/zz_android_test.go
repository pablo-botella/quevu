//go:build cgo

package qui

import (
	"testing"
	"time"

	"github.com/pablo-botella/quevu/qui/internal/testguest"
)

// The system opens nothing for a program that is not in sight: whoever
// asks is told at once. It is the last test, in the last file: the
// program cannot come back by itself.
func TestZNothingOpensOutOfSight(t *testing.T) {
	w := NewWindow("qui hidden test")
	end := start(t, w)
	g := testguest.New(0)
	do(t, w, g, testguest.Nothing)
	w.Show(false)
	time.Sleep(1500 * time.Millisecond)
	ran := make(chan error, 1)
	go func() { ran <- w.Call(g.Do(testguest.Ask)) }()
	select {
	case err := <-ran:
		if s := g.Seen(); err != nil || s.Opened || s.Answers != 1 {
			t.Fatalf("out of sight: %v, %+v", err, s)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("out of sight, no answer: %+v", g.Seen())
	}
	w.Quit()
	end()
	g.Free()
}
