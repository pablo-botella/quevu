---
mkskill:
  pos: 130
  in: "*"
---

## The window, from Go: `quevu/qui`

```
import "github.com/pablo-botella/quevu/qui"
```

Package `qui` is the quevu window. It is compiled into the program that
uses it: Go on top and C underneath, against the native toolkit, joined
by cgo. An application ships as one executable, with no library next to
it and none to load. On Android it ships as an application of Android,
which `quevu-apk` makes from the same program (see Android, below).

It is a package of its own, and not part of package `qkernel`, for two
reasons: building it needs a C compiler, and importing it ties the main
goroutine to the main thread of the process. A program with no window
imports `qkernel` alone and pays for none of this: only who imports
`quevu/qui` needs cgo.

The window is a row of tabs that the application fills, and a menu that
is the application's. It has no language and decides nothing: no tab is
fixed, every word on it comes from the application, and what the user
does (a button pressed, a menu entry chosen, the request to close) runs a
function of the application and changes nothing by itself.

```go
func main() {
	w := qui.NewWindow("my application")

	// A tab that shows a log.
	w.OpenSource(qkernel.Join(screen, qkernel.Roles{}), qui.Weight(10))

	// A tab with a table of controls.
	services := w.OpenControls("Services", qui.Weight(100))
	web := services.Add("Web server")
	web.Set(qui.State{Color: qui.Green, Text: "listening on :8443"})
	mail := services.Add("Mail")
	mail.Set(qui.State{
		Color: qui.Gray, Hollow: true, Text: "stopped",
		Verbs: []qui.Verb{{Label: "Start", Do: startMail}},
	})

	// The menu, and what closing means.
	quit := w.Menu("Quit")
	quit.Add("Normal", func() { stopEverything(); w.Quit() })
	quit.Add("Forced", w.Quit)
	w.OnClose(func() { stopEverything(); w.Quit() })

	err := w.Run() // blocks until Quit
	if qui.IsNoWindow(err) {
		// A build with no window: the same source runs headless.
	}
}
```

### Building

`CGO_ENABLED=1`, the default when a C compiler is found, and:

| System | To build | Where the program runs |
|---|---|---|
| Windows | gcc from MinGW-w64, 64-bit (with MSYS2, the `ucrt64` or `mingw64` toolchain) | Nothing: the window uses what is part of Windows |
| Linux | gcc, `pkg-config` and the headers of GTK 3 (`libgtk-3-dev` on Debian and Ubuntu, `gtk3-devel` on Fedora) | GTK 3, to show the window; without it the program still runs, with no window |
| macOS | The command line tools of Xcode (`xcode-select --install`) | Nothing: the window uses Cocoa, which is part of macOS |
| Android | The Android SDK with a platform, its build tools and its NDK, and a Java; `quevu-apk` makes the package. See Android, below | Android 8 (API 26) or later. Nothing else: the window uses the views of the system |

On Linux GTK is not linked in: it is loaded when the window is asked
for. The executable depends on the C library and nothing else, so the
same file starts on a desktop and on a server that has no GTK and no
display, where it says there is no window.

To build on Linux with no GTK headers at all, give the `quevu_nogui` tag
(`go build -tags quevu_nogui`): the program is built with no window, as
it would be without cgo.

On Windows, if the build fails with nothing but `cgo.exe: exit status 2`,
gcc is dying before it can say anything, which happens when the `bin`
folder of a different MinGW comes earlier in `PATH` than its own (a shell
that ships its own, for instance). Put the folder of the gcc in use first
in `PATH`, or build from a shell that has only one.

`quevu/qui/demo` is a small program to try it with: a log that keeps
talking and a table with two controls.

### A program with no window

The window exists for Windows, Linux, macOS and Android, and only in a
build with cgo. A program has no window when it was built for another
system, without cgo or with the `quevu_nogui` tag, and also when it runs
where there is no desktop to open it on: on Linux, no GTK 3 or no
display; on macOS, a remote shell with nobody logged in at the screen. In every one of those cases
the package still works: `qui.Available()` says false, every call does
nothing, and `Run` returns an error for which `qui.IsNoWindow` is true
(`qui.ErrNoWindow`). That is a normal situation, not a failure: the
visual part is optional by construction, and it is how the same program
serves a desktop and a server with no display.

