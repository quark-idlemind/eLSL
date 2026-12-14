package simulator

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// CLIState holds the mutable state shared across command interpreter calls.
type CLIState struct {
	AvatarID   string    // UUID of the CLI user (source of events)
	AvatarName string    // display name used as the chat sender name
	Default    Prim      // default target prim for commands that take [OBJECT]
	World      *World    // shared world registry of all objects in the simulation
	Out        io.Writer // destination for list output; defaults to os.Stdout if nil
}

// out returns the writer for list output.
func (s *CLIState) out() io.Writer {
	if s.Out != nil {
		return s.Out
	}
	return os.Stdout
}

// objects returns a snapshot of the world's objects (nil if no world is set).
func (s *CLIState) objects() []*Object {
	if s.World == nil {
		return nil
	}
	return s.World.Objects()
}

// findPrim resolves a UUID or name to a prim across the world (nil if none).
func (s *CLIState) findPrim(name string) Prim {
	if s.World == nil {
		return nil
	}
	return s.World.FindPrim(name)
}

// avatar returns the CLI user's registered agent (nil if none).
func (s *CLIState) avatar() *Agent {
	if s.World == nil {
		return nil
	}
	return s.World.FindAgent(s.AvatarID)
}

// addToInventory adds item to the inventory of the named target, replacing any
// existing item of the same name.  The target is the CLI avatar when name is
// "me", otherwise a prim resolved by name/UUID; adding to a prim also fires
// changed(CHANGED_INVENTORY).  Returns a display label and true on success, or
// ("", false) when the target cannot be found.
func (s *CLIState) addToInventory(name string, item InventoryItem) (string, bool) {
	if strings.EqualFold(name, "me") {
		a := s.avatar()
		if a == nil {
			return "", false
		}
		a.Lock()
		a.Inventory = upsertInventory(a.Inventory, item)
		a.Unlock()
		return s.AvatarName + " (avatar)", true
	}
	p := s.findPrim(name)
	if p == nil {
		return "", false
	}
	pb := p.Base()
	pb.Lock()
	pb.Inventory = upsertInventory(pb.Inventory, item)
	pb.Unlock()
	pb.DeliverEvent("changed", IntVal(changedInventory))
	return name, true
}

// resolveInventory returns a snapshot of the inventory of the command's target
// along with a display label.  The target is the OBJECT prefix prim when set,
// otherwise "me" (the avatar) or a prim named by the first argument, otherwise
// the default prim.  Returns ok=false when no target can be resolved.
func (s *CLIState) resolveInventory(target Prim, args []Token) ([]InventoryItem, string, bool) {
	if target != nil {
		pb := target.Base()
		pb.Lock()
		inv := append([]InventoryItem(nil), pb.Inventory...)
		name := pb.Name
		pb.Unlock()
		return inv, name, true
	}
	if len(args) > 0 && !args[0].quoted {
		if name, err := args[0].AsString(); err == nil {
			if strings.EqualFold(name, "me") {
				a := s.avatar()
				if a == nil {
					return nil, "", false
				}
				a.Lock()
				inv := append([]InventoryItem(nil), a.Inventory...)
				a.Unlock()
				return inv, s.AvatarName + " (avatar)", true
			}
			if p := s.findPrim(name); p != nil {
				pb := p.Base()
				pb.Lock()
				inv := append([]InventoryItem(nil), pb.Inventory...)
				pb.Unlock()
				return inv, name, true
			}
		}
	}
	if s.Default != nil {
		pb := s.Default.Base()
		pb.Lock()
		inv := append([]InventoryItem(nil), pb.Inventory...)
		name := pb.Name
		pb.Unlock()
		return inv, name, true
	}
	return nil, "", false
}

// listInventory prints one line per inventory item: "<index>: <type> <name>
// (<uuid>)".  When filter is a valid INVENTORY_* type only items of that type
// are shown; pass filter < 0 (INVENTORY_ALL) to show everything.
func listInventory(w io.Writer, label string, inv []InventoryItem, filter int) {
	shown := 0
	for i := range inv {
		if filter >= 0 && inv[i].Type != filter {
			continue
		}
		typ := inventoryTypeStrings[inv[i].Type]
		if typ == "" {
			typ = "unknown"
		}
		fmt.Fprintf(w, "%d: %s %s (%s)\n", i, typ, inv[i].Name, inv[i].UUID)
		shown++
	}
	if shown == 0 {
		fmt.Fprintf(w, "%s: no inventory items\n", label)
	}
}

