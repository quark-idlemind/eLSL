# Porting elslhelper (and elslc) to Windows

This is a guide for someone who wants to run `elslhelper` -- the bridge between
`elslc` and the Second Life viewer's *External Editor* feature -- on
Microsoft Windows.  It was written by someone who does **not** have a Windows
machine, so parts of it are "here is what should work and why", not "here is
what I tested".  Treat the "known good" claims as starting points and expect to
do a little debugging.

> **STATUS: UNTESTED ON WINDOWS.**  The repository now ships a native Windows
> backend for `elslhelper` (`cmd/elslhelper/session_windows.go`), so `--gui` mode
> is supported without any external shell.  It **compiles, vets, and passes the
> cross-platform test suite**, but it has **never been run on an actual Windows
> machine**.  The Windows-specific behavior (the `cmd /S /c` quoting and the
> `os.FindProcess`-based process kill) is written to the documented Win32
> semantics but not verified end-to-end.  Please report back what you find.

The good news up front:

* Both programs are pure Go.  **They cross-compile for Windows today** (verified
  with `GOOS=windows go build`), and the helper now has a real Windows session
  backend rather than only the generic stub.
* `elslc` itself has no platform-specific code that matters -- it reads
  source, compiles it, writes output.  It should "just work" once built, with no
  Windows-specific code at all.
* `elslhelper` on Windows supports **`--gui` mode** (launch a blocking GUI/console
  editor and wait for it to exit).  The macOS/Linux **terminal-window mode**
  (the POSIX FIFO + `sh`-wrapper rendezvous) is deliberately **not** ported;
  the helper detects that and tells you to use `--gui`.

Because the Windows backend is already in the tree, there is now just **one
path**: build the two `.exe` files and run the helper in `--gui` mode -- no Git
for Windows / `sh` install required.  Section 4 documents what was implemented,
for whoever maintains it next.

Read the "How it works" section first; it explains *why* Windows is `--gui`
only.


## 1. How elslhelper works (the important background)

The Second Life viewer has an `ExternalEditor` debug setting.  You put a command
line in it with a `%s` placeholder.  Every time you open a script for editing,
the viewer writes the script to a temporary `.lsl` file and runs your command
with `%s` replaced by that file's path.  Every time your editor saves that file,
the viewer re-uploads and recompiles it.

`elslc` is a preprocessor/compiler for "enhanced LSL" (eLSL).  It cannot be
pointed at directly, because the viewer would just upload eLSL source, which
Second Life cannot compile.  `elslhelper` sits in the middle:

1. The viewer runs `elslhelper.exe "<temp>.lsl"`.
2. The helper reads the temp file and decodes it back to the original eLSL
   (peeling off any wrapper/encoding elslc added on a previous round).
3. It writes that eLSL to a **scratch** file and opens *your* editor on the
   scratch file.
4. It then watches the scratch file.  Every time you save, it runs the scratch
   file through `elslc -c -e` and writes the compiled result back over the
   viewer's temp `.lsl` file -- which the viewer then uploads.
5. When your editor exits, the helper exits.

So the helper has to do three OS-specific things:

* **(a) Launch your editor** and know when it has exited.
* **(b) Watch a file for changes** -- this is portable already (it polls with
  `os.Stat`; see `watch.go`).  No work needed.
* **(c) Run `elslc` as a child process** -- also portable already
  (`exec.Command`; see `script/comments.go:EncodeDataExternal`).  No work
  needed.

Only **(a)** has platform-specific code, and it comes in two flavors:

* **GUI mode** (`--gui`): the helper launches a *blocking* GUI editor directly
  (e.g. `code -w`, `gvim -f`) and waits for that process to exit.  This is the
  mode intended for any platform that is not macOS or Linux.
* **Terminal mode** (default on macOS/Linux): the helper opens a new terminal
  window running `vi` (or similar).  This uses a POSIX FIFO handshake, a
  `/bin/sh` wrapper script, and `kill(2)` for liveness checks.  **None of that
  exists natively on Windows.**

The existing file `cmd/elslhelper/session_other.go` is compiled on any OS that is
not macOS or Linux -- which includes Windows.  It stubs out the terminal-mode
primitives so terminal mode fails cleanly and tells you to use `--gui`:

```go
//go:build !darwin && !linux
func makeFifo(path string) error { return fmt.Errorf("named pipes are not supported ...") }
func pidAlive(pid int) bool      { return false }
func killPID(pid int)            {}
func openTerminal(...) (*exec.Cmd, error) { return nil, fmt.Errorf("... use --gui or a launcher") }
```

