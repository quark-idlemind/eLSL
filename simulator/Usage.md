# elslsim

`elslsim` is a command-line LSL script simulator.  It parses and runs LSL
scripts without a Second Life server, printing `llSay`/`llOwnerSay` output
to stdout.

## Building

```
go build ./cmd/elslsim
```

## Modes

### Single-script mode

Runs one script in a default single-prim box named "Object".  The box stands at
`<128, 128, 22>` in a region of its own, with the script in its inventory, and
its owner, "Elslsim Owner", two metres away.

Give `--std` for a script written for Second Life.  It is read as standard LSL, and
what SL's compiler refuses is refused, such as a `state` in a function that is not in
an `if` or a loop.

```
elslsim <script.lsl> [event [args...]]
```

`state_entry` is always dispatched first.  If an event name is supplied it
is dispatched immediately after.

The script then keeps running while it has work.  Events it queues for itself
(a `link_message` from an `llMessageLinked` to its own prim) are delivered, and
so are `timer` events from `llSetTimerEvent` and the answers of `llSensorRepeat`: the
clock is virtual, so the wait for each is skipped.  The clock goes on as it does in SL,
where a script gets one event a frame, 45 in a second, and many library functions make
it sleep (0.2 s for `llSetPos`), so ticks and other events come in the order they come in
there.  The run ends when the event queue is empty and neither
is set, or when the next tick falls more than `--limit` simulated seconds
(default 60) after the start, so a script that never turns its timer off still
ends.

**Event argument types**

| Format | LSL type |
|---|---|
| `42` | integer |
| `3.14` | float |
| `<1,2,3>` | vector |
| `<0,0,0,1>` | rotation |
| `hello` or `"hello world"` | string / key |

**Examples**

```
# Fire state_entry only
elslsim myscript.lsl

# Fire touch_start with num_detected = 1
elslsim myscript.lsl touch_start 1

# Fire listen with channel 0, sender name "", sender UUID "", message "hello"
elslsim myscript.lsl listen 0 "" "" hello
```

### World mode

Loads a JSON world file, starts all scripts as goroutines, then enters an
interactive CLI.  Type `quit` to stop all scripts and exit.  The world file
must exist; use `-new` instead to start from an empty world and `save` it later.

```
elslsim -world <world.json>
elslsim -new
```

## World JSON format

A world file is an `{"objects": [...], "agents": [...]}` envelope.  `objects` is
the list of objects; `agents` is the list of avatars (each carrying its own
inventory) and may be omitted.  Each object contains a `prims` array; the first
prim is the root prim (link 1 in a multi-prim object, link 0 in a single-prim
object).  The `save` command always writes this envelope form.

For backward compatibility a bare JSON array of objects (with no avatars) is
also accepted on load, so older world files keep working:

```json
{
  "objects": [
    {
      "prims": [
        {
          "type":    "box",
          "name":    "Root",
          "desc":    "",
          "pos":     [128.0, 128.0, 25.0],
          "size":    [1.0, 1.0, 0.5],
          "rot":     [0.0, 0.0, 0.0, 1.0],
          "scripts": ["path/to/script.lsl"]
        },
        {
          "type": "sphere",
          "name": "Child",
          "pos":  [0.0, 0.0, 0.75]
        }
      ],
      "linksetdata": {
        "open": {"value": "true"}
      }
    }
  ],
  "agents": [
    {
      "uuid": "00000000-0000-0000-0000-000000000001",
      "name": "Resident",
      "inventory": [
        {"name": "Wave", "type": "animation", "uuid": "wave-uuid"}
      ]
    }
  ]
}
```

**Prim fields** (all optional except `type`)

| Field | Type | Description |
|---|---|---|
| `type` | string | Prim shape: `box`, `cylinder`, `prism`, `sphere`, `torus`, `tube`, `ring`, `sculpt` |
| `name` | string | Prim name (default `"Object"`) |
| `desc` | string | Prim description |
| `pos` | [x, y, z] | Position; child prim positions are relative to the root |
| `size` | [x, y, z] | Size in metres |
| `rot` | [x, y, z, s] | Rotation quaternion |
| `owner`, `group` | key | The prim's owner and group (default `NULL_KEY`) |
| `creator` | key | The prim's creator, as `llGetCreator` returns it (default: the owner) |
| `scripts` | [path, ...] | LSL source files to run in this prim |
| `inventory` | [item, ...] | Inventory items (name, type, uuid, data, ...) |