// upsertInventory returns inv with item appended, or replacing any existing
// item that has the same name.
func upsertInventory(inv []InventoryItem, item InventoryItem) []InventoryItem {
	for i := range inv {
		if inv[i].Name == item.Name {
			inv[i] = item
			return inv
		}
	}
	return append(inv, item)
}

// cliOrigin is the avatar position used for CLI chat range calculations.
var cliOrigin = Vector{128, 128, 20}

// broadcastFromCLI delivers a listen event to every script in every prim
// within rangeM metres of cliOrigin.  Pass rangeM <= 0 for no distance limit.
func broadcastFromCLI(state *CLIState, channel int32, msg string, rangeM float32) {
	limitSq := rangeM * rangeM
	listenArgs := []Value{
		IntVal(channel),
		StringVal(state.AvatarName),
		KeyVal(state.AvatarID),
		StringVal(msg),
	}
	for _, obj := range state.objects() {
		for _, prim := range obj.Prims {
			pb := prim.Base()
			if rangeM > 0 && distanceSq(cliOrigin, pb.WorldPos()) > limitSq {
				continue
			}
			pb.Lock()
			scripts := append([]*Sim(nil), pb.Scripts...)
			pb.Unlock()
			for _, sim := range scripts {
				if sim.ShouldDeliver(channel, state.AvatarName, state.AvatarID, msg) {
					sim.EnqueueEvent("listen", listenArgs...)
				}
			}
		}
	}
}

// sayToTarget delivers a listen event directly to the scripts in target.
func sayToTarget(state *CLIState, target Prim, channel int32, msg string) {
	listenArgs := []Value{
		IntVal(channel),
		StringVal(state.AvatarName),
		KeyVal(state.AvatarID),
		StringVal(msg),
	}
	pb := target.Base()
	pb.Lock()
	scripts := append([]*Sim(nil), pb.Scripts...)
	pb.Unlock()
	for _, sim := range scripts {
		if sim.ShouldDeliver(channel, state.AvatarName, state.AvatarID, msg) {
			sim.EnqueueEvent("listen", listenArgs...)
		}
	}
}

