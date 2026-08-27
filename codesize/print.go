package codesize

import (
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
)

// PrintOptions controls how Report.Print renders.  The zero value prints every
// element in source order with a section subtotal for each.
type PrintOptions struct {
	// SortBySize orders each section largest first instead of by source
	// position, which is what a reader looking for where the space went wants.
	SortBySize bool
	// SummaryOnly drops the per-element lines and prints only the subtotals and
	// the total.
	SummaryOnly bool
}

// Print writes a human-readable rendering of r to w.
//
// The layout is one element per line, the byte figure right-aligned in a column
// wide enough for the largest number in the whole report, so the columns of all
// three sections line up and the eye can run down them.  Each section ends in a
// ruled subtotal, and the report in a ruled total.
func (r *Report) Print(w io.Writer, opts PrintOptions) error {
	width := r.columnWidth()
	rule := strings.Repeat("-", width)
	var b strings.Builder
	line := func(n int, label string) { fmt.Fprintf(&b, "  %*d  %s\n", width, n, label) }

	if r.Path != "" {
		fmt.Fprintf(&b, "%s\n", r.Path)
	}
	// The globals subtotal is labelled apart from the others because it is the
	// one section that does NOT feed the total below it: the per-element charge
	// it sums was superseded by the measured whole-declaration figure, which is
	// what "globals, measured" carries.  Two different numbers for the globals
	// is the honest report -- the itemization says where the space went, the
	// measured figure says what it costs -- but only if they are named apart.
	sections := []struct {
		title string
		label string
		items []Item
	}{
		{"Globals", "globals, by element", r.Globals},
		{"Functions", "functions", r.Functions},
		{"Events", "events", r.Events},
	}
	for _, s := range sections {
		if len(s.items) == 0 {
			continue
		}
		if opts.SummaryOnly {
			line(sumItems(s.items), s.label)
			continue
		}
		fmt.Fprintf(&b, "\n%s:\n", s.title)
		for _, it := range sortedItems(s.items, opts.SortBySize) {
			line(it.Bytes, it.Name)
		}
		fmt.Fprintf(&b, "  %s\n", rule)
		line(sumItems(s.items), s.label)
	}

	if !opts.SummaryOnly {
		b.WriteByte('\n')
	}
	line(r.Strings, "strings")
	fmt.Fprintf(&b, "  %s\n", rule)
	line(r.Total, "code, by element")
	line(r.GlobalsCode, "globals, measured")
	line(r.Overhead, "per-script overhead")
	fmt.Fprintf(&b, "  %s\n", rule)
	line(r.Code, "code")
	fmt.Fprintf(&b, "\n")
	line(r.Blocks*512, fmt.Sprintf("code in %d blocks of 512", r.Blocks))
	line(r.Heap, fmt.Sprintf("heap (%d base + %d globals)", r.Heap-r.GlobalHeap, r.GlobalHeap))
	fmt.Fprintf(&b, "  %s\n", rule)
	line(r.UsedMemory, "llGetUsedMemory")

	_, err := io.WriteString(w, b.String())
	return err
}

// sortedItems returns items largest first when asked, and items itself
// otherwise.  The copy is what keeps Print from reordering the caller's slice.
func sortedItems(items []Item, bySize bool) []Item {
	if !bySize {
		return items
	}
	out := make([]Item, len(items))
	copy(out, items)
	// Stable, so equal sizes stay in source order rather than in whatever
	// order a sort happens to leave them.
	sort.SliceStable(out, func(i, j int) bool { return out[i].Bytes > out[j].Bytes })
	return out
}

// columnWidth is the width of the widest figure the report will print, so that
// every section shares one column.  Total is the largest by construction, but
// it is not assumed: a caller may hand back a Report it edited.
func (r *Report) columnWidth() int {
	width := len(strconv.Itoa(r.UsedMemory))
	if n := len(strconv.Itoa(r.Total)); n > width {
		width = n
	}
	for _, items := range [][]Item{r.Globals, r.Functions, r.Events} {
		if n := len(strconv.Itoa(sumItems(items))); n > width {
			width = n
		}
		for _, it := range items {
			if n := len(strconv.Itoa(it.Bytes)); n > width {
				width = n
			}
		}
	}
	if n := len(strconv.Itoa(r.Strings)); n > width {
		width = n
	}
	return width
}
