# elslsim Command Interpreter

elslsim has brought up a world it may enter command line mode.  The user
can send events to prims or take other actions via the command line.

The Command Interpreter uses the Interactive function to read commands:

```
func processCommand(tokens []Token, world []Object) bool {
    // process the command
    // return true to have Interactive read another command
    // return false to have Interactive return
}

main() {
    var world []Object
    // start up the world and set the variable world to be the the
    // set of objects in the world.
    if err := Interactive(os.Stdin, "elslsim> ", func(tokens []Token)bool {
        return processCommand(tokens, world)
    })); err != nil  {
        fmt.Fprintln(os.Stderr, err)
    }
}
```

## Commands

Commands that send an even can optionally be proceeded by an object name.
The first token of a command is always passed to FindPrim and if it returns
a prim then the command starts at the second token.

The file `lexer.go` implements a lexer as a starting point for the CLI.

Below are a list of commands, this list will be expanded in the future.

### avatar UUID

The avatar sets the UUID of the command line user.  All events generated from
the command line will appear to come from this UUID.

### default OBJECT

This sets the default object for events to be sent to to OBJECT.  OBJECT is
a string that is passed to FindPrim.  The default object starts as the root
prim of the first listed object in the JSON file.

### create NAME [X Y Z]

Creates a new single-prim object: a 0.5 x 0.5 x 0.5 box named NAME, owned by the
current avatar, registered in the world and made the default target.  If X Y Z
are given the box is placed there; otherwise it spawns at the avatar position.
The cube has no scripts -- scripts elsewhere (or given to it) can reshape it via
the PRIM_* setters.

### link ROOT CHILD [CHILD ...]

Merges each CHILD object into ROOT's linked set (ROOT stays the root prim),
firing changed(CHANGED_LINK).  A child prim is then addressed as `ROOT.CHILD`.

### script OBJECT SCRIPTNAME PATH

Adds the LSL file at PATH to OBJECT's root prim inventory under SCRIPTNAME and
starts it immediately.  The script item is stored by its path, so it is reloaded
when the world is loaded again.

### start OBJECT SCRIPTNAME

Starts the stopped script SCRIPTNAME in OBJECT's root prim, as ticking "Running"
in the viewer does: a script that arrived with `llRemoteLoadScriptPin(...,
running=FALSE)` (or by `llGiveInventory`) sits in the inventory doing nothing
until it is started.  It runs from the top -- `state_entry`, and no `on_rez` --
and `llGetStartParameter()` returns the parameter its item has carried since it
arrived.  An item that is not a stopped script is refused.

### copy SOURCE [NEWNAME] [X Y Z]

Duplicates the world object whose prim is named (or UUID'd) SOURCE, giving every
prim and inventory item a fresh UUID, then registers the copy and starts its
scripts.  Optionally renames the copy's root prim to NEWNAME and places it at
X Y Z (a numeric token immediately after SOURCE is read as the start of X Y Z,
so the rename is optional).  The copy becomes the default target.

### Inventory targets

The `notecard`, `asset`, and `embed` commands add an item to an inventory.  The
OBJECT argument is normally a prim name or UUID, but the literal token `me`
targets the current avatar's inventory instead (avatars carry inventory just
like prims).  Adding to a prim fires `changed(CHANGED_INVENTORY)`; an item whose
name matches an existing one replaces it.

### notecard OBJECT NAME [PATH]

Adds a notecard named NAME to OBJECT's inventory.  With PATH, the notecard text
is read from that file; without it the notecard is empty.

### asset OBJECT TYPE NAME [UUID]

Adds an inventory item of any TYPE to OBJECT.  TYPE is one of the inventory type
strings (`texture`, `sound`, `landmark`, `clothing`, `object`, `notecard`,
`script`, `animation`, `gesture`, `setting`, `material`).  The optional UUID
becomes the item's key -- what `llGetInventoryKey` returns -- so this is the way
to create a dummy inventory item with a known name, type, and UUID.  When UUID is
omitted a fresh one is generated.

### embed OBJECT SOURCE [ITEMNAME]