// ProcessCommand processes a single tokenized command line.
// It returns true to continue reading commands, or false to stop (quit).
func ProcessCommand(tokens []Token, state *CLIState) bool {
	if len(tokens) == 0 {
		return true
	}

	// If the first token names a known prim, consume it as the optional OBJECT prefix.
	var target Prim
	offset := 0
	if s, err := tokens[0].AsString(); err == nil && !tokens[0].quoted {
		if p := state.findPrim(s); p != nil {
			target = p
			offset = 1
		}
	}

	if offset >= len(tokens) {
		fmt.Fprintln(os.Stderr, "elslsim: missing command after object name")
		return true
	}

	cmd, err := tokens[offset].AsString()
	if err != nil {
		fmt.Fprintf(os.Stderr, "elslsim: %v\n", err)
		return true
	}
	args := tokens[offset+1:]

	switch cmd {
	case "help", "?":
		printHelp(state.out())
		return true

	case "quit":
		return false

	case "avatar":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: avatar UUID")
			return true
		}
		id, _ := args[0].AsString()
		state.AvatarID = id
		// Register (or refresh) the avatar as an agent so the key resolver,
		// llGetAgentSize, llKey2Name, etc. can see it (Category F).
		if state.World != nil {
			state.World.AddAgent(NewAgent(id, state.AvatarName, cliOrigin))
		}
		return true

	case "default":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: default OBJECT")
			return true
		}
		name, _ := args[0].AsString()
		p := state.findPrim(name)
		if p == nil {
			fmt.Fprintf(os.Stderr, "default: prim %q not found\n", name)
			return true
		}
		state.Default = p
		return true

	case "create":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: create NAME [X Y Z]")
			return true
		}
		if state.World == nil {
			fmt.Fprintln(os.Stderr, "create: no world registry")
			return true
		}
		name, _ := args[0].AsString()
		pos := cliOrigin
		if len(args) >= 4 {
			if x, err := args[1].AsFloat(); err == nil {
				pos[0] = x
			}
			if y, err := args[2].AsFloat(); err == nil {
				pos[1] = y
			}
			if z, err := args[3].AsFloat(); err == nil {
				pos[2] = z
			}
		}
		obj := NewCubeObject(name, state.AvatarID, pos)
		state.World.Add(obj)
		state.Default = obj.Prims[0]
		fmt.Fprintf(state.out(), "Created %s (%s)\n", name, obj.Prims[0].Base().UUID)
		return true

	case "link":
		// link ROOT CHILD [CHILD...] -- merge each CHILD object into ROOT's
		// linkset (ROOT stays the root prim).
		if len(args) < 2 || state.World == nil {
			fmt.Fprintln(os.Stderr, "usage: link ROOT CHILD [CHILD ...]")
			return true
		}
		rootName, _ := args[0].AsString()
		rootPrim := state.findPrim(rootName)
		if rootPrim == nil {
			fmt.Fprintf(os.Stderr, "link: object %q not found\n", rootName)
			return true
		}
		root := rootPrim.Base().Object
		linked := 0
		for _, a := range args[1:] {
			cn, _ := a.AsString()
			cp := state.findPrim(cn)
			if cp == nil || cp.Base().Object == root {
				fmt.Fprintf(os.Stderr, "link: skipping %q\n", cn)
				continue
			}
			mergeObjects(state.World, root, cp.Base().Object)
			linked++
		}
		if linked > 0 {
			deliverChangedLink(scriptsIn(root))
		}
		fmt.Fprintf(state.out(), "Linked %d object(s) into %s (%d prims)\n", linked, rootName, len(root.Prims))
		return true

	case "script":
		// script OBJECT SCRIPTNAME PATH -- add the LSL file at PATH to OBJECT's
		// root prim inventory and start it.
		if len(args) < 3 || state.World == nil {
			fmt.Fprintln(os.Stderr, "usage: script OBJECT SCRIPTNAME PATH")
			return true
		}
		objName, _ := args[0].AsString()
		scriptName, _ := args[1].AsString()
		path, _ := args[2].AsString()
		p := state.findPrim(objName)
		if p == nil {
			fmt.Fprintf(os.Stderr, "script: object %q not found\n", objName)
			return true
		}
		pb := p.Base()
		item := NewScriptInventoryItem(scriptName, path, pb.Owner)
		pb.Lock()
		pb.Inventory = append(pb.Inventory, item)
		pb.Unlock()
		if sim := state.World.StartScript(p, item); sim != nil {
			fmt.Fprintf(state.out(), "Added and started %s on %s\n", scriptName, objName)
		} else {
			fmt.Fprintf(os.Stderr, "script: failed to start %s (compile error or no loader)\n", scriptName)
		}
		return true

	case "start":
		// start OBJECT SCRIPTNAME -- start a stopped script by hand, as ticking
		// "Running" in the viewer does.  It reads the start parameter its item
		// has carried since it arrived.
		if len(args) < 2 || state.World == nil {
			fmt.Fprintln(os.Stderr, "usage: start OBJECT SCRIPTNAME")
			return true
		}
		objName, _ := args[0].AsString()
		scriptName, _ := args[1].AsString()
		p := state.findPrim(objName)
		if p == nil {
			fmt.Fprintf(os.Stderr, "start: object %q not found\n", objName)
			return true
		}
		if sim := state.World.StartStoppedScript(p, scriptName); sim != nil {
			fmt.Fprintf(state.out(), "Started %s on %s\n", scriptName, objName)
		} else {
			fmt.Fprintf(os.Stderr, "start: no stopped script %q on %s (or it failed to compile)\n", scriptName, objName)
		}
		return true

	case "copy":
		// copy SOURCE [NEWNAME] [X Y Z] -- duplicate a world object (fresh UUIDs)
		// and start its scripts.  An all-numeric token after SOURCE is taken as
		// the start of X Y Z, so a rename is optional.
		if len(args) < 1 || state.World == nil {
			fmt.Fprintln(os.Stderr, "usage: copy SOURCE [NEWNAME] [X Y Z]")
			return true
		}
		srcName, _ := args[0].AsString()
		src := state.findPrim(srcName)
		if src == nil {
			fmt.Fprintf(os.Stderr, "copy: object %q not found\n", srcName)
			return true
		}
		clone, err := CloneObject(src.Base().Object)
		if err != nil {
			fmt.Fprintf(os.Stderr, "copy: %v\n", err)
			return true
		}
		root := clone.Prims[0].Base()
		rest := args[1:]
		if len(rest) > 0 {
			if _, ferr := rest[0].AsFloat(); ferr != nil {
				root.Name, _ = rest[0].AsString()
				rest = rest[1:]
			}
		}
		if len(rest) >= 3 {
			pos := root.Pos
			if x, e := rest[0].AsFloat(); e == nil {
				pos[0] = x
			}
			if y, e := rest[1].AsFloat(); e == nil {
				pos[1] = y
			}
			if z, e := rest[2].AsFloat(); e == nil {
				pos[2] = z
			}
			root.Pos = pos
		}
		// Stamp ownership on every prim (the clone is not started yet, so these
		// otherwise lock-guarded fields are safe to set here).
		for _, p := range clone.Prims {
			b := p.Base()
			b.Owner = state.AvatarID
			if b.Creator == "" || b.Creator == NullKey {
				b.Creator = state.AvatarID
			}
		}
		state.World.StartObject(clone)
		state.Default = clone.Prims[0]
		fmt.Fprintf(state.out(), "Copied %s to %s (%s)\n", srcName, root.Name, root.UUID)
		return true

	case "embed":
		// embed OBJECT SOURCE [ITEMNAME] -- store world object SOURCE inside
		// OBJECT's inventory as an "object" item (rezzable via llRezObject).
		// Its running scripts keep their run state (D78, runstate.go).
		if len(args) < 2 || state.World == nil {
			fmt.Fprintln(os.Stderr, "usage: embed OBJECT SOURCE [ITEMNAME]")
			return true
		}
		targetName, _ := args[0].AsString()
		srcName, _ := args[1].AsString()
		src := state.findPrim(srcName)
		if src == nil {
			fmt.Fprintf(os.Stderr, "embed: source object %q not found\n", srcName)
			return true
		}
		data, busy, err := objectInventoryJSON(src.Base().Object)
		if err != nil {
			fmt.Fprintf(os.Stderr, "embed: %v\n", err)
			return true
		}
		for _, b := range busy {
			fmt.Fprintf(os.Stderr, "embed: script %s did not finish its event in time; it will start from the top when rezzed\n", b)
		}
		// Default the item name to the source object's root prim name.
		srcRoot := src.Base().Object.Prims[0].Base()
		srcRoot.Lock()
		itemName := srcRoot.Name
		srcRoot.Unlock()
		if len(args) >= 3 {
			itemName, _ = args[2].AsString()
		}
		item := newInventoryItem(itemName, InventoryObject, data, state.AvatarID)
		label, ok := state.addToInventory(targetName, item)
		if !ok {
			fmt.Fprintf(os.Stderr, "embed: target %q not found\n", targetName)
			return true
		}
		fmt.Fprintf(state.out(), "Embedded %s into %s as %q\n", srcName, label, itemName)
		return true

	case "asset":
		// asset OBJECT TYPE NAME [UUID] -- add an inventory item of any type
		// (texture, sound, animation, landmark, ...) to OBJECT.
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: asset OBJECT TYPE NAME [UUID]")
			return true
		}
		targetName, _ := args[0].AsString()
		typeName, _ := args[1].AsString()
		itemName, _ := args[2].AsString()
		invType, known := inventoryTypeNames[typeName]
		if !known {
			fmt.Fprintf(os.Stderr, "asset: unknown inventory type %q\n", typeName)
			return true
		}
		item := newInventoryItem(itemName, invType, "", state.AvatarID)
		// An explicit UUID becomes the item's key (what llGetInventoryKey returns
		// for assets like textures and sounds); otherwise the fresh UUID stands.
		if len(args) >= 4 {
			if uuid, _ := args[3].AsString(); uuid != "" {
				item.UUID = uuid
			}
		}
		label, ok := state.addToInventory(targetName, item)
		if !ok {
			fmt.Fprintf(os.Stderr, "asset: target %q not found\n", targetName)
			return true
		}
		fmt.Fprintf(state.out(), "Added %s %q to %s\n", typeName, itemName, label)
		return true

	case "notecard":
		// notecard OBJECT NAME [PATH] -- add a notecard to OBJECT, with text read
		// from PATH (or an empty notecard when PATH is omitted).
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: notecard OBJECT NAME [PATH]")
			return true
		}
		targetName, _ := args[0].AsString()
		cardName, _ := args[1].AsString()
		data := ""
		if len(args) >= 3 {
			path, _ := args[2].AsString()
			b, rerr := os.ReadFile(path)
			if rerr != nil {
				fmt.Fprintf(os.Stderr, "notecard: %v\n", rerr)
				return true
			}
			data = string(b)
		}
		item := newInventoryItem(cardName, InventoryNotecard, data, state.AvatarID)
		label, ok := state.addToInventory(targetName, item)
		if !ok {
			fmt.Fprintf(os.Stderr, "notecard: target %q not found\n", targetName)
			return true
		}
		fmt.Fprintf(state.out(), "Added notecard %q to %s\n", cardName, label)
		return true

	case "save":
		// save PATH -- write the whole world to a JSON file (the -world format).
		if len(args) < 1 || state.World == nil {
			fmt.Fprintln(os.Stderr, "usage: save PATH")
			return true
		}
		path, _ := args[0].AsString()
		objs := state.World.Objects()
		agents := state.World.Agents()
		if err := SaveWorld(path, objs, agents); err != nil {
			fmt.Fprintf(os.Stderr, "save: %v\n", err)
			return true
		}
		fmt.Fprintf(state.out(), "Saved %d object(s) and %d avatar(s) to %s\n", len(objs), len(agents), path)
		return true

	case "tick":
		// Advance the world clock so timer / sensor-repeat events fire (Phase 3
		// G10).  Defaults to 1 second.
		if state.World == nil {
			fmt.Fprintln(os.Stderr, "tick: no world registry")
			return true
		}
		secs := 1.0
		if len(args) >= 1 {
			if f, err := args[0].AsFloat(); err == nil {
				secs = float64(f)
			}
		}
		state.World.AdvanceTime(secs)
		return true

	case "time":
		// time [TIMESTAMP] -- show, or set and show, the simulated wall clock.
		if state.World == nil {
			fmt.Fprintln(os.Stderr, "time: no world registry")
			return true
		}
		if len(args) >= 1 {
			ts, _ := args[0].AsString()
			t, err := ParseSimTime(ts)
			if err != nil {
				fmt.Fprintf(os.Stderr, "time: %v\n", err)
				return true
			}
			state.World.SetSimTime(t)
		}
		fmt.Fprintln(state.out(), state.World.SimTime().UTC().Format("2006-01-02T15:04:05.000000Z"))
		return true

	case "touch":
		t := target
		if t == nil {
			t = state.Default
		}
		if t == nil {
			fmt.Fprintln(os.Stderr, "touch: no target prim")
			return true
		}
		doTouch(state, t.Base(), args)
		return true

	case "say":
		ch, msg, ok := parseChatArgs(args)
		if !ok {
			fmt.Fprintln(os.Stderr, "usage: say CHANNEL STRING")
			return true
		}
		broadcastFromCLI(state, ch, msg, 20)
		return true

	case "whisper":
		ch, msg, ok := parseChatArgs(args)
		if !ok {
			fmt.Fprintln(os.Stderr, "usage: whisper CHANNEL STRING")
			return true
		}
		broadcastFromCLI(state, ch, msg, 10)
		return true

	case "shout":
		ch, msg, ok := parseChatArgs(args)
		if !ok {
			fmt.Fprintln(os.Stderr, "usage: shout CHANNEL STRING")
			return true
		}
		broadcastFromCLI(state, ch, msg, 100)
		return true

	case "region-say":
		ch, msg, ok := parseChatArgs(args)
		if !ok {
			fmt.Fprintln(os.Stderr, "usage: region-say CHANNEL STRING")
			return true
		}
		broadcastFromCLI(state, ch, msg, 0)
		return true

	case "sayto":
		t := target
		if t == nil {
			t = state.Default
		}
		if t == nil {
			fmt.Fprintln(os.Stderr, "sayto: no target prim")
			return true
		}
		ch, msg, ok := parseChatArgs(args)
		if !ok {
			fmt.Fprintln(os.Stderr, "usage: [OBJECT] sayto CHANNEL STRING")
			return true
		}
		sayToTarget(state, t, ch, msg)
		return true

	case "reply":
		// Answer the most recent dialog/text box shown to the current avatar
		// (Category H).  The remaining tokens form the button label or typed
		// text; the reply is delivered as a listen on the dialog's channel.
		if state.World == nil {
			fmt.Fprintln(os.Stderr, "reply: no world registry")
			return true
		}
		parts := make([]string, 0, len(args))
		for _, a := range args {
			if str, err := a.AsString(); err == nil {
				parts = append(parts, str)
			}
		}
		response := strings.Join(parts, " ")
		if !state.World.ReplyDialog(state.AvatarID, response) {
			fmt.Fprintln(os.Stderr, "reply: no pending dialog for the avatar (or invalid button)")
		}
		return true

	case "list":
		obj := (*Object)(nil)
		if target != nil {
			obj = target.Base().Object
		} else if len(args) > 0 {
			name, _ := args[0].AsString()
			p := state.findPrim(name)
			if p == nil {
				fmt.Fprintf(os.Stderr, "list: prim %q not found\n", name)
				return true
			}
			obj = p.Base().Object
		}
		if obj != nil {
			listPrims(state.out(), obj)
		} else {
			listObjects(state.out(), state.objects())
		}
		return true

	case "inventory", "inv":
		// inventory [OBJECT|me] [TYPE] -- list the inventory of a prim or the
		// avatar (one line per item: index, type, name, UUID).  The target is the
		// OBJECT prefix when given, else "me" or a prim named in args, else the
		// default prim.  An optional trailing TYPE name filters the listing.
		inv, label, ok := state.resolveInventory(target, args)
		if !ok {
			fmt.Fprintln(os.Stderr, "inventory: no target prim (use 'inventory OBJECT', 'inventory me', or set a default)")
			return true
		}
		filter := -1
		rest := args
		if target == nil && len(rest) > 0 && !rest[0].quoted {
			if s, err := rest[0].AsString(); err == nil && (strings.EqualFold(s, "me") || state.findPrim(s) != nil) {
				rest = rest[1:]
			}
		}
		if len(rest) > 0 {
			typeName, _ := rest[0].AsString()
			t, known := inventoryTypeNames[typeName]
			if !known {
				fmt.Fprintf(os.Stderr, "inventory: unknown inventory type %q\n", typeName)
				return true
			}
			filter = t
		}
		listInventory(state.out(), label, inv, filter)
		return true

	case "file":
		if len(args) < 1 {
			fmt.Fprintln(os.Stderr, "usage: file PATH")
			return true
		}
		path, _ := args[0].AsString()
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "file: %v\n", err)
			return true
		}
		defer f.Close()
		if err := Interactive(f, "", func(t []Token) bool {
			return ProcessCommand(t, state)
		}); err != nil && err != io.EOF {
			fmt.Fprintf(os.Stderr, "file: %v\n", err)
		}
		return true

	default:
		fmt.Fprintf(os.Stderr, "elslsim: unknown command %q\n", cmd)
		return true
	}
}

