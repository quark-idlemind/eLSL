# Helper for eLSL

**elslc** cannot be directly used with a Second Life viewer.  It
must be integrated using the *external editor" feature of the Second
Life viewer.  The external editor is passed the name of a temporary
file to edit.  Each time that file is written to the viewer uploads
the contents into Second Life where it is compiled and, if it was
in the running state, restarts.

The user sets the `ExternalEditor` debug variable with a command
line that starts their external editor.  The string `%s` is replaced
with the name of the temporary file.  Since it may have spaces it should
be in quotes.  For example: `/Users/me/bin/myeditor "%s"`.

## What the Helper does

The helper program is called with the pathname.  It should do the following

1.  Read the contents of the temporary lsl file.
2.  Use `script.DecodeData(data)` to extract the original eLSL (or just return data).
3.  Create a new temporary file with the data returned by `script.DecodeData`.
4.  Start the user's editor of choice on the new temporary elsl file.
5.  Each time the elsl file it is passed throuh `elslc -c -e` and the output is written to the temporary lsl file. 

## The size comment

With `--size` the helper puts one line at the top of every script it uploads.
A script can also ask for it itself with `#pragma show-size`, which annotates
just that script whether or not the helper runs with the flag (and only takes
effect on transformed uploads -- a passthrough save runs no compiler to see
the pragma).  Either way the line looks like:

    // size: 29,610 of 65,536 bytes at start (45%, +/- one 512-byte block)

That is `llGetUsedMemory()` as the script will read it at the top of
`state_entry` -- the code rounded up to whole 512-byte blocks, plus the globals.
It is what a developer wants while a script is growing: the number climbing, and
how much of the 64 KiB is left.

Three things about it are worth knowing.

**A comment costs the script nothing.**  Second Life's compiler drops comments
before it counts anything, so annotating a script cannot change the number the
annotation reports.  There is a test that keeps it that way.

**It is the size AT START, not a budget.**  The stack, and anything the script
allocates as it runs, come out of the same 64 KiB.  A script at 45% is not
guaranteed to fit; it is a script whose code and globals take 45%.

**It is worth about a block.**  Measured against 448 scripts sized to the byte
on the grid, the prediction is inside one 512-byte block on 437 of them.  The
comment says `+/- one 512-byte block` rather than implying more precision than
that.  Over the limit it says so loudly, because a script that will not fit does
not fail to compile -- it throws at run time when an allocation is refused.

The line replaces itself: a save rewrites it rather than stacking another on
top, so copying an uploaded script back into the editor is safe.  Sizing is
best-effort -- it needs the LSL definitions -- and a script that will not size is
uploaded without the comment rather than not uploaded.

## Things to consider

### Filename

On macOS the temporary lsl file name current looks something like:

`/var/folders/`*AB*`/`*RANDOM_STRING*`/T/sl_script_`*SCRIPT NAME*`_`*RANDOM_HEX_STRING*`.lsl`

If possible `--path "SCRIPT NAME"` should be passed to **elslc**.

### Leverage the "magic" comment string `//@`

In Quark's environment scripts that should be passed through **elslc** begin with `//@ pre:`.
This is the reason `//@` is condidered "magic".  Others might consider something more obvious
such as `//@ elslc` or `//@ enhanced` or maybe just `//@` itself to indidate **elslc**
should be called.

### The environment

When the external editor command is executed it is not associated with a terminal or any other
program.  The helper will need to start the user's preferred external editor itself (such as
/usr/bin/gedit) and pass it the path name.  Quark's environment uses Apple Script on macOS or
a shell script on Linux to start a new terminal window and bring up the `vi` editor on the elsl file.

The helper needs to watch the elsl file for changes and call **elslc** as indicated above each
time the file changes.  The helper also needs to exit when the editor/terminal it started exits.
