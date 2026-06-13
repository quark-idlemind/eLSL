# Helper for LSLParse

**lslparse** cannot be directly used with a Second Life viewer.  It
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
5.  Each time the elsl file it is passed throuh `lslparse -c -e` and the output is written to the temporary lsl file. 

## Things to consider

### Filename

On macOS the temporary lsl file name current looks something like:

`/var/folders/`*AB*`/`*RANDOM_STRING*`/T/sl_script_`*SCRIPT NAME*`_`*RANDOM_HEX_STRING*`.lsl`

If possible `--path "SCRIPT NAME"` should be passed to **lslparse**.

### Leverage the "magic" comment string `//@`

In Quark's environment scripts that should be passed through **lslparse** begin with `//@ pre:`.
This is the reason `//@` is condidered "magic".  Others might consider something more obvious
such as `//@ lslparse` or `//@ enhanced` or maybe just `//@` itself to indidate **lslparse**
should be called.

### The environment

When the external editor command is executed it is not associated with a terminal or any other
program.  The helper will need to start the user's preferred external editor itself (such as
/usr/bin/gedit) and pass it the path name.  Quark's environment uses Apple Script on macOS or
a shell script on Linux to start a new terminal window and bring up the `vi` editor on the elsl file.

The helper needs to watch the elsl file for changes and call **lslparse** as indicated above each
time the file changes.  The helper also needs to exit when the editor/terminal it started exits.