// cliCommand pairs a command's usage line with a one-line description, for the
// "help" listing.  Keep this in sync with the switch in ProcessCommand and the
// command reference in CLI.md.
type cliCommand struct {
	usage string
	desc  string
}

// cliCommands lists every interpreter command in the order help displays them.
var cliCommands = []cliCommand{
	{"help", "Show this list of commands."},

	{"asset OBJECT TYPE NAME [UUID]", "Add an inventory item of any TYPE (texture, sound, ...) to OBJECT."},
	{"avatar UUID", "Set the UUID that command-line events appear to come from."},
	{"copy SOURCE [NEWNAME] [X Y Z]", "Duplicate a world object with fresh UUIDs and start its scripts."},
	{"create NAME [X Y Z]", "Create a 0.5m box owned by the avatar and make it the default."},
	{"default OBJECT", "Set the default target prim for commands that omit OBJECT."},
	{"embed OBJECT SOURCE [ITEMNAME]", "Store world object SOURCE inside OBJECT's inventory (rezzable)."},
	{"file PATH", "Read and run commands from the file at PATH."},
	{"inventory [OBJECT|me] [TYPE]", "List the inventory of a prim or the avatar (optionally by TYPE)."},
	{"link ROOT CHILD [CHILD ...]", "Merge each CHILD object into ROOT's linkset (fires changed)."},
	{"list [OBJECT]", "List objects in the world, or the prims of OBJECT."},
	{"notecard OBJECT NAME [PATH]", "Add a notecard to OBJECT (text from PATH, or empty)."},
	{"region-say CHANNEL STRING", "Chat STRING on CHANNEL to every prim in the region."},
	{"reply TEXT...", "Answer the avatar's most recent dialog or text box."},
	{"save PATH", "Write the whole world to PATH as JSON (the -world format)."},
	{"say CHANNEL STRING", "Chat STRING on CHANNEL to prims within 20m."},
	{"[OBJECT] sayto CHANNEL STRING", "Chat STRING on CHANNEL only to OBJECT."},
	{"script OBJECT SCRIPTNAME PATH", "Add the LSL file at PATH to OBJECT and start it."},
	{"shout CHANNEL STRING", "Chat STRING on CHANNEL to prims within 100m."},
	{"start OBJECT SCRIPTNAME", "Start a stopped script in OBJECT (one delivered with running=FALSE)."},
	{"tick [SECONDS]", "Advance the world clock by SECONDS (default 1) to fire timers."},
	{"time [TIMESTAMP]", "Show, or set and show, the simulated wall clock (UTC)."},
	{"[OBJECT] touch [FACE [[x,y] ...]]", "Send a touch_start/touch/touch_end sequence to OBJECT."},
	{"whisper CHANNEL STRING", "Chat STRING on CHANNEL to prims within 10m."},

	{"quit", "Exit the simulation."},
}