That is why the program builds for Windows already: these stubs satisfy the
symbols that `session.go` references.  On Windows you therefore get **GUI mode
only** out of the box -- which is fine, because GUI mode is the recommended mode
for editing SL scripts anyway.

There is exactly one catch, described next.


## 2. What was ported (and what was not)

The historical snag was that even `--gui` mode ran the editor through `sh -c`
(to word-split a command like `code -w`), and Windows has no `sh`.  That is now
handled natively: `startGUI` calls a per-platform `guiEditorCmd`, and the
Windows build (`session_windows.go`) constructs a `cmd /S /c` command line
instead of using `sh`.  **No `sh` install is needed.**

What is supported on Windows:

* **`--gui` mode** -- launch a blocking GUI or console editor and wait for it to
  exit.  This is the whole ballgame for Windows.

What is intentionally **not** ported:

* **Terminal-window mode** (the default on macOS/Linux) -- it depends on a POSIX
  FIFO handshake, a `/bin/sh` wrapper script, and `kill(2)`.  On Windows the
  helper's `makeFifo` returns an error, so terminal mode fails immediately with
  a message telling you to use `--gui`.  See section 4.3 for why porting the
  FIFO rendezvous is not worth it.

So on Windows you must pass `--gui` (and pick a blocking editor).  The rest of
this section walks through building and configuring; section 4 documents the
implementation for maintainers.


## 3. Build and run on Windows

### 3.1 Build the two executables

On any machine with Go installed (it does not have to be Windows; you can
cross-compile from Mac/Linux):

```sh
cd eLSL
GOOS=windows GOARCH=amd64 go build -o elslc.exe   ./cmd/elslc
GOOS=windows GOARCH=amd64 go build -o elslhelper.exe  ./cmd/elslhelper
```

If you are building *on* Windows, just:

```bat
go build -o elslc.exe   .\cmd\elslc
go build -o elslhelper.exe  .\cmd\elslhelper
```

Put both `.exe` files in a directory and add that directory to your `PATH`
(or plan to pass `--elslc` explicitly, see 3.3).  The helper locates
`elslc` via `exec.LookPath("elslc")`, which on Windows automatically looks
for `elslc.exe` on `PATH`.

### 3.2 Pick a *blocking* GUI editor

GUI mode waits for the editor process to exit to know the session is over, so
you must use an editor that **stays in the foreground until you close the file**.
Good choices:

| Editor          | Blocking command            | Notes                                   |
|-----------------|-----------------------------|-----------------------------------------|
| VS Code         | `code -w`                   | `-w`/`--wait` is essential              |
| gVim            | `gvim -f`                   | `-f` = foreground, do not fork          |
| Sublime Text    | `subl -w`                   | `-w`/`--wait`                           |
| Notepad++       | (see note)                  | does **not** block well; avoid          |

Plain `notepad.exe` does block (it does not return until you close the window),
so `--editor notepad` is a zero-install option for a quick test, though it is a
poor code editor.

### 3.3 Configure the Second Life viewer

In the viewer, set the `ExternalEditor` debug setting to run the helper.  Use
full paths and quote `%s`:

```
"C:\Tools\elslhelper.exe" --gui --editor "code -w" "%s"
```

If `elslc.exe` is not on `PATH`, add `--elslc`:

```
"C:\Tools\elslhelper.exe" --gui --elslc "C:\Tools\elslc.exe" --editor "code -w" "%s"
```

Notes:

* The viewer runs this command **directly** (no shell of its own), so the
  quoting you see here is what the viewer's own parser gets.  Keep the paths
  quoted.
* `%s` is replaced by the viewer's temp file path; keep it quoted because it can
  contain spaces.
* Everything before `%s` is fixed helper configuration.

### 3.4 Try it

Open a script in the viewer.  A VS Code (or your chosen editor) window should
appear on the decoded eLSL.  Edit, save, and watch the viewer recompile.  Close
the editor window to end the session.

If nothing happens, see the Troubleshooting section (5).


## 4. What the Windows backend does (for maintainers)

This section documents the code that now ships in the tree, so the next person
to touch it knows how it hangs together.  **All of it is UNTESTED on Windows**
(see the status note at the top).

### 4.1 The `guiEditorCmd` seam

`startGUI` (in the shared `session.go`) no longer builds the editor command
itself.  It calls a per-platform `guiEditorCmd(editor, scratch)`:

```go
// session.go (shared)
func startGUI(cfg *Config, scratch string) (*Session, error) {
	cmd := guiEditorCmd(cfg.Editor, scratch) // platform-specific
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	s := &Session{done: make(chan struct{}), pid: cmd.Process.Pid, cmd: cmd}
	go func() { _ = cmd.Wait(); close(s.done) }()
	return s, nil
}
```

