// A program that can go on without its screen, if the user wants it to:
//
//	quevu-apk -background "Shows how it is done" -o demo.apk ./qandroid/demo
package main

import (
	"fmt"
	"os"
	"time"

	"github.com/pablo-botella/quevu/qandroid"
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
	out := qkernel.NewInlet(hub)

	win := qui.NewWindow("keeps running")
	tab := win.OpenControls("Panel", qui.Weight(10))
	win.OpenSource(qkernel.Join(screen, qkernel.Roles{})).ShowTime(true)

	row := tab.Add("Without a screen")
	var off, on func()
	off = func() {
		row.Set(qui.State{Color: qui.Gray, Hollow: true, Text: "ends when its screen is closed",
			Verbs: []qui.Verb{{Label: "Keep running", Do: func() {
				err := qandroid.KeepRunning(qandroid.Notice{
					Title:  "keeps running",
					Text:   "Counting the seconds",
					Ask:    "Go on counting when this screen is closed? A notice will be there all the time, with a button to stop.",
					OnStop: func() { fmt.Fprintln(out, "stopped from the notice"); win.Quit() },
					Awake:  true,
				})
				fmt.Println("keep running:", err)
				if err != nil {
					row.Set(qui.State{Color: qui.Red, Text: err.Error(), Verbs: []qui.Verb{{Label: "Again", Do: off}}})
					return
				}
				on()
			}}}})
	}
	on = func() {
		row.Set(qui.State{Color: qui.Green, Text: "goes on when its screen is closed",
			Verbs: []qui.Verb{{Label: "No more", Do: func() { qandroid.Release(); off() }}}})
	}
	off()
	win.Menu("&Program").Add("E&xit", win.Quit)
	// Back, from the first tab: out of sight, not over.
	win.OnClose(func() { win.Show(false) })

	go func() {
		for n := 1; ; n++ {
			fmt.Fprintf(out, "second %d\n", n)
			time.Sleep(time.Second)
		}
	}()
	if err := win.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println("the end")
}
