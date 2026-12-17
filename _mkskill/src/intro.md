---
mkskill:
  pos: 10
  in: readme
---

# quevu

Starts and stops the pieces of a program in order, gives each one a log of its own, and shows it all in a window.

The kernel of **quevu**, a control panel for Go applications (the name
comes from *queue view*): the hub and the contracts every other `quevu-*`
module is built on. Whatever brings a visual part or a transport is a
module of its own.

```go
import "github.com/pablo-botella/quevu/qkernel"
```

An application made of several pieces (a web server, a mailer, a periodic
task, a group of workers) has two problems that a console window does not
solve:

- **It cannot simply be killed.** Each piece has to be told to stop, finish
  what it has in hand, and only then may the process exit.
- **Its output comes out mixed.** Everything is written to the same console
  and nobody can follow one piece on its own.

quevu gives the application an orderly start and stop, a log per piece that
is sent to every writer at that writer's own speed, and a small window
with the switches and the screens.

```go
panel := qkernel.New()
panel.Add("web", webServer)                 // anything with Start and Stop
panel.Add("mailer", qkernel.Go(runMailer))    // or a function that runs until told

// Start everything, wait for Ctrl+C or the stop order of the system,
// stop everything in reverse order, close the logs last.
if err := panel.Run(context.Background()); err != nil {
	log.Fatal(err)
}
```

quevu does not solve the application's problems, it hands them out: the
application decides what stopping means and when it is safe, each writer
decides what it does with what it receives, each provider decides what it
gives back, and a console only looks.
