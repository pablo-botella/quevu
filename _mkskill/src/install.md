---
mkskill:
  pos: 50
  in: readme
---

## Install

```
go get github.com/pablo-botella/quevu
```

The module has no package at its root: it is five packages versioned
together, and a program compiles only the ones it imports. Package
`quevu/qkernel` imports only the standard library. It holds the
contracts, the hub and the lifecycle. The module has one dependency, `linereader`, used by `quevu/qtxt` to
read its files. One package, `quevu/qui`, the window (Windows, Linux, macOS and
Android; the macOS one is pending to test on a Mac), is partly C
and needs cgo to be built; nothing else does, but `quevu/qandroid` on
Android, so a program that shows no
window builds with no C compiler. Everything else is a
module of its own, taken only by who needs it:

| Module | What it is |
|---|---|
| `quevu` | Starts and stops the pieces of a program in order, gives each one a log of its own, and shows it all in a window. Its packages: `quevu/qkernel`: contracts, the hub (`qkernel.QHub`), the router of the standard logger (`qkernel.LogRouter`) and lifecycle coordination; `quevu/qpanel`, the screen of a log; `quevu/qtxt`, a log in a text file and its stored-data provider; `quevu/qui`, the window, built into the executable; and `quevu/qandroid`, what a program can only ask of Android. With them, the command `quevu-apk`, which makes an application of Android from a program (this module) |
| `quevu-webview` | Shows a page of the web in a tab of the window. The program can serve it itself, with no port. |
| `quevu-dlg` | Asks the user for a few things in the window: forms, and the file and folder pickers of the system (Windows, Linux and macOS, where nobody has tried them by hand yet; on Android the forms, with no pickers yet). |
| `quevu-sql` | Keeps a log in a SQL database (SQLite, MySQL) and reads it back. |
| `quevu-syslog` | Writes a log to the system log, or reads the system log into one (Windows only for now). |
| `quevu-pipe` | Puts what another program prints into a log. |
| `quevu-sqs` | Sends a log to an Amazon SQS queue, or reads a queue into a log. |
| `quevu-pubsub` | Sends a log to Google Cloud Pub/Sub, or reads a subscription into a log. |
| `quevu-forward` | Sends a log to a program on another machine, and keeps on disk what could not be sent yet. |
| `quevu-wire` | Shows and operates the panel of a program from another process on the same machine. |
| `quevu-examples` | A demo application, and `quevuctl`, a window to operate a program that runs without one. |