**Inventory item fields** (all optional except `name` and `type`)

| Field | Type | Description |
|---|---|---|
| `name` | string | Item name, unique within the prim |
| `type` | string | `script`, `notecard`, `texture`, `sound`, `landmark`, `clothing`, `object`, `bodypart`, `animation`, `gesture`, `setting`, `material` |
| `uuid`, `desc`, `creator`, `time`, `perms` | | As for any inventory item |
| `data` | string | Script path or inline source, notecard text, object JSON |
| `disabled` | bool | A script that is in the inventory but not running (it arrived by `llGiveInventory`, or by `llRemoteLoadScriptPin` with `running` FALSE).  Start it with the `start` command |
| `startparam` | int | Scripts only: what `llGetStartParameter()` returns when the script is started with no rez.  `llRemoteLoadScriptPin` writes it, so a saved world holds the parameter of a script delivered stopped, and the `start` command reads it back.  Omitted when 0.  A rez replaces it with the rez parameter, and `embed` (taking an object into inventory) drops it, so it never survives a take-and-rez |
| `run` | object | Scripts only: the run state of a script that was running when its object was taken into inventory (`embed`).  When the object is rezzed the script resumes from it instead of starting from the top; see below.  Ignored on a `disabled` script |

An object may also carry a `linksetdata` map (the persistent
`llLinksetDataWrite` store), keyed by name to `{"value": ..., "pass": ...}`.

**Script run state** (`run`).  In Second Life a script whose object is taken
into inventory and rezzed again is not restarted: it keeps its globals, its
state, its listens, timer and sensor repeat, its permissions and the events it
had queued, gets `on_rez` (ahead of those events) and no `state_entry`, and
every rez of one item resumes the same state.  The script's own clock stands
still in inventory: `llGetTime`, the timer's phase and a sensor repeat's phase
go on from where they were at the take.  A script that was stopped when taken
stays stopped, and when started runs from the top (measured 2026-12-13, D78).
`embed` records this for each running script of the object it stores, and a
rez restores it:

| Field | Type | Description |
|---|---|---|
| `state` | string | Current state |
| `globals` | {name: value} | Global variables |
| `time` | float | What `llGetTime` read at the take |
| `timer`, `timerdue` | float | `llSetTimerEvent` interval, and seconds from the take to the next tick |
| `sensor` | object | `llSensorRepeat`: `name`, `id`, `type`, `range`, `arc`, `rate`, and `due` (seconds to the next sweep) |
| `listens`, `nextlisten` | | `llListen` registrations (`handle`, `channel`, `name`, `id`, `msg`, `off` when disabled by `llListenControl`), and the last handle issued |
| `perms`, `permkey` | int, string | Granted permissions and the agent they are held for |
| `queue` | [event, ...] | Events queued at the take, in order: `name`, `args`, and `detected` records |
| `frame` | object | The handler in the middle of its event at the take, which the copy finishes before anything else: its `state`, `event` and starting `globals`, the `calls` it had made (`fn` and `result`), and `sleeping` / `sleep` when it was asleep in `llSleep`, with the seconds still to go |

A value is an object with one field naming its type: `{"integer": 5}`,
`{"float": "0.5"}`, `{"string": "a"}`, `{"key": "..."}`,
`{"vector": ["1", "2", "3"]}`, `{"rotation": ["0", "0", "0", "1"]}`,
`{"list": [...]}`.  Floats are written as strings so that infinities, NaN and
-0 survive.

A handler in the middle of its event at the take -- asleep in `llSleep`, or
busy -- resumes after every rez and finishes before `on_rez`, with what was
left of its sleep on the script's frozen clock (measured 2026-12-13, D81).  The
simulator cannot copy a running handler, so it keeps it as its start and the
results of the library calls it had made: the copy runs it again from the
start with each of those calls answered from the record and not performed
(nothing is said twice), which brings it to where the take found it, and runs
on from there for real.  A handler that has made more than 100000 library
calls, or that a reset is about to cut short, is not recorded; `embed` waits
for it to end (up to 30 seconds; a script that is still busy then restarts
from the top when rezzed, with a warning) and saves the state it ends in.  A
resumed handler that changes state clears the queue as any state change does,
`on_rez` and the saved events with it (measured 2026-12-16).  `llTarget` / `llRotTarget`
registrations, `llSetMemoryLimit`, `llMinEventDelay` and a granted URL are not
carried (unmeasured; a URL is released in SL).
Only `embed` records run state: `save` writes it where `embed` put it, inside
object items, but the scripts of objects standing in the world are saved as
source and start from the top when the world is loaded.

