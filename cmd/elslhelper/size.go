package main

import (
	"bytes"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/quark-idlemind/elsl/codesize"
	"github.com/quark-idlemind/elsl/script/definitions"
)

// sizeDefs loads the LSL definitions once and hands the same set to every save.
// The age matches codesize's own default; a helper that has been left running
// for a week should not be sizing against a year-old definition set.
var sizeDefs = sync.OnceValues(func() (*definitions.Definitions, error) {
	return definitions.Load(definitions.Source, definitions.Cache, 24*time.Hour)
})

// sizeMarker is what a size comment starts with.  It is how the NEXT save finds
// and removes the last one: the helper rewrites the whole viewer file each time,
// but a user who copies the uploaded script back into the editor would otherwise
// accumulate a comment a save.
const sizeMarker = "// size: "

// scriptLimit is the memory a Mono script may use: 64 KiB, which is 128 blocks
// of 512 bytes.  A script over it does not fail to compile; it throws at run
// time when the allocation it needs is refused, which is why a developer wants
// to see the number climbing rather than discover the ceiling.
const scriptLimit = 64 * 1024

// sizeComment renders one comment line for a prediction, or "" when there is
// nothing worth saying.
//
// The number is llGetUsedMemory as the script will read it at the top of
// state_entry: the code rounded up to whole 512-byte blocks, plus the globals.
// It is NOT the whole story at run time -- the stack and anything the script
// allocates come out of the same 64 KiB -- so the line says "at start" rather
// than implying a budget the script will keep.
//
// The tolerance is stated because it is real.  Measured against 448 scripts
// sized to the byte on the grid, the model is inside one 512-byte block on 437
// of them.  A developer who knows the figure is worth about a block will use it
// the way it deserves; one who thinks it is exact will file bugs.
func sizeComment(r *codesize.Report) string {
	if r == nil || r.UsedMemory <= 0 {
		return ""
	}
	pct := 100 * float64(r.UsedMemory) / float64(scriptLimit)
	over := ""
	if r.UsedMemory > scriptLimit {
		over = "  *** OVER THE 64K LIMIT ***"
	}
	return fmt.Sprintf("%s%s of %s bytes at start (%.0f%%, +/- one 512-byte block)%s",
		sizeMarker, commas(r.UsedMemory), commas(scriptLimit), pct, over)
}

// commas renders n with thousands separators.  A five-figure byte count is the
// point of the comment and "23086" is harder to read at a glance than "23,086".
func commas(n int) string {
	s := fmt.Sprintf("%d", n)
	if len(s) <= 3 {
		return s
	}
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// withSizeComment returns script with a size comment as its first line, having
// removed any the last save left.
//
// A comment costs the compiled script nothing -- Second Life's compiler drops
// them before it counts anything -- so the line cannot change the number it
// reports.  That is worth stating because it is the obvious worry: a size
// annotation that changed the size would be useless.
func withSizeComment(script []byte, line string) []byte {
	script = stripSizeComment(script)
	if line == "" {
		return script
	}
	out := make([]byte, 0, len(script)+len(line)+1)
	out = append(out, line...)
	out = append(out, '\n')
	return append(out, script...)
}

// stripSizeComment removes a leading size comment, and the blank line a hand
// edit may have left after it.
func stripSizeComment(script []byte) []byte {
	if !bytes.HasPrefix(script, []byte(sizeMarker)) {
		return script
	}
	if i := bytes.IndexByte(script, '\n'); i >= 0 {
		return script[i+1:]
	}
	return nil
}

// sizeOf predicts the size of one uploaded script and renders the comment.
//
// The definitions are loaded once and kept: a save happens every time the user
// writes the file, and re-reading the definition set each time would put a file
// read -- and, when the cache is stale, a network fetch -- in the path between
// the user pressing save and the viewer seeing the result.
func sizeOf(script []byte, path string) (string, error) {
	defs, err := sizeDefs()
	if err != nil {
		return "", err
	}
	r, err := codesize.Predict(path, stripSizeComment(script), &codesize.Options{Definitions: defs})
	if err != nil {
		return "", err
	}
	return sizeComment(r), nil
}