Serializes the world object SOURCE and stores it inside OBJECT's inventory as an
`object` item (under ITEMNAME, defaulting to SOURCE's root prim name).  A script
in OBJECT can then `llRezObject` that item; UUIDs in the stored copy are stripped
so each rez yields a fresh, non-colliding object.  SOURCE itself stays in world
(this is Second Life's "take copy").

The scripts are stored the way Second Life takes them.  A running script keeps
its run state -- globals, state, listens, timer, sensor repeat, permissions,
queued events, and its `llGetTime`, which does not advance while the object is
in inventory -- and every rez of the item resumes it with an `on_rez` instead
of a `state_entry` (D78).  A script that is stopped stays stopped.  A script in
the middle of an event (asleep in `llSleep`, or busy) is stored with that
handler, and every rez finishes it -- the rest of the sleep, then the rest of
the handler -- before `on_rez`; SOURCE goes on with it as well (D81).  A
handler too long to record is waited for instead, up to 30 seconds, and
stored as it is when the event ends; if it is still busy then, the script is
stored without its run state and starts from the top when rezzed.  The `run`
field in the [world JSON](Usage.md) describes the stored state.

### save PATH

Writes the entire world -- every object's prims, link structure, inventory, and
linkset datastore, plus every registered avatar and its inventory -- to PATH as
JSON in the format the `-world` flag reads.  Start elslsim with `-new` to begin
with an empty world, build it up interactively, and `save` it to a path of your
choosing.  (`-world PATH` loads an existing file and errors out if PATH does not
exist.)

The saved file is a `{"objects": [...], "agents": [...]}` envelope.  The older
bare-array form (a JSON list of objects, no avatars) is still accepted on load,
so existing world files keep working.

See `Tutorial.md` for an end-to-end walkthrough (empty world -> create -> link
-> add scripts -> touch -> save).

### reply TEXT...

Answers the most recent dialog or text box (llDialog / llTextBox) shown to the
current avatar.  The remaining tokens form the response: a button label for a
dialog (which must match one of the offered buttons) or arbitrary text for a
text box.  The reply is delivered to the opening script as a `listen` event on
the dialog's channel, with the avatar as the sender.

### tick [SECONDS]

Advances the world clock by SECONDS (default 1.0), firing any timer and
repeating-sensor events that come due.  In interactive (world) mode a real-time
clock also runs, so this is mainly for stepping deterministically.

### time [TIMESTAMP]

Shows the simulated wall clock in UTC (the time llGetTimestamp and friends
report).  With TIMESTAMP (e.g. `2026-12-31T23:59:55Z`, `"2026-12-31 23:59:55"`,
or `2026-12-31`), sets the wall clock first.  Setting the wall clock moves only
the date/time anchor: pending timers and sensor repeats keep their remaining
time.  See also the script-side `simSetTime` / `simAutoAdvance` simulator-only
functions in Functions.md.

### help

Lists every command with a short usage line and description.  `?` is an alias.

### list [OBJECT]

With no argument, lists the objects in the world, one per line as
`<root-name> (<root-uuid>) (<N> prim[s])`; the root prim UUID distinguishes
objects that share a name.  With an OBJECT name, lists that object's prims (link
number, name, and type).

### inventory [OBJECT|me] [TYPE]

Lists the inventory of a prim or the avatar, one line per item as
`<index>: <type> <name> (<uuid>)`.  The target is the OBJECT name prefix when
given, `me` for the CLI avatar, a prim named directly, or -- with no target --
the current default prim.  An optional trailing TYPE (one of the inventory type
strings) restricts the listing to items of that type.  `inv` is an alias.

### quit

Exit the simulation.

### [OBJECT] touch [FACE [[x,y] ...]

Causes a series of events to be sent to OBJECT for its face FACE.  The face
defaults to 0.

A series of x,y coordinates represent where the touch event was.  If no
x,y coordinates are provided then the coordinates <0.5, 0.5, 0> are used.

1. touch_start event with the initial x,y coordinates
2. touch event for each pair of x,y coordinates
3. touch_end event

### say CHANNEL STRING

Says the STRING on CHANNEL to every prim within 20 meters of <128,128,20>.

### whisper CHANNEL STRING

Like say but a limit of 10 meters

### shout CHANNEL STRING

Like say but a limit of 100 meters

### region-say CHANNEL STRING

Sends to all prims in the region

### [OBJECT] sayto CHANNEL STRING

Says STRING on CHANNEL to OBJECT

### file PATH

Opens PATH and passes it to Interactive with no prompt.
