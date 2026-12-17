// The first thing seen on Android: a window with one console. There is
// nothing of Android in it, and it runs on a desktop as well.
//
//	go run ./cmd/quevu-apk -o demo.apk ./qui/demo-android
package main

import (
	"fmt"
	"os"
	"runtime"
	"time"

	"github.com/pablo-botella/quevu/qkernel"
	"github.com/pablo-botella/quevu/qpanel"

	"github.com/pablo-botella/quevu/qui"
)

func main() {
	screen := qpanel.New("log")
	hub, err := qkernel.NewQHub("log", qkernel.WithWriterOptions(screen, qkernel.WriterOptions{Name: "screen"}))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	defer hub.Close()
	screen.ShowStats(hub)
	out := qkernel.NewInlet(hub)

	win := qui.NewWindow("quevu on " + runtime.GOOS)
	win.OpenSource(qkernel.Join(screen, qkernel.Roles{}))
	win.OnClose(win.Quit)

	go func() {
		dir, _ := os.Getwd()
		fmt.Fprintf(out, "%s/%s, in %s\n", runtime.GOOS, runtime.GOARCH, dir)
		for n := 1; n <= 1000; n++ {
			fmt.Fprintf(out, "line %d of what was here before\n", n)
		}
		for n := 1; ; n++ {
			fmt.Fprintf(out, "it is %s\n", time.Now().Format("15:04:05"))
			if n%5 == 0 {
				fmt.Fprintf(out, "\x1b[33mtick %d\x1b[0m, and a line long enough not to fit across the screen of a phone held upright\n", n)
			}
			time.Sleep(time.Second)
		}
	}()

	if err := win.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