### How far each system has been tried

| System | State |
|---|---|
| Windows | Tested: used every day, and driven by the tests of the package |
| Linux | Tried by hand on one desktop (Xfce on X11). Not tried on Wayland |
| macOS | **Pending to test on a Mac.** So far it has only been built and used by the automated runs of this repository, `quevu-webview` and `quevu-dlg`, on a machine with an Apple processor: nobody has sat in front of it |
| Android | Tested in emulators of Android 8 and Android 16, on x86_64, where the tests of the package drive it. By hand on one phone with Android 16 (arm64): the demo, a panel of controls, and a program that went on for over an hour with its screen closed (`qandroid`) |

### What differs between systems

The window is the native one of each system, so it looks like the rest
of the desktop it is on. What it does is the same, but for this:

- **The icon in the notification area exists on Windows only.** The
  desktops of Linux do not agree on one, on macOS it is not written yet,
  and Android has nothing of the kind. There `Tray` and the setting
  `TrayBehavior` do nothing, and
  `WithTray` is left out: closing the window means exiting, since there
  would be nowhere to bring it back from.
- **The icon of the program, `Icon`, is set on Windows only.** Elsewhere
  the window has the one its system gives it.
- **The closing mark of a tab, `Closable`,** is drawn as each system draws
  its tabs. On Windows and Linux it is a small button after the name. On
  macOS the system leaves no place for a button in a tab: the mark is the
  end of the name, and it is told when the pointer goes down on it, not
  when it is let go. On Android it is a button of its own after the name,
  and a tab alone, which otherwise has no row of tabs, has one if it
  carries the mark.
- **The range of time of a search** is picked in two date and time
  controls on Windows; on Linux and macOS it is typed in two boxes, as
  `2025-03-14 16:05:00` or the day alone; on Android two buttons open the
  pickers of the system, the day first and then the hour.
- **Tabs lent to a component**, `Call` and what a guest sends with `emit`
  have been run on the four systems: on macOS only by the automated runs
  of `quevu-webview` and `quevu-dlg`, on Android in its emulators.
- **On macOS the menus are on the bar across the top of the screen**,
  after the menu the system names after the program. That bar holds only
  menus: an entry put straight on the bar opens a menu with that one
  entry. Marks of keys in labels (`&`) and the names of keys after a tab
  are left out.
- **On macOS the keys of the console go with Command**, as everywhere
  there: Command+C copies, Command+A selects everything and Command+F
  goes to the search box. F3 and Shift+F3 are the same on the three
  desktops.
  Command+Q and Command+W are the red button: they ask `OnClose`, or exit.
  Command+M puts the window in the Dock and Command+H hides the program.
- **On Android the window is the whole screen.** The title is at the top,
  and under it the row of tabs, when there are two or more; it slides
  sideways when they do not fit. The menus are behind the button of three
  dots next to the title: first, with a log in front, what a right click
  offers on the desktops (the entries the program gave words to), then
  the menus of the program, one inside another. A bar with a single menu
  in it shows the entries of that menu. Marks of keys (`&`) and the names
  of keys after a tab are left out.
- **On Android a log is used with the fingers.** A long press on a line
  starts a selection, and a touch on another line takes it there; a bar
  then offers to copy it or to select everything. The buttons at the foot
  of a log open the search box and hold the output; the search box has
  buttons for older and newer, and another for the range of time.
- **Back, on Android,** first closes what is open in the tab: the search
  box, a selection, or what a lent tab does with it, as a page that goes
  back. Then, on any tab but the first, it goes to the first. On the
  first it is the request to close: `OnClose`, or the end of the program
  if there is none. While the program has no window, before it calls
  `Run` or after `Quit` with `main` still going, the screen is empty (after
  `Quit` only the title is left) and Back sends it to the background. The
  program goes on: a window it opens then is there when the user comes
  back to it, and the application ends when `main` returns.
