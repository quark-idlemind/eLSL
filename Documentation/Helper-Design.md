# lslparse Editor Helper -- Design

This document specifies a helper program that bridges **lslparse** into the
Second Life viewer's *external editor* feature.  It is the implementation
design for the requirements in `Helper.md` (repo root).

The helper supports **macOS** and **Linux**.  The two builds are identical
except for one thing: how a terminal window (or editor) is spawned.  That
single difference is isolated behind a build-tagged function; everything else
is shared.

--------------------------------------------------------------------------

## 1. Role and lifecycle

The SL viewer's `ExternalEditor` debug setting is configured to launch the
helper, passing the path of a temporary `.lsl` file via `%s`:

```
/Users/me/bin/lslhelper "%s"
```

The viewer launches a **fresh helper process per edit session** (each time the
user opens a script's external editor).  A helper is therefore short-lived and
owns exactly one script.  Multiple open scripts => multiple helpers, each with
its own editor window and its own scratch file.  Two helpers launched on the
*same* viewer temp file (the user clicked Edit twice on one script) share one
scratch file rather than forking private copies -- see Section 6.  Each helper
cleans up after itself on exit; the scratch file itself is removed by the last
session sharing it.

High-level flow:

1. Read the viewer's temp `.lsl` file.
2. Decode it back to the original eLSL (peel obfuscation, then the comment
    wrapper).  Decide whether this script is "enhanced" (opt-in marker).
3. Write the eLSL to a new scratch file (`*.elsl`) in the temp dir.
4. Spawn the user's editor on the scratch file (terminal on macOS/Linux, or a
    GUI editor directly).
5. Watch the scratch file.  On each save, run it through
    `lslparse -c -e [--path NAME] [--obs]` and write the result back to the
    viewer's temp `.lsl` file (which the viewer re-uploads/compiles).
6. When the editor/terminal exits, do a final encode, clean up, and exit.

Non-enhanced scripts are handled transparently: the helper still launches the
editor, but on save it copies the bytes straight back without invoking
lslparse (see Section 6).

--------------------------------------------------------------------------

## 2. Repository placement and build

There is no `cmd/` tree yet; introduce one.

```
cmd/lslhelper/
  main.go            - flag parsing, orchestration, the supervise loop
  decode.go          - decodePipeline(fileData) -> (elsl []byte, enhanced bool)
  encode.go          - encode(elsl) -> ([]byte, error)  (wraps EncodeDataExternal)
  watch.go           - poll-based file watcher + debounce
  name.go            - script-name extraction from the temp filename
  scratch.go         - scratch-file naming + shared-session markers (Section 6)
  session.go         - Session type, FIFO rendezvous + PID watcher, direct/GUI launch
  session_unix.go    - //go:build darwin||linux -- mkfifo + kill(0) primitives
  session_darwin.go  - //go:build darwin   -- open a Terminal window
  session_linux.go   - //go:build linux    -- open a terminal emulator
  session_other.go   - //go:build !darwin&&!linux -- stubs (terminal mode unsupported)
  *_test.go
```

Module import path: `github.com/quark-idlemind/elsl/cmd/lslhelper`.
Build: `go build -o ~/bin/lslhelper ./cmd/lslhelper` (add a target to the
top-level Makefile).  The OS split is handled by Go build tags, so each binary
compiles in only the launcher it needs.

--------------------------------------------------------------------------

## 3. Required library change (the "trivial" bit)

`script.EncodeDataExternal` currently hardcodes `Home+"/bin/lslparse"`.  Two
small, low-risk changes to `script/comments.go` (only tests call this function
today):

### 3.1 Configurable binary path (essential)

```go
// LSLParse is the path to the lslparse executable invoked by
// EncodeDataExternal.  It defaults to $HOME/bin/lslparse; callers (e.g. the
// editor helper) may override it with an absolute path or one resolved via
// exec.LookPath.
var LSLParse string

func init() {
    Home = os.Getenv("HOME")
    if Home == "" {
        if u, _ := user.Current(); u != nil {
            Home = u.HomeDir
        }
    }
    LSLParse = Home + "/bin/lslparse"
}
```

(`LSLParse` is assigned inside `init()`, after `Home`, because a package-level
initializer would run before `Home` is set.)

### 3.2 Return an error (recommended)

So the helper can tell when the lslparse *binary itself* could not be run
(missing/crashed) from a normal run.  Note this is **not** about compile
errors: with `-e`, lslparse exits 0 and emits compile errors as comments
(Section 9), so the error return fires only on an execution failure.

```go
func EncodeDataExternal(data []byte, flags ...string) ([]byte, error) {
    cmd := exec.Command(LSLParse, flags...)
    var stdout, stderr bytes.Buffer
    cmd.Stdout, cmd.Stderr, cmd.Stdin = &stdout, &stderr, bytes.NewReader(data)
    if err := cmd.Run(); err != nil {
        var w bytes.Buffer
        fmt.Fprintf(&w, "// Failed: %v\n", err)
        w.Write(stderr.Bytes())
        w.Write(stdout.Bytes())
        return w.Bytes(), err
    }
    out := stdout.Bytes()
    for len(out) > 1 && out[len(out)-1] == '\n' && out[len(out)-2] == '\n' {
        out = out[:len(out)-1]
    }
    return out, nil
}
```

Only `script/comments_test.go` (two call sites) needs the extra return value.
If you prefer to keep the single-return signature, the helper can instead
detect failure by the `Failed:`/`// Failed:` sentinel prefix -- functional but
less clean.  The path var (3.1) is the only strictly required change.

--------------------------------------------------------------------------

## 4. Configuration

Resolution order for each setting: command-line flag > environment variable >
auto-detected default.

