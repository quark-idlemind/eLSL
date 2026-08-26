package main

import (
	"bytes"
	"strings"
)

// markerPrefix tags a line elslc emits for this tool rather than for the
// uploaded script.  Every such line is stripped from the output before it
// reaches the viewer.  The trailing space is deliberate: it keeps the marker
// from matching the "//##--" fences of the -c wrapped-source block, which start
// with "//##" (two hashes, no space) and must survive to the viewer.
const markerPrefix = "//# "

// dependMarker is the marker (a markerPrefix line) that also names a file the
// transform pulled in via #include/#import, recorded for change-watching.
const dependMarker = "//# depend:"

// showSizeMarker is the marker elslc emits when the script carries
// `#pragma show-size`: the author is asking for the same size comment the
// --size flag adds, from inside the script.
const showSizeMarker = "//# show-size"

// splitDeps separates elslc's tool-only "//# " marker lines from the rest of
// its output.  It returns the paths named by "//# depend:" lines (in emission
// order) and the output with every marker line removed; all other bytes are
// preserved verbatim, so a "//##--" fence or a wrapped "// //# ..." source line
// is left untouched.
func splitDeps(out []byte) (deps []string, showSize bool, rest []byte) {
	if !bytes.Contains(out, []byte(markerPrefix)) {
		return nil, false, out
	}
	lines := bytes.Split(out, []byte("\n"))
	kept := lines[:0] // safe: the write cursor never passes the read cursor
	for _, ln := range lines {
		if bytes.HasPrefix(ln, []byte(markerPrefix)) {
			if bytes.HasPrefix(ln, []byte(dependMarker)) {
				if p := strings.TrimSpace(string(ln[len(dependMarker):])); p != "" {
					deps = append(deps, p)
				}
			}
			if string(bytes.TrimSpace(ln)) == showSizeMarker {
				showSize = true
			}
			continue // any "//# " line is tool-only; keep it out of the upload
		}
		kept = append(kept, ln)
	}
	return deps, showSize, bytes.Join(kept, []byte("\n"))
}