- **`Show(false)` on Android sends the screen to the background**, and
  `Show(true)` does nothing: Android lets no program bring itself to the
  front.
- **On Android light or dark, and the size of the letters, are those of
  the phone.** Changing them, or turning the phone, keeps what was on the
  screen and where the keyboard was.

### Android

On Android nobody runs a program: the system opens a screen of an
application, and the program is a library that the screen loads.
`quevu-apk`, a command of this module, makes that application, a
package (`.apk`), from the program, with no Gradle and no Android
Studio. The program is the same one: `main` opens its tabs and calls
`Run`, as anywhere else.

#### What to install

What follows was done on Windows, in PowerShell. `quevu-apk` knows where
the NDK keeps its compiler on Linux and macOS too, but it has not been
run there.

1. Go, as for any program. MinGW is not needed for Android: the C
   compiler is the one of the NDK.
2. A JDK 21 (the one tried is Temurin, from adoptium.net), unpacked in a
   folder of its own.
3. The command line tools of the Android SDK (developer.android.com/studio,
   "Command line tools only"), unpacked so that `sdkmanager` ends up in
   `cmdline-tools\latest\bin` inside the folder of the SDK.
4. With them, the rest of the SDK:

```
$env:JAVA_HOME = "$HOME\android\jdk"
$env:ANDROID_HOME = "$HOME\android\sdk"
& "$env:ANDROID_HOME\cmdline-tools\latest\bin\sdkmanager.bat" --sdk_root=$env:ANDROID_HOME platform-tools platforms/android-36 build-tools/36.1.0 ndk/30.0.16248370
```

It asks to accept the licenses: answer `y`. That version of `sdkmanager`
writes the packages with `/`; older ones with `;`, as in
`"platforms;android-36"`. Of each folder, `quevu-apk` takes the highest
version there is.

An emulator, to try without a phone (it runs x86_64, so the package is
made with `-arch amd64`):

```
& "$env:ANDROID_HOME\cmdline-tools\latest\bin\sdkmanager.bat" --sdk_root=$env:ANDROID_HOME emulator system-images/android-36/default/x86_64
& "$env:ANDROID_HOME\cmdline-tools\latest\bin\avdmanager.bat" create avd -n android36 -k "system-images;android-36;default;x86_64"
& "$env:ANDROID_HOME\emulator\emulator.exe" -avd android36
```

#### The package

From the module of the program, so that `quevu-apk` is of the same
version of quevu as the window inside it:

```
go run github.com/pablo-botella/quevu/cmd/quevu-apk -id com.example.shop -name Shop -o shop.apk ./cmd/shop
```

| Option | Effect |
|---|---|
| `-id` | The identifier of the application, one per application on the phone. Default `com.example.quevu` |
| `-name` | The name under its icon |
| `-version` | Its number, 1 by default. Android refuses to put a lower one over a higher one (`INSTALL_FAILED_VERSION_DOWNGRADE`) |
| `-arch` | `arm64`, the default, for phones; `amd64` for the emulator; `arm64,amd64` puts both in, and each device takes its own |
| `-o` | The file to write. Default `app.apk` |
| `-sdk` | The folder of the SDK. Default `ANDROID_HOME` |
| `-key` | The keystore to sign with, its password in `QUEVU_APK_PASS`. See below |
| `-args` | The arguments of the program, separated by spaces |
| `-http` | Lets the pages of a web tab be of http; Android takes only https otherwise |
| `-background` | Lets the program go on without its screen (`qandroid`, below); says what for |
| `-test` | Packs the tests of a Go package, not a program. See below |

`adb`, in `platform-tools` of the SDK, installs it, on the emulator or on
a phone with USB debugging, or with wireless debugging from Android 11:

```
adb pair <address>:<port>       # with the code of "Pair device with pairing code"
adb connect <address>:<port>    # the one "Wireless debugging" shows, another port
adb install -r shop.apk
```