| Setting    | Flag           | Env                    | Default                                   |
|------------|----------------|------------------------|-------------------------------------------|
| editor     | `--editor`     | `$VISUAL`, `$EDITOR`   | `vi`                                      |
| terminal   | `--terminal`   | `$LSL_HELPER_TERMINAL` | macOS: Terminal.app; Linux: autodetect    |
| title      | `--title`      | --                     | `%s` (the script name; `%s` = name, empty disables) |
| term-profile | `--term-profile` | --                 | (none; named profile / macOS settings-set)        |
| bg / fg    | `--bg` / `--fg`| --                     | (none; OSC color, ignored by Terminal.app)        |
| workdir    | `--workdir`    | --                     | the mirror dir (`<data-dir>/mirror`)              |
| gui mode   | `--gui`        | --                     | off (use a terminal)                      |
| lslparse   | `--lslparse`   | `$LSLPARSE`            | `exec.LookPath("lslparse")`, else `$HOME/bin/lslparse` |
| name-regex | `--name-regex` | --                     | (none; built-in `sl_script_` heuristic)   |
| path-sep   | `--path-sep`   | --                     | off; bare `--path-sep` = `;` (Section 8.1) |
| always     | `--always`     | --                     | off (transform only magic scripts)        |
| obfuscate  | `--obs`        | --                     | off                                       |
| extra args | `--flags`      | --                     | (none, e.g. `--norc`, `-D NAME=VAL`)      |
| poll       | `--poll`       | --                     | 250ms                                     |
| log        | `--log`        | `$LSL_HELPER_LOG`      | `$XDG_CACHE_HOME/lslparse/lslhelper.log` (else `~/.cache/...`); shared, `O_APPEND` |
| keep       | `--keep`       | --                     | off (delete scratch file on exit)         |
| new-script | `--new_script` | --                     | (none; keep the viewer's default template) |
| save       | `--save`       | --                     | none (retain nothing)                     |
| history-save | `--history-save` | --                | same as `save`                            |
| mirror     | `--mirror`     | --                     | off                                       |
| history    | `--history`    | --                     | off                                       |
| data-dir   | `--data-dir`   | `$XDG_DATA_HOME`       | `$XDG_DATA_HOME/lslparse` else `~/.local/share/lslparse` |

`--flags`, `--save`, and `--history-save` are list options: each accepts a
comma- or whitespace-separated value and may be repeated, so `--save lsl,elsl`
and `--save lsl --save elsl` are equivalent (and likewise in the config file).
`save` and `history-save` additionally understand `both` (= `lsl,elsl`) and
`none`.

`save` and `history-save` are independent: `save` governs what `mirror/`
holds, `history-save` governs what `history/` holds.  `history-save` defaults
to `save`'s value (even when `save` is `none`), but an explicit `history-save`
-- including `none` -- overrides that default.  For example, `save = both`
with `history-save = lsl` keeps both `.elsl` and `.lsl` in the mirror (handy
for reading the source) but only `.lsl` in history (which already has all the
information needed to look back at a previous version).

The opt-in marker is **not** configurable: it is fixed at `//@` to match
lslparse's lexer (which treats `//@` at column 0 as a `MAGIC` token), so the
helper and lslparse cannot disagree about which scripts are enhanced.

The helper resolves `--lslparse` once at startup and assigns it to
`script.LSLParse`.

Linux terminal autodetect order: `$LSL_HELPER_TERMINAL`, then the first of
`x-terminal-emulator`, `gnome-terminal`, `konsole`, `xterm` found on `PATH`.
Because terminals disagree on the "run this command" flag (`-e` vs `--` vs
`-x`), the resolved terminal carries its own argv template (Section 7.2).

### 4.1 Config file and custom launcher

The config file is `$XDG_CONFIG_HOME/lslparse/helper.conf` (default
`~/.config/lslparse/helper.conf`), read first and then layered over by a
`$LSL_HELPER_CONFIG` or `--config` file.  Format is `key = value`, one per
line, where `key` is an option's long name; `#` comments (whole-line or
trailing) and blank lines are ignored, `\X` is a literal `X`, and a
double-quoted value is kept verbatim; `~` and `$VARS` are expanded in path
values.  Every key in the Section 4 table is also a config key.

Precedence per setting is: **flag > config file > environment > built-in
default**.  The option struct (`Config` in `config.go`) is both the
command-line option set parsed by `github.com/pborman/options` and the resolved
configuration: env vars and built-in defaults pre-set the struct fields, the
config file is applied over them via an `options.Flags` reader before the
command line is parsed (so an explicit flag wins), and a few fields are
normalized afterwards (path expansion, `--flags`/`--save` splitting).  The
config file beating the environment is deliberate: a stray global `$EDITOR`
should not override a helper config the user wrote on purpose.

The `launcher` key lets the user replace the platform launcher entirely with
their own script.  The contract is intentionally minimal: **the launcher
receives exactly one argument -- the path of a shell script -- and must run it
in a new terminal window** (effectively `sh "$1"`).  That shell script is the
helper's generated wrapper (Section 7.1), which reports the editor PID over the
FIFO rendezvous, so the completion signal keeps working regardless of how the
window is opened.
A launcher ending in `.scpt`/`.applescript` is run via `osascript <launcher>
<arg>` (the path arrives as `item 1 of argv`); anything else is executed
directly.  Example `helper.conf`, `launch-linux.sh`, and
`launch-macos.applescript` ship in `cmd/lslhelper/examples/`.

### 4.2 New-script template (`--new_script`)

When the viewer creates a brand-new script, its temp file starts out as the
viewer's built-in template -- the literal "Hello, Avatar!" / "Touched." script
in `cmd/lslhelper/default_script.go` (`defaultScript`), byte-for-byte. Without
`--new_script` the helper edits that template as-is, like any other script.