// printHelp writes the command list with aligned usage and descriptions.
func printHelp(w io.Writer) {
	width := 0
	for _, c := range cliCommands {
		if len(c.usage) > width {
			width = len(c.usage)
		}
	}
	fmt.Fprintln(w, "Commands (an OBJECT name may precede event commands):")
	for _, c := range cliCommands {
		fmt.Fprintf(w, "  %-*s  %s\n", width, c.usage, c.desc)
	}
	fmt.Fprintln(w, "An inventory target (asset/embed/notecard OBJECT) may be 'me' for the avatar.")
}

// primTypeName returns the world-JSON type string for a PrimType* constant.
func primTypeName(t int) string {
	switch t {
	case PrimTypeBox:
		return "box"
	case PrimTypeCylinder:
		return "cylinder"
	case PrimTypePrism:
		return "prism"
	case PrimTypeSphere:
		return "sphere"
	case PrimTypeTorus:
		return "torus"
	case PrimTypeTube:
		return "tube"
	case PrimTypeRing:
		return "ring"
	case PrimTypeSculpt:
		return "sculpt"
	default:
		return "unknown"
	}
}

// listObjects prints one line per object: "<root-name> (<root-uuid>) (<N>
// prim[s])".  The UUID disambiguates objects that share a name.
func listObjects(w io.Writer, objects []*Object) {
	for _, obj := range objects {
		if len(obj.Prims) == 0 {
			continue
		}
		root := obj.Prims[0].Base()
		root.Lock()
		name := root.Name
		root.Unlock()
		n := len(obj.Prims)
		noun := "prims"
		if n == 1 {
			noun = "prim"
		}
		// UUID is read-only after construction -- no lock required.
		fmt.Fprintf(w, "%s (%s) (%d %s)\n", name, root.UUID, n, noun)
	}
}