**The key.** Android installs only packages that are signed. Without
`-key`, `quevu-apk` signs with a key for trials, which it makes the first
time in the folder for caches of the user (`quevu-apk/trial.keystore`)
and which is good for nothing else. An application that will be updated
is signed with a key of its own, made once and kept, and every version
with the same one: Android refuses an update signed with another
(`INSTALL_FAILED_UPDATE_INCOMPATIBLE`), and then the only way is to
uninstall it, data included. The keystore has one key, with the password
of the store, as `keytool` of the JDK makes it:

```
& "$env:JAVA_HOME\bin\keytool.exe" -genkeypair -keystore shop.keystore -alias shop -keyalg RSA -keysize 2048 -validity 10000 -dname "CN=Shop"
```

It asks for the password. `quevu-apk` reads it from the variable
`QUEVU_APK_PASS`, set before calling it with `-key shop.keystore`.

**The icon.** `quevu-apk` puts none in the package yet: Android shows
its generic one.

**Permissions.** The package asks for the Internet always. With
`-background` it asks too for what running without a screen takes:
`FOREGROUND_SERVICE`, `FOREGROUND_SERVICE_SPECIAL_USE`,
`POST_NOTIFICATIONS` and `WAKE_LOCK`. There is no way yet to ask for any
other.

#### How a program runs there

- `main` starts when the first screen is up, and its end is the end of
  the application: the screen goes first and the process after it.
- `os.Args` is the name of the program followed by what `-args` says.
- `HOME`, and the working folder, is a folder that belongs to the
  application; `TMPDIR` is its folder for caches. The local time is that
  of the phone.
- What the program prints, to its standard output or error, goes to the
  log of Android under the name `quevu`: `adb logcat -s quevu`.
- Android ends a program in the background when it wants the memory,
  and at once, without `OnClose`, when the user slides it out of the
  recent ones: what matters has to be on disk as it happens.
- A component that brings Java of its own, as `quevu-webview` and
  `quevu-dlg` do, keeps it compiled in a file called `quevu_android.dex`
  in its package: `quevu-apk` puts in the application the one of every
  package of the program.

Tests are packed with `-test`. They run when the application is opened,
and what they say is in that log:

```
go run github.com/pablo-botella/quevu/cmd/quevu-apk -test -arch amd64 -args "-test.v" -o tests.apk ./mypackage
adb install -r tests.apk
adb shell am start -n com.example.quevu/com.quevu.Screen
adb logcat -s quevu
```

#### Going on without a screen: `quevu/qandroid`

```
import "github.com/pablo-botella/quevu/qandroid"
```

Package `qandroid` is for what a program can only ask of Android. The
window needs none of it: a program imports it if it has a use for it,
and what it does is the program's to answer for. There is one thing so
far, to go on running without a screen. Android leaves alone a program
that says it is working, with a notice that is there all the time:

```go
err := qandroid.KeepRunning(qandroid.Notice{
	Title:  "Shop",
	Text:   "Watching the orders",
	Stop:   "Stop",
	Ask:    "Go on watching the orders when this screen is closed?",
	OnStop: win.Quit,
})
```

It is the user who decides. `KeepRunning` asks with the words of `Ask`,
and from Android 13 Android asks too whether the notice may be shown;
with a no to either nothing runs, and it returns `ErrRefused`. The notice
carries a button to stop, and nothing starts again by itself, neither
after that nor when the phone is turned on. `Release` ends it.

- It waits for the user, so it is not for the goroutine that calls
  `Run`, and it can only be asked with the screen open (`ErrNoScreen`).
- The package has to be made with `-background`, saying what for:
  `quevu-apk -background "Watches the orders of the shop" ...`. Without
  it, `ErrNotBuilt`. Anywhere but Android, `ErrNotAndroid`.
- `Awake` keeps the processor going while the phone sleeps; without it
  the program is still there but stands still for long stretches. It
  takes battery.