* `session_posix.go` (`//go:build !windows`) keeps the original behavior:
  `exec.Command("sh", "-c", editor+" "+shQuote(scratch))`.  This covers macOS,
  Linux, and any other Unix.
* `session_windows.go` (`//go:build windows`) builds a `cmd /S /c` line instead
  and passes it via `SysProcAttr.CmdLine` so Go's own argument quoter does not
  re-escape it:

  ```go
  func guiEditorCmd(editor, scratch string) *exec.Cmd {
      // Result: cmd /S /c "<editor> "<scratch>""
      line := `cmd /S /c "` + editor + ` "` + scratch + `""`
      cmd := exec.Command("cmd")
      cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
      return cmd
  }
  ```

  The `/S` flag is the important part: it gives `cmd.exe` *deterministic* quote
  handling -- strip exactly the first and last quote of the remainder, run the
  rest verbatim.  Wrapping the whole command in one outer pair of quotes then
  preserves any inner quoting, so both an editor path with spaces
  (`"C:\Program Files\...\Code.exe" -w`) and a scratch path with spaces survive.
  This is the piece most likely to need real-Windows tuning; if an editor
  refuses to launch, dump `line` and check how `cmd.exe` is parsing it.

### 4.2 `pidAlive` / `killPID` / `makeFifo` / `openTerminal` on Windows

`session_windows.go` also supplies the four symbols that `session.go` references
but that are otherwise POSIX-only.  To avoid a duplicate-definition clash, the
generic `session_other.go` build tag was changed from `!darwin && !linux` to
`!darwin && !linux && !windows`, so the Windows file owns these on Windows:

* `makeFifo` returns an error -- this is what makes terminal mode fail cleanly
  and steer the user to `--gui` (`startTerminal` calls `makeFifo` first).
* `openTerminal` also returns an error (belt-and-suspenders; unreachable while
  `makeFifo` fails first).
* `pidAlive` is a stub returning `false`.  It is only used by the terminal-mode
  liveness poll, which never runs on Windows, and GUI mode waits on the editor
  via `*exec.Cmd.Wait` instead.  A real implementation would
  `OpenProcess` + `GetExitCodeProcess` via `golang.org/x/sys/windows`; that
  dependency is deliberately **not** added for code that cannot execute here.
* `killPID` uses `os.FindProcess(pid).Kill()`, which maps to `TerminateProcess`
  on Windows and needs no extra dependency.  GUI cleanup also kills the
  `*exec.Cmd` child directly, so this is a backstop.

### 4.3 Terminal-window mode on Windows (why it is not ported)

Full terminal mode on macOS/Linux relies on three POSIX things:

* a **FIFO** (`syscall.Mkfifo`) used as a startup handshake so the helper learns
  the editor's PID,
* a **`/bin/sh` wrapper script** that sets the window title/colors via OSC
  escapes, `cd`s to the work dir, reports its PID, and `exec`s the editor,
* **`kill(2)`** to watch that PID.

Recreating all of that on Windows is possible but not worth it.  If you want a
terminal editor (e.g. Vim in a console window), the pragmatic Windows approach
is to **skip the FIFO entirely** and launch a *blocking* console via
`cmd /c start /wait`:

```
start /wait cmd /c vim "<scratch>"
```

You would add a `session_windows.go` `openTerminal` that runs something like
`exec.Command("cmd", "/c", "start", "/wait", "cmd", "/c", editor, scratch)` and
signals `Done` when that command returns -- i.e. treat it like GUI mode with a
console editor, not like the POSIX FIFO dance.  Because you can wait on the
child directly, you do not need `makeFifo`/`pidAlive` at all for this.

Given how much simpler GUI mode is, that is why the shipped backend does **not**
port the FIFO rendezvous.  If you truly want a console/Vim experience, run the
console editor as a *blocking GUI editor* -- e.g. set
`--editor "cmd /c start /wait cmd /c vim"` -- rather than reviving terminal mode.

### 4.4 Building and testing

The whole thing cross-compiles from any OS:

```sh
GOOS=windows GOARCH=amd64 go build -o elslhelper.exe ./cmd/elslhelper
GOOS=windows GOARCH=amd64 go vet ./cmd/elslhelper
```

The shared unit tests pass on the host (`go test ./cmd/elslhelper/...`); they do
not exercise the Windows-only `guiEditorCmd`, which is why it is flagged
UNTESTED.  A good first real-Windows check is to run the helper by hand against
a `.lsl` file (see the `--log -` tip in section 5) before wiring it into the
viewer.


