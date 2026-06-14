# Introduction to lslparse and lslhelper

This guide gets you from a stock Second Life viewer to editing **eLSL**
(enhanced LSL) in your own editor, with every save transpiled to standard LSL
and uploaded automatically.  It assumes you already know how to write LSL and
how to edit scripts in the viewer.

There are two programs:

- **lslparse** -- the transpiler/optimizer.  It reads eLSL (constants, structs,
  `switch`, string interpolation, inline functions, ...) and writes plain,
  runnable LSL that is usually smaller than hand-written code.  See the
  [README](../README.md) for the full language.
- **lslhelper** -- the bridge.  The viewer's *external editor* feature launches
  it with a temp file; it opens your editor on the eLSL source and, on each
  save, runs it through lslparse and writes the result back for the viewer to
  upload.

You never paste compiled output by hand -- you keep editing eLSL, and the
round-trip is automatic.

--------------------------------------------------------------------------

## 1. Install

Both programs are built from this repository with Go.  By default lslhelper
looks for the lslparse binary on your `PATH`, then at `~/bin/lslparse`, so the
simplest setup installs both into `~/bin`:

```sh
cd lslparse
go build -o ~/bin/lslparse .            # the transpiler
go build -o ~/bin/lslhelper ./cmd/lslhelper
```

Make sure `~/bin` is on your `PATH`.  Verify:

```sh
lslparse --help
lslhelper --help
```

The first time lslparse runs it downloads and caches Second Life's function
definitions to `~/.cache/lslparse/lsl_definitions.yaml` (refreshed when it is
more than a day old), so the first run needs network access.

--------------------------------------------------------------------------

## 2. Point the viewer at lslhelper

The viewer launches an external editor by running a command and substituting
`%s` with the path of a temporary file.  Set that command in the viewer's debug
settings:

1. **Advanced menu -> Show Debug Settings.**  (If you do not see the Advanced
   menu, enable it in Preferences; in some viewers it is Ctrl-Alt-D.)
2. In the search box type **`ExternalEditor`**.
3. Set its value to the lslhelper command, quoting `%s` because the path can
   contain spaces:

   ```
   /Users/you/bin/lslhelper "%s"
   ```

That is the entire viewer setup.  From now on, when you open a script and invoke
the viewer's "edit externally" action, the viewer writes the script to a temp
file and runs your command on it -- which is lslhelper.

> The viewer uploads the temp file (and recompiles the script, restarting it if
> it was running) **every time that file is written**.  lslhelper writes it once
> per save, so each save in your editor becomes one upload.

--------------------------------------------------------------------------

## 3. The `//@` magic marker

lslhelper does not assume every script is eLSL -- you opt in per script with a
**magic marker**: a line beginning with `//@` (at the start of the line).

- A script **with** a `//@` line is treated as eLSL: every save is run through
  lslparse and the compiled LSL is uploaded.
- A script **without** it is passed through verbatim -- lslhelper still opens
  your editor and saves your changes, but it uploads exactly what you typed.

So the first line of an enhanced script is typically just:

```lsl
//@
```

A script can also name itself, which is more reliable than guessing the name
from the temp filename and is used for `--path` and for the on-disk copies
(Section 7):

```lsl
//@ path: Greeter
//@ path: project/Greeter      // names may contain '/' to form subdirectories
```

This "opt-in marker" is also why **header files work as plain text**: a header
with no `//@` is never transpiled, so it can hold declarations that are not
valid standalone LSL (Section 6).

--------------------------------------------------------------------------

## 4. Your first round-trip

1. In the viewer, create or open a script.  Put `//@` on the first line so it
   is treated as eLSL.
2. Invoke the viewer's external-edit action.  lslhelper opens your editor
   (default `vi` in a new terminal window) on the eLSL source.
3. Write enhanced LSL, for example:

   ```lsl
   //@
   const CHANNEL = 7;
   inline say(string msg) { llOwnerSay(msg); }

   default {
       state_entry() {
           say(%"listening on %{CHANNEL}");
           llListen(CHANNEL, "", NULL_KEY, "");
       }
   }
   ```

   (`const`, `inline`, and the `%"..."` interpolation come from the `enhanced`
   pragma -- see Section 5.)
4. Save.  lslhelper runs lslparse, writes the compiled LSL back to the viewer's
   temp file, and the viewer uploads and compiles it in-world.
5. Close the editor (or its terminal window) to end the session.

If something goes wrong, look at the log (Section 7) -- lslhelper has no console
of its own, so all diagnostics go there.