- Android can still end the program: the user can force it to stop in
  the settings, and some makers add savings of their own.

### The window

`qui.NewWindow(title)` returns the window of the process, with nothing on
it. Everything below may be called before `Run` or while the window is
open, from any goroutine. What is there before `Run` is on the window
when it first shows.

| Method | Effect |
|---|---|
| `Run()` | Puts the window on the screen and blocks until it is gone. From `main` |
| `Quit()` | Closes the window. The only way it goes away |
| `OnReady(fn)` | Runs `fn` once the window is on the screen. Never runs if it cannot be created |
| `OnClose(fn)` | Runs `fn` every time the user asks to close. The window stays until `Quit`. With none set, asking closes |
| `Show(visible)` | Hides or shows the window |
| `Icon(ico)` | Gives the window the icon of the program, from the bytes of an `.ico` file. See below |
| `Settings(id, value)` | Says how the window behaves from now on. See below |
| `Tray(on)` | An icon in the notification area to hide in when minimized: `Settings(TrayBehavior, MinimizeToTray)`, or zero |
| `SetText(id, text)` | Changes one of the texts of the window |
| `SetStats(every, format)` | How often, and how, the queues of a log are shown in the strip of its tab |
| `SetFindBudget(chunks)` | How many chunks one step of a search may examine (default 100,000) |

Closing is an event like any other. Nothing stops in order unless the
application does it in `OnClose` before calling `Quit`, and nothing stops
it from calling `Quit` at once: orderly or abrupt is its choice.

### The icon of the program

```go
//go:embed app.ico
var icon []byte

w := qui.NewWindow("Orders")
w.Icon(icon)
```

- It is the icon of the title bar, of the task bar and of the list of
  windows, and the one in the notification area while there is one.
- The bytes are those of an `.ico` file. Of the sizes it has the window
  takes the nearest to each place, and again when the scale of the
  screen changes: a file with several sizes looks well everywhere.
- It may be called at any time, before `Run` or while the window is
  there; the last one stands. With nil, or with bytes that are not an
  `.ico` file, the icon is the one the system gives every program.
- The icon the file manager shows for the program is not this one: that
  is a resource of the executable, which is the program's to add.
- On Windows only. Elsewhere `Icon` does nothing.

### Settings

How the window behaves is the application's to say, in messages of a
setting and its value:

```go
w.Settings(qui.TrayBehavior, qui.MinimizeToTray|qui.CloseToTray)
w.Settings(qui.TrayBehavior, 0) // as a window starts: no icon
```

- A setting may be sent at any time, before the window shows or while it
  runs, and as often as wanted: the last value stands. An application
  that keeps its configuration somewhere slow to reach shows the window
  first and sends the settings when it has them.
- The window stores nothing from one run to the next. Where a value is
  kept is the application's business.
- `TrayBehavior` takes `MinimizeToTray`, `CloseToTray`, both or zero.
  While any is set there is an icon in the notification area, with the
  menu of `TrayMenu`. With `MinimizeToTray` minimizing hides the window
  there; with `CloseToTray` so does asking to close it, and `OnClose` is
  not called. A window hidden there comes back when the value goes to
  zero.
- A setting this version does not know is ignored.

### Tabs

No tab is fixed. A window with none is a valid window.

```go
tab := w.OpenSource(source, qui.Weight(30))             // shows a log
tab := w.OpenSource(source, qui.Named("Orders"))        // under another name
tab := w.OpenControls("Services", qui.Weight(100))      // a table of controls
tab.Select()        // to the front
tab.ShowTime(true)  // a source tab: the time of each line in a margin
tab.Rename("Jobs")
tab.Close()
```

`Weight` says where a tab goes in the row: the heavier, the nearer the
start. Of two tabs that weigh the same, the one opened first goes first.
A tab that says nothing weighs zero, so a negative weight sends a tab
after all of those. A tab opened later takes its place among the ones
already there.

The user cannot close a tab: only the application can. A tab opened with
`Closable` carries a mark on the tab itself, an x after its name, to ask
for it:

```go
var tab *qui.ControlTab
tab = w.OpenControls("Report", qui.Closable(func() {
	if saved() {
		tab.Close()
	}
}))
```

Pressing the mark closes nothing and does not bring the tab to the front:
it runs the function, on a goroutine of its own, and the application
closes the tab or leaves it. It is said when the tab is opened, for any
kind of tab, and stays as it was said.

The application can ask which tab is in front, and hear when another
comes there:

```go
projects := map[qui.TabID]*project{}
projects[tab.ID()] = p

var current *project
save := w.Menu("Project").Add("Save", func() { saveProject(current) })
w.OnFront(func(front qui.TabID) {
	current = projects[front] // nil: what is in front is not a project
	save.SetDisabled(current == nil)
})
```

Every tab has an `ID` of its own, a `qui.TabID`, which can be compared
and used as the key of a map; zero is no tab.

`IsFront` is what the window last said: what the user did before choosing
an entry of a menu is already counted when the function of that entry
runs. After `Select` it is true once the window has done it, not at once.
`OnFront` runs its function, on a goroutine of its own, every time the
tab in front changes: the user chose another, `Select` brought it, or the
one in front was closed. It is given the tab that is in front now, or
zero if none is left.

A source tab shows a `qkernel.Source` in a pseudo-console and asks it for
everything. Closing the tab only takes it off the window: whatever feeds
the source goes on, and the same source can be opened again.

### A tab lent to a component

A component with native code of its own (a page of the web, a form) can
have a tab to itself. The window lends the place and knows nothing about
what is inside. An application does not do this by itself: it uses the
component, and the component calls

```go
tab := w.OpenHost("Docs", guest, qui.Weight(10)) // guest: a *quevu_guest, in C memory
<-tab.Done()     // over, whatever the cause: what the guest used can be freed
err := tab.Err() // nil, or why it could not be created

err := w.Call(fn, ctx)   // runs a C function on the thread of the window, and waits
err := tab.Call(fn, ctx) // the same, only while the guest of the tab is there
<-w.Done()               // the window is over, or could not be opened

for ev, ok := tab.Next(); ok; ev, ok = tab.Next() { // what the guest sends: ev.Op, ev.Data
}                                                  // false: the tab is over and all is read
```

What the two say to each other is in `quevu_guest.h`, which a component
copies into its own package: the functions of a guest (`create`,
`resize`, `show`, `focus`, `key`, `style`, `destroy`) and the place it
is given. The rules that matter:

- Everything of a guest runs on the thread of the window. Only `create`
  and what is run with `Call` may run a message loop of their own, as a
  native file dialog does. The window goes on working under it.
- Guests are created, and calls run, one at a time and in order. Closing
  a tab while something of its guest runs, and `Quit` while anything
  does, wait for it to return.
- A tab is in the row as soon as it is opened, but its guest may have to
  wait behind a dialog to be created, and until then the page is empty.
  `Select` on such a tab brings it to the front when its turn comes,
  unless another tab was chosen in the meantime.
- `Call` and the functions of a guest do not mix: calling `Call` from the
  thread of the window waits forever.
- A guest speaks to its side of the program with the `emit` of its site:
  a number and some bytes, which are copied. `Next` gives them in order,
  up to the last word said from `destroy`. It is one way: there is no
  answer. What nobody reads stays in memory and holds nobody up, so a
  component that uses `emit` has to read.
- On Windows COM is started on that thread, single-threaded, before the
  first guest or call. A program that uses neither does not pay for it.

In a build without cgo there are no tabs to lend. There `OpenHost`
returns a tab that is already over, and `Call` an error: both are
`qui.ErrNoGuests`.

### Controls

A control tab is a table with a row per control. A control has the
states and the verbs the application gives it; the window understands
none of them.