## 5. Runtime gotchas / troubleshooting

* **Where do the logs go?**  The helper has no controlling terminal, so it logs
  to a file, by default `%LocalAppData%`-style under the XDG fallback
  (`~/.cache/elsl/elslhelper.log`, which on Windows resolves under your user
  profile).  To see errors immediately while debugging, pass `--log -` to send
  the log to stderr, and run the helper by hand from a console:
  ```
  elslhelper.exe --gui --log - --editor "code -w" "C:\path\to\some.lsl"
  ```
  Run it against a real `.lsl` file to reproduce what the viewer does.

* **`terminal mode is not supported on Windows...`** -- you did not pass
  `--gui`.  Windows only supports GUI mode; add `--gui` to the `ExternalEditor`
  command (see 3.3).

* **The editor will not launch / launches with a garbled path** -- this is the
  most likely place the UNTESTED `cmd /S /c` quoting (4.1) bites.  Run the helper
  by hand with `--log -`, and if needed simplify the editor command (put the
  editor on `PATH` so `--editor "code -w"` needs no path quoting).

* **The editor opens but saving does nothing** -- your editor is not writing the
  same scratch file, or is saving via a rename the poller misses.  The poller
  handles atomic-rename saves, but confirm the editor is actually saving to the
  path it was given, not a copy.  Check the log.

* **The session never ends / helper never exits** -- your editor is not
  blocking.  Use a `-w`/`--wait`/`-f` flag (3.2).  Non-blocking editors return
  immediately and the helper thinks you closed the file.

* **`elslc` not found** -- put `elslc.exe` on `PATH` or pass
  `--elslc "C:\...\elslc.exe"`.

* **Home directory / config paths.**  The code derives the home directory from
  `$HOME` first, falling back to the OS user's home (`user.Current().HomeDir`),
  which is correct on Windows.  Config, data, and log locations honor the XDG
  environment variables (`XDG_CONFIG_HOME`, `XDG_DATA_HOME`, `XDG_CACHE_HOME`)
  if set, otherwise the `~/.config`, `~/.local/share`, `~/.cache` fallbacks
  under that home.  A config file is entirely optional; you can drive everything
  from the `ExternalEditor` command line.  If you want a config file, its
  default path is `%HOME%\.config\elslc\helper.conf` -- or set
  `ELSL_HELPER_CONFIG` to point wherever you like.

* **Path separators.**  Paths inside the code use `filepath.Join`, which is
  Windows-aware, so backslash paths are handled.  The only forward-slash
  literal is the built-in default `Home + "/bin/elslc"` in
  `script/comments.go`, but that default is overridden by the `exec.LookPath`
  result and by `--elslc`, so it does not bite you as long as `elslc.exe`
  is discoverable.

* **Line endings.**  `elslc` accepts LF, CRLF and lone-CR input and compiles all
  three to the same bytes; the output is always LF.  (The exception, C56: a
  carriage return INSIDE a string literal is a character, not a line ending --
  SL keeps the byte -- so a literal that spans two lines differs between a CRLF
  file and an LF one, as it should.)  This is worth stating
  because it was NOT true until C54 was fixed: a CRLF file did not compile at
  all, and failed with a syntax error pointing at line 2 that said nothing about
  line endings.  Anything of that vintage running on Windows would have looked
  like a compiler that could not read a perfectly ordinary script.

  LSL source still round-trips through the HELPER as bytes, so if you see odd
  diffs, make sure your editor is not rewriting line endings on every save
  (which would cause a re-upload on each save even with no real change --
  annoying but not broken).


## 6. Summary / suggested order of work

1. Cross-compile `elslc.exe` and `elslhelper.exe` (they build as-is; the
   Windows session backend already ships in `cmd/elslhelper/session_windows.go`).
2. Put both `.exe` files on `PATH` (or plan to pass `--elslc`).
3. Set the viewer's `ExternalEditor` to
   `"C:\...\elslhelper.exe" --gui --editor "code -w" "%s"` and open a script.
4. Before trusting it, run the helper by hand with `--log -` against a `.lsl`
   file and confirm the editor launches and saves round-trip (this is where the
   UNTESTED `cmd /S /c` quoting would first show a problem).

No `sh` install is required.  `elslc` itself needs zero changes -- it is a
batch CLI with no OS-specific behavior on the paths that matter.  **Remember the
Windows backend has not been run on real Windows; expect to debug the editor
launch quoting and report back.**
