//go:build cgo

package qandroid

/*
#include <stdint.h>
#include <stdlib.h>

int  qa_keep(const char **words, int32_t awake);
void qa_release(void);
*/
import "C"

import (
	"os"
	"runtime"
	"sync"
	"unsafe"
)

var (
	mu      sync.Mutex
	waiting chan int32 // not nil: a call is waiting for its answer
	onStop  func()
)

// The answers of Background.java, in its order.
var answers = []error{nil, ErrRefused, ErrNoScreen, ErrNotBuilt, ErrFailed}

func keepRunning(n Notice) error {
	mu.Lock()
	if waiting != nil {
		mu.Unlock()
		return ErrBusy
	}
	ch := make(chan int32, 1)
	waiting = ch
	mu.Unlock()

	// The words go in an array of C memory.
	list := []string{n.Title, n.Text, n.Stop, n.Ask, n.Yes, n.No}
	words := (**C.char)(C.calloc(C.size_t(len(list)), C.size_t(unsafe.Sizeof(uintptr(0)))))
	defer C.free(unsafe.Pointer(words))
	for i, w := range list {
		s := C.CString(w)
		defer C.free(unsafe.Pointer(s))
		unsafe.Slice(words, len(list))[i] = s
	}
	awake := C.int32_t(0)
	if n.Awake {
		awake = 1
	}
	runtime.LockOSThread()
	ok := C.qa_keep(words, awake) != 0
	runtime.UnlockOSThread()

	code := int32(len(answers) - 1)
	if ok {
		code = <-ch
	}
	mu.Lock()
	defer mu.Unlock()
	waiting = nil
	if code < 0 || int(code) >= len(answers) {
		return ErrFailed
	}
	if answers[code] == nil {
		onStop = n.OnStop
	}
	return answers[code]
}

func release() {
	runtime.LockOSThread()
	C.qa_release()
	runtime.UnlockOSThread()
}

//export quevuKeepAnswer
func quevuKeepAnswer(code C.int32_t) {
	mu.Lock()
	defer mu.Unlock()
	if waiting != nil {
		select {
		case waiting <- int32(code):
		default:
		}
	}
}

//export quevuKeepStopped
func quevuKeepStopped() {
	mu.Lock()
	fn := onStop
	mu.Unlock()
	if fn == nil {
		os.Exit(0)
	}
	go fn()
}