```go
c := tab.Add("Mail")
c.Set(qui.State{
	Color: qui.Amber,               // any color: qui.RGB(r, g, b)
	Blink: true,                    // the light goes on and off
	Text:  "sending 3 of 40",       // any text
	Verbs: []qui.Verb{
		{Label: "Stop", Do: stopMail},
		{Label: "Kick", Do: kickMail},
	},
})
c.Remove()
```

- `Set` says everything at once, every time the control changes: the
  light, the text and the whole list of verbs it offers from then on.
- A state with no verbs is one the user can only look at.
- `Hollow` draws the light as a ring: it is off. `Disabled` shows a verb
  that cannot be pressed.
- `Checkable` draws a verb with a box in front of its words, and
  `Checked` marks the box. It is a button like any other: pressing it
  runs `Do` and moves nothing, and the mark is the application's to move
  by setting the verbs again.
- `Do` runs on a goroutine of its own. The button does nothing else: the
  application calls `Set` with what the control shows next.
- A control whose verbs do not change keeps its buttons as they are, so
  a text that changes often does not make them flicker. Send the verbs in
  a steady order for the same reason.
- Only the verbs of the current state answer. A button of the state
  before, pressed just as it changed, asks for nothing.
- `qui.Green`, `Amber`, `Red`, `Blue` and `Gray` read well as lights. They
  are a convenience, not a list to choose from.

A control tab has verbs of its own, for what acts on the whole table,
and a line of text in its bar:

```go
tab.SetVerbs(qui.Verb{Label: "Stop all", Do: stopAll})
tab.SetNote("3 running, 1 stopped")
```

With no verbs and no note the tab has no bar.

### Menus

The window has no menu until the application gives it one.

```go
m := w.Menu("Quit")              // a menu on the bar
normal := m.Add("Normal", fn)    // an entry
m.Separator()
sub := m.Menu("More")            // an entry that opens a menu
normal.SetChecked(true)          // the mark is the application's to move
normal.SetDisabled(true)
normal.SetLabel("Normal (running)")
normal.Remove()

w.MenuBar().Add("Help", fn)      // an entry straight on the bar
w.TrayMenu().Add("Open", func() { w.Show(true) })
```

Choosing an entry runs its function and changes nothing: an entry that
carries a mark gets it, and loses it, from the application.

### Texts

A source tab does a few things by itself (it follows the output or holds
the view, it searches, it offers the history) and has to call them
something. The window holds no word of any language: the Go side hands
it English, and `SetText` changes any of them.

```go
w.SetText(qui.TextFollowing, "Siguiendo la salida")
w.SetText(qui.TextMenuCopy, "&Copiar\tCtrl+C")
w.SetText(qui.TextFound, "Encontrado %[1]q a las %[2]s")
```

The identifiers are the `Text...` constants. The ones about the outcome
of a search are formats of package `fmt` with numbered values, so a
translation can put them in another order. An entry of the menu of a
source tab whose text is set to empty is left out of the menu.

### The window of a panel

```go
err := qui.Run(title, controller, options...)
```

`Run` is the window of an application that is happy with the usual one,
built with what `Window` offers. It takes a `qkernel.Controller`, so it
shows a `*qkernel.Panel` of its own process and a `quevu-wire` client
attached to another one in exactly the same way:

- a tab called *Units*, if the controller has any, with a row for each
  unit, a button to start or stop it, and *Start all* and *Stop all*;
- a tab for each of its sources;
- a *Panel* menu with *Exit*.

Its words are English, and units and sources are read once, when the
window opens. An application that wants other tabs, states, verbs or
words builds its own with `Window`.

| Option | Effect |
|---|---|
| `WithTray()` | An icon in the notification area; closing or minimizing hides there. Windows only: elsewhere it is left out |
| `OnReady(fn)` | Runs `fn` once the window is on the screen |
| `OnClose(fn)` | What "exit" means. The window stays until `fn` returns |
| `WithMenu(label, fn)` | An entry in an *Application* menu |
| `WithStats(every)` | How often the queues of its log are shown next to each console (default 1s, 0 off) |
| `WithFindBudget(chunks)` | How many chunks one step of a search may examine |