With `--new_script=PATH` set, the helper compares the just-read viewer file
against `defaultScript` *before* the decode pipeline (Section 5) runs. On an
exact match, it substitutes the contents of `PATH` in place of the viewer's
data, so the editor opens the user's own starter script instead of the
viewer's template. If `PATH` cannot be read, the viewer's original template is
kept, prefixed with a `// <error>` comment line so the failure is visible in
the editor.

This substitution only fires for an unmodified default template -- any other
script (including one the user has already started editing) is left alone.

--------------------------------------------------------------------------

## 5. Decode pipeline

`decodePipeline(fileData) -> (elsl []byte, enhanced bool)`:

```
1. decoded, _ := code.Decode(fileData)          // peels //64 obfuscation; else passthrough
2. elsl, wrapped := script.DecodeData(decoded)  // peels //##-- comment wrapper; else passthrough
3. enhanced := wrapped || hasMagic(elsl, magicMarker)   // magicMarker == "//@"
4. return elsl, enhanced
```

Why this order:

* `code.Decode` only acts on a leading `//64`; on anything else it returns the
   input unchanged, so it is safe to always call.  In the obfuscated upload
   form, the original source is the `//64...` block and decoding yields the raw
   eLSL directly (no comment wrapper), so step 2 then passes through.
* `script.DecodeData` peels the `//##-- Start ... End` wrapper and strips the
   `// ` line prefix.  On unwrapped input it passes through.
* "Enhanced" is true if the file was wrapped/obfuscated by lslparse (so
   `wrapped` is set), or its source carries the opt-in magic -- matching
   `Helper.md`'s "magic comment" gate.  `hasMagic` matches any line that, after
   leading whitespace, begins with `magicMarker` (the fixed `//@`),
   generalizing `script.IsEnhanced`'s built-in `//@ pre:` check.  The marker is
   a constant, not a setting, so it always agrees with lslparse's lexer.

This is pure and trivially unit-testable (Section 12).

--------------------------------------------------------------------------

## 6. Scratch file and the magic gate

The decoded eLSL is written to `os.TempDir()/<name>-<hash>.elsl`, where
`<name>` is the script name from Section 8 (falling back to `script`) and
`<hash>` is a short hash of the viewer temp file's path.  The editor edits
*this* file; the viewer's `.lsl` file is machine-owned and only written by the
helper, so there is no edit feedback loop (the two paths are always distinct).