// listPrims prints one line per prim in obj: "link <N>: <name> (<type>)".
func listPrims(w io.Writer, obj *Object) {
	for _, prim := range obj.Prims {
		pb := prim.Base()
		pb.Lock()
		name := pb.Name
		t := pb.Type
		pb.Unlock()
		link := primLinkNum(pb, obj)
		fmt.Fprintf(w, "link %d: %s (%s)\n", link, name, primTypeName(t))
	}
}

// parseChatArgs extracts CHANNEL (integer) and STRING (remaining tokens joined
// by spaces) from args.  Returns false if the minimum required tokens are absent.
func parseChatArgs(args []Token) (int32, string, bool) {
	if len(args) < 2 {
		return 0, "", false
	}
	n, err := args[0].AsInt()
	if err != nil {
		return 0, "", false
	}
	var parts []string
	for _, t := range args[1:] {
		s, err := t.AsString()
		if err != nil {
			break
		}
		parts = append(parts, s)
	}
	return int32(n), strings.Join(parts, " "), true
}

// doTouch sends the touch_start / touch / touch_end sequence to pb, with the CLI
// avatar as the toucher.  args may contain an optional face integer followed by
// zero or more [s,t] surface-coordinate pairs; touch_start and touch_end use the
// first and last coordinate respectively and each [s,t] pair fires one touch.
func doTouch(state *CLIState, pb *PrimBase, args []Token) {
	// A real touch reports a real face; the face defaults to 0 (see CLI.md) when
	// the command omits it.
	face := int32(0)
	i := 0
	// Consume optional face integer.
	if i < len(args) {
		if n, err := args[i].AsInt(); err == nil {
			face = int32(n)
			i++
		}
	}
	// Parse [s,t] coordinate pairs.
	coords := parseXYCoords(args[i:])
	if len(coords) == 0 {
		coords = [][2]float32{{0.5, 0.5}}
	}

	detect := func(c [2]float32) DetectedRecord {
		return state.toucherDetect(pb, face, Vector{c[0], c[1], 0})
	}

	pb.DeliverTouch("touch_start", detect(coords[0]))
	for _, c := range coords {
		pb.DeliverTouch("touch", detect(c))
	}
	pb.DeliverTouch("touch_end", detect(coords[len(coords)-1]))
}