By default exiting stops every unit in order. A controller attached to
somebody else's service passes `OnClose(func() {})`: closing that window
must not stop the service. `qui.Quit()` closes the window from the host's
side.

### Searching

When a console asks to look for a text, this package runs one step with
`qkernel.Search` on the source of that console and shows the outcome: the
lines around the match, or how far the step got. It does not search
anything itself, and it does not decide how much is searched: the budget
is a ceiling, and the stored-data provider behind the source may allow
less, or nothing.

This package has no dialogs. An application that has to ask for something
uses `quevu-dlg`, or shows a page of its own in a tab with `quevu-webview`.

### Rules and gotchas of the window

- **Call `Run` from `main`.** The window has to run on the main thread of
  the process; importing this package locks the main goroutine to it in
  an `init`. Do not call `Run` from another goroutine.
- **One window at a time per process.**
- **Nothing here stops the application.** `Quit` closes the window and
  that is all. Stopping what runs, and in what order, is done before it.
- **Providers are not an option here.** A source tab shows a
  `qkernel.Source` and asks it for everything. To let it go further back
  than the screen of its log remembers, open the source already joined
  with its providers: `qkernel.Join(screen, qkernel.Roles{...})`.
- **This package never opens the history.** It passes the source's offer
  to the window and the user's answer back; the flag that lets a request
  into the history comes only from the window.
- **`QUEVU_UI_TRACE=1`** prints every search request and its outcome to
  standard error.
- **Tests:** the parts of the C that need no window are checked in C
  (`qv_selftest.c`) and run from a Go test; the window is also
  opened for real and driven from outside the way a user would. With
  `QUEVU_UI_SHOTS=<folder>` the test saves pictures of it.
- **Internals for changes:** `door_cgo.go` is the only Go that
  touches C, one function per function of `quevu_ui.h`, and
  `door_none.go` has the same functions for a program with no window.
  Commands go down and events come up; the C never calls back. The C
  comes in two kinds. `qv_core` (strings, the text of a line, the order
  of the tabs, the model of a console) and `qv_shared` (the two one-way
  lanes) know no system: the little they need of one (locks, waiting, a
  clock, waking the window) is `qv_port`, declared in `qv.h`. The files
  that end in `_windows` are the Windows side, against Win32, and the
  ones that end in `_linux` the Linux side, against GTK 3: each has its
  `qv_port`, the window (`qv_win`, `qv_gtk`), the pseudo-console
  (`qv_view`) and the table of controls (`qv_table`). The macOS side is
  `qv_port_darwin.c` and one file of Objective-C, `qv_cocoa_darwin.m`,
  with the three in it; it keeps memory by hand, with no automatic
  reference counting. The Android side is `qv_port_android.c`,
  `qv_win_android.c` and `qv_host_android.c` (the tabs lent to
  components), `door_android.go`, which starts `main`, and the screen
  itself in Java, in `android/java`. `android/classes.sh` compiles that
  Java into `quevu_android.dex`, which is committed: run it after
  changing the Java. Go counts Android as Linux, in build tags and in
  file names, hence the `!android` of the GTK files. On Linux no
  function of GTK is called by its name: each goes through a table that
  is filled when GTK is loaded, written `G(function)(arguments)`, and
  `qv_gtk_syms.sh` writes the list of the functions used
  (`qv_gtk_syms_linux.h`) from the sources. Run it after adding a call. Chunk data and verb labels are copied
  into C memory for the length of a call. Each verb label gets a number
  of its own for the life of the window: that is how the window sees that
  the buttons of a control did not change.
- **Not here yet:** 32-bit builds, and the icon in the notification
  area outside Windows. On Android, the icon of the package and any
  permission beyond those of `-background`. On Linux the window is tried
  by hand. On macOS the
  workflow of the repository (`.github/workflows/macos.yml`) builds it and
  runs the tests that need no window; the window itself is driven by the
  tests of `quevu-webview` and `quevu-dlg`, which run on a Mac too. The
  windows of Windows and Android have tests of their own that drive them.