The scratch name is deliberately a pure function of the viewer path, not of
the helper's PID: the viewer's temp filename is itself deterministic per
script (its hex suffix is `MD5(object_uuid + "_" + item_uuid)`, built by
`LLScriptEdContainer::getTmpFileName` in llpreviewscript.cpp -- not random),
so clicking Edit twice, or closing and reopening the script editor, hands
every helper the same viewer temp file, and they all must land on the
**same** scratch file.  (With per-PID names, two editors silently edited two
diverging copies and the later save clobbered the earlier one.)  The second
editor opens the file the first is already editing, so a decent editor raises
its already-in-use warning (vi's swap file) and the user knows.  The hash
keeps distinct scripts that share a display name -- every "New Script" --
from colliding, since their viewer temp paths differ.

Concurrent sessions coordinate through per-PID markers (`<scratch>.<pid>.lock`,
scratch.go): a helper that finds a marker whose PID is still alive treats the
scratch as shared -- it does *not* rewrite the file (the live editor may hold
saved work the viewer file has not caught up with) -- and on exit only the
last session out deletes it.  Markers of dead PIDs are swept on sight, so a
crashed helper cannot wedge the scheme.  The terminal-mode fifo and `run.sh`
carry the helper's PID in their names so two sessions' launch handshakes stay
independent (Section 7.1).

Two save behaviors, chosen at startup from `enhanced` (and `--always`):

* **Enhanced (transform):** on save, run lslparse and write the compiled,
   comment-wrapped result back to the viewer file (Section 9).
* **Not enhanced (passthrough):** on save, copy the scratch bytes verbatim to
   the viewer file -- no lslparse.  This lets a single helper serve as the
   external editor for *all* scripts while transforming only the opted-in ones.

`--always` forces transform mode even without the magic marker.

A script that started without the marker can opt in mid-session: on each
save, if the first line (after leading whitespace) begins with the magic
marker, that save is transformed regardless of the startup `enhanced` value.
This lets a user add `//@` to a plain script and have the very next save
compiled, without restarting the helper.

A `//@ lib` directive (anywhere in the source) is the explicit *opt-out*: it
marks the script as a **library** and forces passthrough on that save and every
later one, overriding `enhanced`, `--always`, and a wrapper round trip.  It is
the way to keep a `//@`-named script (Section 8) out of lslparse: `//@ path:`
names *and* transforms, `//@ lib:` names *without* transforming.  The path after
`lib:` is optional (`//@ lib` alone opts out without naming the script).

--------------------------------------------------------------------------

## 7. Launching the editor (the only platform-specific code)

### 7.1 The Session abstraction and the completion signal

The hard cross-platform problem is knowing when the user is *done* editing so
the helper can exit.  Terminal launchers often return immediately (the terminal
forks a server), so waiting on the *launched* PID is unreliable -- it is the
terminal spawner, not the editor.

Solution: a **FIFO rendezvous** that hands the helper the editor's real PID,
which it then watches for liveness.  The wrapper optionally sets terminal
appearance via OSC escapes (so several scripts open at once are
distinguishable), writes its own PID -- which `exec` turns into the editor's --
to a named pipe, and then becomes the editor:

```sh
cd "$WORKDIR"                     # optional; see workdir below
printf '\033]11;%s\007' "$BG"     # optional; OSC 11 = background color
printf '\033]10;%s\007' "$FG"     # optional; OSC 10 = foreground color
printf '\033]0;%s\007'  "$TITLE"  # optional; OSC 0  = window title
echo $$ > "$FIFO"
exec "$EDITOR" "$ELSL"
```

The **working directory** (`--workdir`, default the mirror dir) is applied in
two places, because the helper's two children are reached differently: the
helper itself `os.Chdir`s into it (after resolving the viewer path to absolute),
so `lslparse` -- a direct child fed source on stdin with no file path --
resolves a relative `#include` and `.lslrc` there rather than against the
unpredictable directory the viewer launched the helper in (and a `--gui` editor,
also a direct child, inherits it); a terminal editor runs in a fresh shell that
does *not* inherit that cwd (macOS `do script` starts at `~`), so the wrapper's
own `cd` above covers it uniformly.

The title defaults to the script name (configurable via `--title`, where `%s`
is the name and an empty value disables it); `--bg`/`--fg` are off by default.
These are OSC escapes rather than terminal CLI flags because that is the form
honored most uniformly (xterm, gnome-terminal, konsole, iTerm).  Each value is
passed as a `printf` argument (not interpolated into the format) and has control
bytes stripped, so a crafted `//@ path:` name or color cannot inject escape
sequences.  Two caveats: a full-screen editor that manages its own title
(notably `vim`) overwrites the OSC title -- simpler editors keep it, and the
scratch filename carries the name regardless -- and **Terminal.app ignores OSC
10/11**, so on macOS color (and the title, locked) come from a settings-set
applied via AppleScript instead (Section 7.3), selected with `--term-profile`.
On Linux/konsole `--term-profile` maps to the terminal's `--profile`.

The helper `mkfifo`s the pipe, writes this wrapper to a small `run.sh` (avoids
shell-quoting hell across AppleScript/terminal argv), `chmod 0700`s it, and asks
the platform launcher to open a window running `run.sh`.  A goroutine opens the
FIFO for reading -- which blocks until the wrapper opens it for writing, i.e.
the startup handshake -- and reads the PID.  The helper `select`s that PID
against a `rendezvousTimeout` (30s): if it never arrives the terminal almost
certainly failed to launch, so the helper removes its files and exits with a
logged error instead of hanging.  Once the PID is read, the FIFO is deleted and
a poll loop calls `kill(pid, 0)`; when that returns `ESRCH` the editor is gone
and `done` closes.

```go
type Session struct {
	done  chan struct{}
	pid   int       // editor PID, watched for liveness
	runSh string    // generated wrapper script
	cmd   *exec.Cmd // launched child, reaped/killed by the helper
}
func (s *Session) Done() <-chan struct{} { return s.done }
```

Why this over the previous sentinel-file approach (a `trap 'rm -f $S' EXIT`
removed by the inner shell): the trap never fires on `SIGKILL`, so a
force-killed editor left the helper polling forever; `kill(pid, 0)` detects the
process is gone no matter how it died.  Closing the FIFO and `exec`ing also
leaves exactly **one** process to watch, so nothing depends on what the editor
does with an inherited descriptor.  The trade is a small PID-reuse window (the
OS could recycle the PID within a poll tick) and that the rendezvous read
goroutine stays parked in `open(2)` if the wrapper never runs -- harmless, since
that path is fatal and the helper exits.  The launched child (`cmd`) is reaped
with a background `cmd.Wait()` so a launcher that runs the wrapper as a direct
child of the helper cannot leave a zombie (a zombie answers `kill(0)` as alive).

`--gui` mode skips the terminal entirely and runs the editor as a foreground
child (`exec.Command(editor, "--wait"?, elsl)`); `done` closes on `cmd.Wait()`.
This suits GUI editors with a blocking flag (`code -w`, `subl -w`, `mate -w`).
No FIFO is needed in that path.

### 7.2 Linux -- `session_linux.go`

```go
// openTerminal runs scriptPath inside a new terminal window.
func openTerminal(terminal, scriptPath string) (*exec.Cmd, error)
```

Resolve `terminal` (Section 4) to an argv template:

| terminal             | argv                                              |
|----------------------|---------------------------------------------------|
| xterm                | `xterm -e sh <script>`                            |
| gnome-terminal       | `gnome-terminal [--profile NAME] --wait -- sh <script>` |
| konsole              | `konsole [--profile NAME] -e sh <script>`         |
| x-terminal-emulator  | `x-terminal-emulator -e sh <script>`              |

A non-empty `--term-profile` adds `--profile NAME` for gnome-terminal and
konsole (which carry color/font/size in named profiles); xterm and most others
have no portable profile flag, so it is ignored there -- use `--launcher` for
full control.  Start it with `exec.Command(...).Start()`.  The launched child is
the terminal spawner, not the editor; the helper watches the editor PID from the
rendezvous for completion and keeps the `*exec.Cmd` only to reap it and to kill
it on its own shutdown.

### 7.3 macOS -- `session_darwin.go`

```go
func openTerminal(cfg *Config, runSh, title string) (*exec.Cmd, error)
```

A fixed AppleScript is piped to `osascript -` on **stdin**, with the dynamic
values passed as **argv** -- so they need no AppleScript-literal quoting -- and
the one place a value re-enters a shell uses `quoted form of`, AppleScript's
built-in POSIX quoter.  Nothing depends on escaping a path or title, so a name
with a space or quote is safe regardless of how Second Life formats the temp
file:

```applescript
on run argv  -- {runSh, title, profile}
    tell application "Terminal"
        activate
        set w to do script ""                          -- empty window first
        if (item 3 of argv) is not "" then
            try
                set current settings of w to settings set (item 3 of argv)
            end try
        end if
        if (item 2 of argv) is not "" then
            set title displays custom title of w to true   -- lock it
            set custom title of w to (item 2 of argv)
        end if
        do script ("exec /bin/sh " & quoted form of (item 1 of argv)) in w
    end tell
end run
```

Two deliberate choices: the window is configured **before** the command runs
(so the editor starts already themed and titled -- no `delay` band-aid), and the
title is a **locked custom title**, which Terminal.app honors over the app's own
title escapes -- so unlike the Linux OSC title, `vim` cannot override it.  Color,
font, and size come from the named **settings-set** (`--term-profile`), the one
mechanism Terminal.app exposes for them (it ignores OSC 10/11).  Per-window `set
current settings` is used rather than swapping global `default settings`, because
helper instances run concurrently and a global swap would race.

`osascript` returns immediately, which is fine -- the editor PID from the
rendezvous, not this process, is the source of truth.  `--gui` selects the
direct path (e.g. `open -a "Visual Studio Code" -W` or `code -w`); a `--launcher`
takes over entirely for iTerm or a bespoke setup.

This is the *entire* macOS/Linux difference: one `openTerminal` function (the
FIFO/`kill(0)` primitives are shared in `session_unix.go`, with `session_other`
stubs that make terminal mode fail cleanly elsewhere -- use `--gui`).

--------------------------------------------------------------------------

## 8. Script naming (--path)

The name is resolved from two sources, in order:

1. **A name the script declares for itself** via a directive line
    `<magic> path: NAME` or `<magic> lib: NAME` (e.g. `//@ path: project/Greeter.lsl`).
    `NAME` may be quoted (to allow spaces) and may contain `/`.  This is the
    robust source -- the script names itself rather than relying on
    reverse-engineering a filename.  `//@` lines are lexed as `MAGIC` and
    preserved as comments by lslparse, so the directive survives a round trip;
    the helper reads it straight from the eLSL via `declaredName`.  `path:` and
    `lib:` name the script identically; `lib:` additionally suppresses the
    transform (Section 6) and may omit `NAME` entirely.

2. **The viewer's temp filename**, which by default looks like:

    ```
    .../T/sl_script_<SCRIPT NAME>_<RANDOM_HEX>.lsl
    ```

    A built-in heuristic strips `sl_script_` and a trailing all-hex `_<hex>`
    run (underscores within the name are preserved).  A configurable
    `name-regex` overrides it: capture group 1 is the name, so the user can
    adapt to a future viewer naming change (a non-match yields no name).

`--path NAME` is passed to lslparse only when a name is found.  It is cosmetic
(drives `#path`/error locations, and later the cache/history key), so a miss is
harmless.  Resolution timing differs by use:

* The **scratch filename** uses the name resolved once at startup (it cannot
   change while the editor holds the file open).
* The **`--path` for each save** is re-resolved from the *current* scratch
   content (Section 9), so a `//@ path:` directive the user adds mid-session
   takes effect on the next save; the startup name is the fallback.

### 8.1 Directories via `--path-sep`

The viewer strips `:` and `/` from the script name before building its temp
filename, so a name derived from that filename (source 2 above) can never
contain a directory component -- unlike a `//@ path:` directive, which may
already contain `/` directly and is unaffected by this option.

`--path-sep` (optional value, default `;`) lets such a name still produce
directories: the filename-derived name is split on every occurrence of the
separator, each piece is trimmed of surrounding spaces, and the pieces are
rejoined with `/`.  So with the default `;` and a script named
`project ; Greeter`, the temp filename carries `project ; Greeter` and the
resolved name becomes `project/Greeter` -- a real subdirectory under
mirror/history (Section 9.2) and the `--path` passed to lslparse.

Without `--path-sep` (the default), this step is skipped and the name is used
as-is, separator characters included.

--------------------------------------------------------------------------

## 9. Watching, debouncing, and write-back

Poll-based watcher (no new dependency; uniformly handles the rename-style saves
that `vi` and friends perform, which inotify-on-a-file would miss):

```
loop every cfg.Poll (250ms):
    if session done (editor PID gone, signalled via the Section 7.1 watcher): final pass; return
    st = stat(scratch)
    depsChanged = any recorded include's (mtime,size) differs from its snapshot
    if !depsChanged and (st.mtime, st.size) unchanged since last: continue
    settle: sleep cfg.Poll/2; re-stat; if still changing, continue   // debounce
    content = read(scratch)
    if !depsChanged and sha256(content) == lastHash: continue        // ignore touches
    lastHash = sha256(content)
    process(content)
```

The `depsChanged` term is what lets a save of an **included** file -- not just
the scratch file -- flow to the viewer.  lslparse is run with `--deps`, which
prints one `//# depend: <abs-path>` line per file it pulled in through
`#include`/`#import` (Section 9.4); the watcher snapshots those files' stat and,
on every tick, re-runs when any of them changes even though the scratch content
is byte-for-byte identical.  It must therefore override the sha256 touch guard,
which only knows about the scratch file.

`process(content)`:

* **Passthrough mode:** write `content` to the viewer file (Section 6).  A
  passthrough upload runs no lslparse, so it has no dependencies; any recorded
  from an earlier transformed save are cleared.
* **Transform mode:**
   ```
   out, err := encode(content)   // EncodeDataExternal(content, "-c","-e","--deps",[--path NAME],[--obs],extra...)
   if err != nil:                // the lslparse BINARY could not run (missing/crashed)
       log(out); return          // its "Failed:" block has no wrapped source -- writing it would destroy recoverability
   deps, out = splitDeps(out)    // pull the "//# depend:" lines out for watching; keep them out of the upload
   record deps and re-snapshot their stat
   writeViewerFile(out)          // ALWAYS write on a normal run -- errors or not
   ```
   Compile errors are **not** a failure here.  With `-c -e`, lslparse exits 0
   and its output always contains the original eLSL wrapped as a comment (from
   `-c`) plus any errors as `// ...` comments (from `-e`), with no compiled
   code.  We always write that to the viewer file.  The SL compile then fails,
   but this is the desired behavior: the user *sees* the error comments in the
   viewer, and because the source is embedded in the upload, nothing is lost --
   the work stays fully recoverable (Section 9.1).  `err != nil` happens only
   when the lslparse *binary* cannot be executed (a helper/environment problem,
   not a script problem); its `Failed:` block carries no wrapped source, so we
   skip the write and log instead, leaving the last recoverable upload intact.

**Write-back atomicity.** `writeViewerFile` writes `<viewer>.tmp` in the *same*
directory and `os.Rename`s it over the target: atomic on POSIX and a single
filesystem event, so the viewer never reads a half-written file and uploads
exactly once per save.  A `--inplace` fallback (truncate + single `Write`,
preserving the inode) is provided for any viewer that watches the inode rather
than the path.  *Open question (Section 13): confirm which the target viewer
uses; default to rename.*

On `done`, the supervise loop does one final `process` (to capture a save that
landed in the last interval), removes the scratch file (unless `--keep`) and
`run.sh` (the FIFO is already gone, removed right after the handshake), and
returns.

Latency is bounded by the poll interval (~0.25s), negligible here.  If
sub-100ms ever matters, `fsnotify` could replace the poller behind the same
`watch.go` interface -- but it would add a dependency and still need
rename-aware handling, so polling is the recommended default.

### 9.1 Recovery after a failed compile

Because `-c` embeds the original eLSL in *every* upload, a failed compile is
non-destructive -- this is a core property of the design, not an afterthought.

When the helper writes the `[// errors][wrapped eLSL]` output to the viewer
file, the viewer uploads it as the script's source.  SL stores script *source*
independently of whether it compiles, so the source is saved even though the
bytecode build fails.  The user sees the lslparse error comments; the viewer's
own build reports a single `(0, 0) : ERROR : Syntax error`, which is expected
and fine -- the comments are the meaningful diagnostics.  The helper emits only
the comments on a compile error; it does not synthesize a stub state.

Now the recovery: the user can close the edit window -- at which point writes
to that temp file are no longer meaningful -- and later reopen the external
editor on the same script.  The viewer seeds a fresh temp file with the
script's stored source, i.e. the still-failing `[// errors][wrapped eLSL]`
text, and launches the helper on it.  The decode pipeline (Section 5) runs
`code.Decode` then `script.DecodeData`, which strips the wrapper and recovers
the exact eLSL that failed -- errors and all -- so the user resumes editing
precisely where they left off and can fix the problem.  No separate "draft" or
backup store is needed; the upload *is* the backup.

This also keeps recovery in transform mode automatically: the recovered file
was wrapped, so `DecodeData` reports `wrapped = true`, and (by convention) the
eLSL still begins with the `//@` magic line, so `hasMagic`/`IsEnhanced` agree.
The durable opt-in signal is therefore the magic marker carried in the source
itself, which survives every round trip.

### 9.2 Version retention (objects / mirror / history)

Off by default.  When enabled, each successful save is also recorded under a
data directory (`internal/store`, isolated so the layout/format can change
freely):

```
<data-dir>/
  objects/ab/cd/<sha256>          content-addressed, read-only (0444), deduplicated
  mirror/<name>.<ext>             latest version
  history/<name>.<ext>/<ts>.<ext> every version, a hard link into objects
```

* **objects** is the content store, keyed by SHA-256 with a git-style two-byte
   fan-out.  Blobs are written `temp -> chmod 0444 -> rename` (atomic, never a
   partial object) and skipped if already present, so identical content across
   any number of scripts (e.g. the default template) is stored once.  Despite
   the name it is **not** a disposable cache -- history links into it -- so it
   lives under `XDG_DATA_HOME`, never `XDG_CACHE_HOME`.  **objects exists only
   when history is on**: it is the dedup backing store for history.
* **mirror** holds the latest version of each script.  Its form depends on
   whether history is on:
    * *history on:* the object already exists, so the mirror entry is a **hard
       link** into objects -- no extra copy, and the 0444 object cannot be
       edited through the link (correct, since a blob is shared across
       scripts).  It falls back to a relative symlink only on `EXDEV` (objects
       and mirror on different filesystems).  A new save unlinks the old entry
       and links the new object.
    * *history off:* there is nothing to deduplicate against and no objects
       store, so the mirror entry is a **standalone read-only file** holding
       the only copy; a new save replaces it in place (rename).
* **history** adds one **hard link** per save,
   `history/<name>.<ext>/<2006-01-02-15:04:05>.<ext>`, with a `-NN` suffix
   appended only on an actual same-second collision (the SL compile cycle makes
   that effectively impossible).  Hard links (rather than symlinks) make
   pruning a reference-count sweep -- see below.  history and objects are
   always on the same filesystem, so the link cannot fail.

`<name>` is the per-save resolved name (Section 8), and how it maps to paths
depends on which source produced it.  A *declared* name (`//@ path:` or
`//@ lib:`) is preserved exactly as written, extension or not: the uploaded
bytes are stored at `mirror/<name>` itself -- no `.lsl` trimmed or appended --
so `//@ path: Shared/Include/util.h` lands at `mirror/Shared/Include/util.h`
(where an `#include` can reference it) and `//@ path: some/path` at
`mirror/some/path`; the source copy appends `.elsl` (`lib.h.elsl`,
`path.elsl`), so the two never collide.  A *derived* name (from the viewer's
temp filename) keeps the default scheme: a trailing `.lsl` is trimmed and the
copies get `.lsl`/`.elsl`, so a script named `Greeter` places entries at
`mirror/Greeter.<ext>` and `history/Greeter.<ext>/...`.  Exception: a derived
name that carries a plausible foreign extension of its own is stored verbatim
like a declared one, so renaming a script `Shared;Include;util.h` in inventory
(with `--path-sep`, Section 8.1) lands it at `mirror/Shared/Include/util.h`
with no directive needed.  "Plausible" means a dot plus 1-10 letters/digits,
at least one a letter: `Thing v2.0` ends in a version number, not an
extension, and still gets `.lsl`.  Multi-part names become real
subdirectories; `..`/empty components are dropped (no traversal), spaces are
preserved.  Giving the mirror its own subtree avoids the collision a flat
layout would have between a script literally named `history` and the `history/`
directory.

The history directory name includes the extension (e.g.
`history/Greeter.lsl/` and `history/Greeter.elsl/` are separate directories),
deliberately *not* trimmed to the bare script name.  Trimming it would collide
unrelated files that share a stem before their final extension -- e.g.
`myscript.helper` and `myscript.main` would both reduce to `myscript` and share
one history directory.  A side effect is that a script's `.lsl` and `.elsl`
saves likewise get separate history directories rather than one shared
directory containing both; `history-save` (below) is how a user who only wants
one of the two avoids the other directory ever being created.

What is kept in the mirror is the `save` set, and what is kept in history is
the (independent) `history-save` set: `elsl` stores the edited source, `lsl`
stores exactly the bytes uploaded to the viewer (faithful even when that upload
is the errors-only output of a failed compile -- a real point in time).
The `.elsl` copy is recorded only when the save is a real eLSL script -- it
carries the magic marker and is not a `//@ lib` library.  Everything else is
uploaded verbatim, so its `.lsl` entry already is the source and no `.elsl`
twin is stored, even with `save = both`.
Retention is best effort: a store error is logged and never blocks the upload.
Mirror retention is inactive unless `save` is non-empty and `mirror` is on;
history retention is inactive unless `history-save` is non-empty and `history`
is on.  If both end up inactive there is no destination and nothing is
retained.

Pruning (a future version) is made cheap by the hard-link choice: because every
mirror/history reference is a hard link, an objects file's link count is its
reference count.  A prune is then two steps -- (1) apply a trimming policy by
removing history entries (e.g. keep the newest N per script, or those newer
than some age), then (2) sweep `objects/` and delete any file whose link count
is 1 (no mirror or history points to it).  This avoids reading and resolving
every history entry to compute reachability.  The sweep is sound only while all
references are hard links (the same-filesystem invariant above); it should run
when no helper is actively writing, to avoid racing a just-created object that
has not yet been linked.  objects' dedup keeps growth slow until then.

### 9.3 Populating the mirror directly: `lslimport`

`lslimport [--dst PATH] SRC` (in `cmd/lslimport`) installs a single file into
the same `mirror`/`history`/`objects` tree as Section 9.2, without going
through the viewer/editor pipeline.  It is meant for files an eLSL script
depends on but that the viewer never sees as a saved script -- most likely
`#include` sources, but any file works.

* It reads the same `helper.conf` as lslhelper, so `--data-dir` matches the
  mirror lslhelper maintains by default.
* `SRC` is read from disk and stored at `--dst`, a path relative to
  `mirror/`/`history/` (default: `SRC` itself), sanitized the same way as a
  script name (Section 8): traversal components are dropped and a leading "."
  is replaced with "_".
* `--mirror`/`--history` select the destination(s), independent of the `save`
  setting (which only governs lslhelper's `lsl`/`elsl` retention).  If neither
  is set (by flag or config file), `--mirror` defaults on so a plain
  `lslimport SRC` works out of the box.

Example: with the default config (mirror on, working directory =
`mirror/`), `lslimport --dst utils.lsl path/to/utils.lsl` places the file at
`mirror/utils.lsl`, where a script's `#include "utils.lsl"` then resolves it.

### 9.4 Watching `#include` dependencies (`--deps`)

The poll loop watches the scratch file, so an edit to a script the user is *not*
currently editing -- a header pulled in via `#include`/`#import` -- would not, by
itself, refresh the viewer.  To close that gap the helper needs to know which
files a transform actually depended on.

lslparse reports them.  The `--deps` flag makes it emit, ahead of all other
output, one line per included file:

```
//# depend: /abs/path/to/Shared/Include/util.h
```

The list is the set of files it successfully opened for `#include`/`#import`
(transitively, and de-duplicated -- a header guarded against multiple inclusion
appears once).  Paths are absolute: lslparse runs as a child of the helper in
the same working directory (Section 7.1), so an absolute path resolves the same
for both regardless of where either was launched.

`splitDeps` removes these lines from the output before it reaches the viewer --
they name **local filesystem paths**, which have no business in a script
uploaded to Second Life -- and hands the `depend:` paths to the watcher.  More
generally, **any** `//# ` line (hash then space) is treated as a tool-only
annotation and stripped from the upload, so a future marker needs no new special
case.  The trailing space matters: it distinguishes a marker from the `//##--`
fences of the `-c` block (two hashes, no space), which must survive to the
viewer.  And because a `-c` wrapped source line is prefixed with `// ` (so a
user's own `//# depend:` line becomes `// //# depend:`, starting `// /`), only
lslparse's own column-zero markers are matched, never anything from the user's
source.

The watcher snapshots each dependency's `(mtime, size)` and, on every tick,
re-runs the transform when any of them changes -- overriding the sha256 touch
guard, which only covers the scratch file (Section 9).  Each successful
transform refreshes the set, so adding or removing an `#include` updates what is
watched on the very next save.

--------------------------------------------------------------------------

## 10. Concurrency and shutdown

* One goroutine: the supervise/poll loop.  `main` blocks on `<-done`.  No
   shared mutable state, no locks needed.
* Saves are processed sequentially; a save landing mid-encode is caught on the
   next tick (the hash guard prevents redundant re-encodes).
* Signal handling: trap SIGINT/SIGTERM (and the viewer killing the helper) to
   run the same cleanup (kill the editor PID, reap the terminal child, remove
   scratch/run.sh) before exit.
* Because no controlling terminal is attached, all diagnostics go to the log
   file (`--log`), never to a (nonexistent) stderr console.  The default is one
   shared `~/.cache/lslparse/lslhelper.log` (XDG cache) opened `O_APPEND`, named
   per tool so lslparse itself could log beside it later; every instance writes
   there with its PID in the line prefix, so `tail -F` catches errors -- even
   startup failures -- across all concurrent sessions live.

--------------------------------------------------------------------------

## 11. Error handling summary

| Situation                          | Behavior                                            |
|------------------------------------|-----------------------------------------------------|
| Viewer file unreadable at startup  | log, exit non-zero (nothing to edit)                |
| Decode yields plain script         | passthrough mode (Section 6)                        |
| lslparse compile errors            | always written: `-e` errors + `-c` wrapped source; viewer compile fails, user sees errors, upload stays recoverable (9.1) |
| lslparse binary cannot run         | EncodeDataExternal returns `err`; its output lacks the wrapped source, so skip the write and log -- do not destroy recoverability |
| lslparse binary missing at startup | LookPath/stat check up front; log a clear message and exit |
| Editor window force-killed (SIGKILL)| `kill(pid, 0)` returns `ESRCH`, so the PID watcher (7.1) closes `done` and the helper exits normally -- no longer a limitation |
| Terminal never launches (bad --terminal/launcher) | no PID arrives; startTerminal fails at `rendezvousTimeout`, logs the reason, removes its files, exits non-zero |

--------------------------------------------------------------------------

## 12. Testing plan

Unit (no SL, no real terminal):

* `name_test.go` -- table of temp filenames -> expected script names (incl.
   underscores in names, missing prefix, non-hex suffix).
* `decode_test.go` -- round-trip: feed `script.EncodeData(src)` and
   `code.Encode(src)` outputs through `decodePipeline`, assert recovered eLSL
   and the `enhanced` flag; plus a plain non-magic script (enhanced=false) and
   a `//@`-tagged one (enhanced=true).
* `watch_test.go` -- drive the poller against a temp file with scripted
   mtime/content changes; assert debounce and the hash guard.

Integration:

* Point `script.LSLParse` at a stub binary (or the freshly built real one),
   run the helper in `--gui` mode with `--editor` set to a tiny script that
   writes known eLSL to the scratch file then exits, and assert the viewer file
   ends up with the expected lslparse output.  This exercises the whole
   pipeline without a terminal or the SL viewer.

Manual:

* Configure the viewer's `ExternalEditor` to the built binary and edit a live
   script end to end (macOS Terminal.app and a Linux terminal emulator).

--------------------------------------------------------------------------

## 13. Open questions / decisions

1. **Write-back mechanism** (rename vs in-place) depends on how the target
    viewer detects changes.  Default: temp+rename (safe against partial reads).
    Verify against the actual viewer and flip the default if it follows inodes.
2. **Magic marker is fixed at `//@`** (not configurable): it must match
    lslparse's lexer, so a divergent helper setting would be a footgun.  If it
    ever needs to change it should change in lslparse and the helper together,
    as part of the deferred unified-config work (item 6).
3. **fsnotify vs polling.**  Design chooses polling (zero deps, rename-safe).
    Revisit only if latency becomes a concern.
4. **GUI editor support.**  `--gui` path is specified but the default is a
    terminal + `vi`, matching the stated environment.
5. **History pruning** is not implemented in v1; history grows unbounded
    (objects dedup keeps growth slow).  The hard-link design makes it cheap when
    added: trim history entries by a `keep-versions`/`max-age` policy, then
    delete any `objects/` file with link count 1 (Section 9.2).
6. **Config unification** (one file shared by lslparse and lslhelper, with the
    global `~/.lslrc` migrating to `~/.config/lslparse/config`) is deferred to
    avoid disturbing lslparse's loader; the helper uses its own
    `helper.conf` for now.

--------------------------------------------------------------------------

## 14. Why this satisfies the requirements

* Reads the temp `.lsl`, decodes with `code.Decode` + `script.DecodeData`,
   writes a scratch `.elsl`, launches the editor, and re-runs `lslparse -c -e`
   on every save back to the viewer file -- exactly the `Helper.md` flow.
* macOS and Linux share all logic; the *only* divergence is `openTerminal`
   (build-tagged), as requested.
* Uses `script.DecodeData` and `script.EncodeDataExternal`; the lone library
   change is making the lslparse path configurable (plus an optional error
   return) -- the "trivial issue" you anticipated.
* `--path NAME` comes from a `//@ path:` directive the script declares, else
   the temp filename (built-in heuristic or a configurable `name-regex`); the
   `//@` magic marker gates which scripts are transformed -- per the
   `Helper.md` "things to consider" notes.
* Compile errors are surfaced, not hidden: `-c -e` output (errors as comments +
   the original eLSL wrapped as a comment) is always written to the viewer
   file, so the user sees the errors and -- because the source is embedded --
   can close the window, reopen the external editor later, and have the helper
   recover the failing eLSL via `DecodeData` to keep working (Section 9.1).
* Optional version retention keeps the source and/or upload of every save in a
   deduplicated, content-addressed store with a flat `mirror/` of latest
   versions and a `history/` of all of them (Section 9.2).