// toucherDetect builds the DetectedRecord for the CLI avatar touching prim pb.
// When the avatar is a registered agent (Category F) its real name, position,
// and group are used; otherwise the CLI identity and the avatar origin stand in.
// The touch geometry (face and s/t) comes from the touch command.
func (state *CLIState) toucherDetect(pb *PrimBase, face int32, st Vector) DetectedRecord {
	rec := NewTouchDetect()
	id := state.AvatarID
	if id == "" {
		id = NullKey
	}
	rec.Key = id
	rec.Owner = id // an avatar owns itself
	rec.Name = state.AvatarName
	rec.Type = DetectAgent
	rec.Pos = cliOrigin
	rec.TouchPos = cliOrigin
	if state.World != nil {
		if a := state.World.FindAgent(id); a != nil {
			a.Lock()
			rec.Name = a.Name
			rec.Pos = a.Pos
			rec.TouchPos = a.Pos
			rec.Group = a.Group
			a.Unlock()
		}
	}
	rec.LinkNumber = primLinkNum(pb, pb.Object)
	rec.TouchFace = face
	rec.TouchST = st
	rec.TouchUV = st
	return rec
}

// parseXYCoords parses zero or more [x,y] coordinate pairs from tokens.
// The lexer emits '[', ']', and ',' as single-byte tokens (t.c != 0).
func parseXYCoords(tokens []Token) [][2]float32 {
	var result [][2]float32
	i := 0
	for i < len(tokens) {
		if tokens[i].c != '[' {
			break
		}
		i++ // '['
		var x, y float32
		if i < len(tokens) {
			if f, err := tokens[i].AsFloat(); err == nil {
				x = f
			}
			i++
		}
		if i < len(tokens) && tokens[i].c == ',' {
			i++ // ','
		}
		if i < len(tokens) {
			if f, err := tokens[i].AsFloat(); err == nil {
				y = f
			}
			i++
		}
		if i < len(tokens) && tokens[i].c == ']' {
			i++ // ']'
		}
		result = append(result, [2]float32{x, y})
	}
	return result
}