**Agent fields** (all optional except `uuid` and `name`)

| Field | Type | Description |
|---|---|---|
| `uuid` | string | Avatar key (immutable) |
| `name` | string | Legacy/display name |
| `pos` | [x, y, z] | Region position |
| `group` | string | Active group key |
| `inventory` | [item, ...] | The avatar's inventory items |

The first avatar in the loaded world becomes the CLI identity; if the world has
no avatars a fresh `Avatar` is created.

## Interactive CLI (world mode)

After all scripts start, `elslsim` presents a `elslsim> ` prompt.  Most
commands accept an optional leading object name to target a specific prim;
without it the command targets the default prim (the root prim of the first
object).

```
[OBJECT] <command> [args...]
```

### Commands

| Command | Description |
|---|---|
| `quit` | Stop all scripts and exit |
| `say CHANNEL MESSAGE` | Chat at normal range (20 m) on CHANNEL |
| `whisper CHANNEL MESSAGE` | Chat at whisper range (10 m) on CHANNEL |
| `shout CHANNEL MESSAGE` | Chat at shout range (100 m) on CHANNEL |
| `region-say CHANNEL MESSAGE` | Chat across the entire region (no range limit) |
| `[OBJECT] sayto CHANNEL MESSAGE` | Deliver chat directly to one prim, bypassing range |
| `[OBJECT] touch [FACE] [[x,y] ...]` | Send touch_start / touch / touch_end to a prim |
| `create NAME [X Y Z]` | Spawn a 0.5 m cube named NAME into the world (becomes the default) |
| `copy SOURCE [NEWNAME] [X Y Z]` | Duplicate a world object (fresh UUIDs) and start its scripts |
| `link ROOT CHILD [CHILD ...]` | Merge objects into ROOT's linked set |
| `script OBJECT NAME PATH` | Add and start an LSL file on an object |
| `start OBJECT NAME` | Start a stopped script (one delivered with `running` FALSE) |
| `notecard OBJECT NAME [PATH]` | Add a notecard to OBJECT's inventory (text from PATH, or empty) |
| `asset OBJECT TYPE NAME [UUID]` | Add an inventory item of any TYPE to OBJECT |
| `embed OBJECT SOURCE [ITEMNAME]` | Store world object SOURCE in OBJECT's inventory (rezzable), its running scripts with their run state |
| `inventory [OBJECT\|me] [TYPE]` | List the inventory of a prim or the avatar (optionally by TYPE) |
| `save PATH` | Write the whole world (objects + avatars) to a JSON file (the `-world` format) |
| `reply TEXT...` | Answer the avatar's pending llDialog button / llTextBox text |
| `tick [SECONDS]` | Advance the world clock to fire timer / sensor-repeat events |
| `default OBJECT` | Change the default target prim |
| `avatar UUID` | Set the avatar UUID reported as the chat sender |
| `file PATH` | Read and execute commands from a file |

**CHANNEL** is an integer (use `0` for public chat).

**OBJECT** is a prim name or UUID.  Names are matched against root prims
first; use `NAME.CHILDNAME` to target a child prim.  For the inventory commands
(`notecard`, `asset`, `embed`, `inventory`) the literal token `me` targets the
avatar's own inventory instead of a prim.

### Touch syntax

```
# Touch with default UV coords (0.5, 0.5) on the default prim
touch

# Touch a named prim on face 2
Root touch 2

# Touch with explicit UV coordinates
touch [0.3, 0.7] [0.1, 0.9]
```

### CLI examples

```
# Send "hello" on channel 0 to all nearby scripts
say 0 hello

# Send a private message directly to the "Vendor" prim on channel -99
Vendor sayto -99 "buy something"

# Touch the root prim of the first object
touch

# Load a batch of commands from a file
file setup.cli
```
