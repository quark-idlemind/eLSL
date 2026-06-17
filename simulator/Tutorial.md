# lslsim Tutorial: Building a World from Scratch

This walkthrough starts from an empty world and builds up a small scene
interactively: a few objects, a linked two-prim object, two scripts, and a
touch on one object that makes it talk to another.  At the end you save the
world to a JSON file and reload it.

Everything here uses the interactive CLI commands; see `CLI.md` for the full
command reference and `Usage.md` for the world-file format.

## 1. Start with an empty world

Pass `-new` to start with an empty world.  You name the file later when you
`save`, so no path is needed up front:

```
$ lslsim -new
starting an empty world; use 'save PATH' to write it
lslsim>
```

(`-world PATH` is for loading an existing world file; it errors out if PATH does
not exist.)

The prompt is ready for commands.  `list` shows nothing yet:

```
lslsim> list
lslsim>
```

## 2. Create some objects

`create NAME [X Y Z]` spawns a 0.5 m cube owned by your avatar at the given
region position (or at the avatar's location if omitted).  The new cube becomes
the default target.

```
lslsim> create Button 128.0 128.0 25.0
Created Button (a1b2...)
lslsim> create Lamp 130.0 128.0 25.0
Created Lamp (c3d4...)
lslsim> list
... two single-prim objects: Button, Lamp ...
```

## 3. Link prims into one object

Linking merges objects into a single linked set.  Make a little pedestal out of
two cubes, then link them.  The first argument is the root; every other argument
is merged in as a child.

```
lslsim> create Base  132.0 128.0 25.0
Created Base (...)
lslsim> create Top   132.0 128.0 25.6
Created Top (...)
lslsim> link Base Top
Linked 1 object(s) into Base (2 prims)
```

`Base` is now a two-prim object (root `Base`, child `Top`).  A child prim is
addressed as `ROOT.CHILD`, e.g. `Base.Top`.

## 4. Write two scripts

Save these two files next to where you launched lslsim.

`button.lsl` -- on touch, shout a toggle message on channel 5:

```lsl
default {
    touch_start(integer total) {
        llSay(5, "toggle");
    }
}
```

`lamp.lsl` -- listen on channel 5 and report each toggle:

```lsl
integer on = FALSE;
default {
    state_entry() {
        llListen(5, "", "", "");
    }
    listen(integer channel, string name, key id, string message) {
        if (message == "toggle") {
            on = !on;
            if (on) llOwnerSay("Lamp turned ON");
            else    llOwnerSay("Lamp turned OFF");
        }
    }
}
```

## 5. Add the scripts to the objects

`script OBJECT SCRIPTNAME PATH` adds the LSL file at PATH to the object's root
prim and starts it immediately.

```
lslsim> script Button button.lsl ./button.lsl
Added and started button.lsl on Button
lslsim> script Lamp lamp.lsl ./lamp.lsl
Added and started lamp.lsl on Lamp
```

The lamp's `state_entry` runs now and registers its `llListen`.  (The button has
no `state_entry`, so it just waits for a touch.)

## 6. Touch the button -> it talks to the lamp

Most commands take an optional **object prefix**: put the object name *first*,
then the command.  `Button touch` sends touch_start / touch / touch_end to
`Button` as if your avatar clicked it.  The button's `touch_start` does
`llSay(5, "toggle")`; the lamp is within chat range and listening on channel 5,
so its `listen` handler fires:

```
lslsim> Button touch
Lamp turned ON
lslsim> Button touch
Lamp turned OFF
```

(Without a prefix, `touch` would click the *default* object -- the most recently
created one -- so name the object explicitly here.)

That is one object (Button) communicating with another (Lamp) over a chat
channel -- exactly how a real in-world link of switch + light would behave.

## 7. Save and reload the world

`save PATH` writes every object -- prims, link structure, and inventory (the
scripts you added are stored by their file path) -- to a JSON file in the same
format `-world` reads:

```
lslsim> save garden.json
Saved 3 object(s) to garden.json
lslsim> quit
```

Reload it any time; the objects, the Base/Top link, and the scripts all come
back, and touching the button works exactly as before:

```
$ lslsim -world garden.json
lslsim> Button touch
Lamp turned ON
```

## Command summary used here

| Command | Purpose |
|---|---|
| `create NAME [X Y Z]` | Spawn a 0.5 m cube |
| `link ROOT CHILD [CHILD ...]` | Merge objects into one linked set |
| `script OBJECT NAME PATH` | Add and start an LSL file on an object |
| `OBJECT touch` | Click an object (fires touch_start/touch/touch_end) |
| `list [OBJECT]` | Inspect the world or one object's prims |
| `save PATH` | Persist the world to JSON |

The object name is a *prefix*: `Button touch`, `Lamp list`.  Commands that take
an explicit OBJECT argument (`link`, `script`) name it as an argument instead.

## Notes

- Chat range applies: `llSay` reaches ~20 m, `llShout` ~100 m, `llRegionSay`
  the whole region.  Keep communicating objects close, or use `llRegionSay` /
  `llRegionSayTo`.
- Timer- and sensor-driven scripts advance on the world clock; use
  `tick [SECONDS]` to step it (a real-time clock also runs while interactive).
- Saved script items keep the *path* you gave them, so keep the `.lsl` files
  alongside the world JSON (or embed the source inline in the JSON by editing
  the `data` field -- see `Usage.md`).