--------------------------------------------------------------------------

## 5. Configuration files

There are two separate config files, one per program.  Neither is required --
both tools work with built-in defaults -- but you will want both.

### `~/.lslrc` -- lslparse settings

lslparse reads `~/.lslrc`, then the nearest `.lslrc` found walking up from the
script's directory (so a project can override your global defaults).  Lines are
`key = value`, or `key += value` to append; `#` starts a comment.

A good starting `~/.lslrc` -- this enables the enhanced syntax and the
optimizations most people want on by default:

```ini
.pragma += enhanced        # `$`-free keywords: const, switch, struct, inline, ...
.pragma += shrink-names    # rename user identifiers to the shortest names
.pragma += unused-params   # drop function parameters that are never read
.pragma += merge-vars      # reuse local-variable slots where lifetimes allow
.pragma += auto-inline     # inline small functions where it saves bytes
```

`enhanced` is the one that makes the syntax pleasant: without it you would write
`$const`, `$switch`, `$inline` and so on; with it the bare keywords work.  The
rest are size optimizations -- they change the generated LSL, never its
behavior.  The full pragma list is in the [README](../README.md#pragmas).

`.lslrc` also sets **include search paths** with `.include` (Section 6) and can
predefine macros (any key not starting with `.` becomes a `-D` define).

### `~/.config/lslparse/helper.conf` -- lslhelper settings

lslhelper reads `~/.config/lslparse/helper.conf` (more precisely
`$XDG_CONFIG_HOME/lslparse/helper.conf`).  Same `key = value` format.  A
complete, commented example ships at
[`cmd/lslhelper/examples/helper.conf`](../cmd/lslhelper/examples/helper.conf);
copy it and trim to taste.  A minimal one:

```ini
# Your editor.  Default is vi in a new terminal window.
editor = vi

# Prefer a GUI editor?  It must block until the file is closed:
# gui = true
# editor = code -w

# Window title per script, so several open editors are tellable apart.
title = lsl: %s
```

Every key is also a command-line flag (`lslhelper --help`), and flags override
the file.  Beyond the editor, helper.conf controls the terminal/appearance
(`terminal`, `term-profile`, `bg`, `fg`), version retention (Section 6/7), and
logging; see [Helper-Design.md](Helper-Design.md) for the full set.

--------------------------------------------------------------------------

## 6. Include files and headers

Shared declarations -- constants, struct types, inline helpers -- live in
**header files** that scripts pull in with the preprocessor:

| Directive            | Use                                                         |
|----------------------|-------------------------------------------------------------|
| `#include "PATH"`    | Insert a file's contents verbatim (a plain header)          |
| `#import "PATH"`     | Insert a file but first unwrap eLSL source embedded in a *compiled* output by `-c` (so a shipped library keeps working as an include) |

lslparse searches for `PATH` in the directories named by **`.include`** in your
`.lslrc` (or `-I` on the command line).  Point it at wherever you keep headers:

```ini
.include = ~/lsl/include
.include += ./lib            # plus a per-project directory
```

Then in a script:

```lsl
//@
#include "Colors.lslh"       // your shared constants
```

### Keeping headers in Second Life (the mirror workflow)

You do not have to keep headers on disk at all -- you can keep them **as scripts
in-world** and edit them through lslhelper like anything else.  A header has no
`//@` marker, so lslhelper treats it as plain text (Section 3): it is never
transpiled, which is exactly right for a file of declarations that would not
compile on its own.

To make those in-world headers available to `#include`, have lslhelper keep a
copy on disk.  lslhelper can retain a **mirror** directory holding the latest
version of every script it edits, keyed by name (`mirror/<name>.lsl`).  Turn it
on in `helper.conf`:

```ini
save = lsl       # keep the .lsl form of each script (also: elsl, both)
mirror = on      # maintain the mirror/ directory
```

By default the mirror lives under `~/.local/share/lslparse/mirror`, and -- this
is the convenient part -- lslhelper **runs lslparse in that directory** (its
`workdir`, which defaults to the mirror).  Because lslparse resolves a relative
`#include` against its working directory, editing a header named `Colors`
in-world writes `mirror/Colors.lsl`, and any script can simply:

```lsl
#include "Colors.lsl"      // resolved from the mirror, no .include needed
```

For an *enhanced* library (one that does carry `//@` and compiles, shipped with
`-c` so its source is embedded), use `#import "Library.lsl"` instead, which
unwraps the embedded eLSL.

If you keep headers somewhere else -- or run `lslparse` standalone, where the
working directory is wherever you invoke it -- add explicit search paths with
`.include`:

```ini
.include = ~/lsl/include
.include += ./lib
```

The `workdir` also sets where a terminal/GUI editor runs, so a `.vimrc` /
`.nexrc` you drop in the mirror is picked up; point it elsewhere with `workdir =
PATH` in `helper.conf` if you would rather not mix editor config into the mirror
(your `~/.vimrc` is always read regardless).

Of course, you can ignore all of this and keep headers in an ordinary directory
under version control; the mirror workflow is one option, not a requirement.

--------------------------------------------------------------------------

## 7. Where things live

| Path                                         | What                                              |
|----------------------------------------------|---------------------------------------------------|
| `~/.lslrc`                                    | lslparse settings (pragmas, includes, defines)    |
| `<project>/.lslrc`                            | per-project overrides (nearest one wins)          |
| `~/.config/lslparse/helper.conf`              | lslhelper settings                                |
| `~/.local/share/lslparse/mirror/`             | latest version of each edited script (opt-in)     |
| `~/.local/share/lslparse/history/`            | every saved version, if `history = on`            |
| `~/.local/share/lslparse/objects/`            | content-addressed store backing history           |
| `~/.cache/lslparse/lslhelper.log`             | lslhelper diagnostics (shared, appended)          |
| `~/.cache/lslparse/lsl_definitions.yaml`      | cached SL function definitions                    |

The locations follow the XDG base-directory variables
(`$XDG_CONFIG_HOME`, `$XDG_DATA_HOME`, `$XDG_CACHE_HOME`) when those are set.

Because lslhelper runs with no terminal of its own, the log is your window into
what it is doing.  All instances append to the one file, so you can watch every
session live:

```sh
tail -F ~/.cache/lslparse/lslhelper.log
```

--------------------------------------------------------------------------

## 8. Next steps

- The [README](../README.md) documents the full eLSL language: constants and
  enums, structs and `$find`, `switch`, list slicing, `$range`, formatted and
  raw strings, the preprocessor, and every pragma.
- [Helper-Design.md](Helper-Design.md) covers lslhelper in depth: the full
  config/flag set, version retention, terminal appearance, and how the
  edit/save/upload loop works.

--------------------------------------------------------------------------

## Appendix: Windows (not supported -- a sketch only)

> **There are no plans to port these tools to Windows.**  Both are developed and
> used on macOS and Linux.  This section is an educated *guess* at what a port
> would involve, for the curious or for anyone who might attempt it -- it
> describes work that has **not been done** and may be wrong in the details.

**lslparse would likely port easily.**  It is pure Go with no process- or
OS-specific code; it reads a file or standard input and writes standard output.
The only friction is a few spots that read `$HOME` directly (for `.lslrc` and
the definitions cache), which would need `os.UserHomeDir()` so they resolve on
Windows, plus tolerance for `\r\n` line endings.  A day's mechanical work.

**lslhelper is where the real work is**, because its job is precisely the
platform-specific part: launching an editor and detecting when editing ends.
Today it does this with POSIX machinery -- a FIFO the editor's wrapper writes
its PID to, `kill(pid, 0)` to watch liveness, a `/bin/sh` wrapper script, and
terminal emulators (xterm/Terminal.app/...).  None of that exists on Windows, so
a port would need a new backend: a Windows way to launch the editor, a Windows
way to know it has exited, and Windows command/path conventions in place of
`sh`, `shQuote`, and the XDG directories.  The good news is that the
platform-specific code is already isolated (per-OS `session_*.go` files behind
one `openTerminal` seam), so this is *adding a backend*, not rewriting.

**The cheap version: GUI-only.**  Most of that machinery exists to make a
*terminal* editor like `vi` work, because a terminal window detaches from the
helper.  A GUI editor that blocks until you close the file (`code -w`, and most
Windows editors) can simply be launched as a child process and waited on -- no
FIFO, no wrapper, no terminal.  So the realistic first target on Windows is
`--gui` only: run the editor directly, `Wait()` for it, done.  That skips nearly
all the hard parts and covers how most Windows users would edit anyway.  Much of
the rest (the file watcher, the version store, decoding, and even the OSC title
and colors, which Windows Terminal honors) carries over largely unchanged.

**Or skip the port: WSL.**  Running the existing Linux build inside the Windows
Subsystem for Linux works in principle; the awkward seam is that the viewer runs
on the Windows side and writes the temp file to a Windows path, and launching a
Linux editor window from WSL needs extra plumbing.  A stopgap, not a clean
answer.
