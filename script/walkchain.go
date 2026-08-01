package script

// The ancestor chain a Walk carries.
//
// Every generated Walk method extends the chain it was handed by one node and
// passes the result to its children:
//
//	cchain := chainAppend(chain, n)
//
// The protocol that makes this safe is worth stating once, because it is what
// lets the chain be a plain slice rather than a copy per node.  The chain is
// APPEND-ONLY.  A child's append either lands in spare capacity BEYOND the
// parent's length -- a slot the parent never reads -- or it reallocates, which
// leaves the parent's array untouched.  Either way `chain[0:len]` is fixed for
// the whole lifetime of the node that owns it, which is exactly the guarantee a
// node needs.  Siblings therefore share a backing array quite safely: the
// earlier sibling has finished before the later one writes over the slot.  The
// one thing a walkFn must not do is MUTATE the chain, and none does.
//
// Nothing above depends on the capacity, which is why pre-sizing is a pure
// allocation question -- see chainCap.

// chainCap is the capacity the chain starts at.
//
// Without it, `append` grows the chain from nothing, and because the slice is
// handed DOWN the tree rather than kept, the growth is paid again on every
// branch: a node at depth d whose inherited slice has len == cap allocates, and
// so does every one of its siblings.  With the doubling sequence 1, 2, 4, 8,
// ... that is an allocation for every node at depth 1, 2, 4, 8, 16 -- which on
// a real AST is most of the tree.  It showed up as 6.64s of a 302s profile
// inside (*Const).Walk alone, with growslice 4.8% overall, and it is paid by
// EVERY walk the compiler makes.
//
// One allocation of this size at the root replaces all of them.  A Node is an
// interface, so 64 of them is 1KB (1152 bytes once the allocator has rounded
// it), once per whole-tree walk.
//
// 64 was chosen by measuring.  Over 1,254 scripts (2026-08-01: /Users/prb/src.lsl
// plus sl_bench, LOCAL/explore and elsl-library) the deepest chain a compile
// reaches is distributed like this:
//
//	median  15      p90  35      p99  331      max  1074
//
// so 64 covers the overwhelming majority of scripts outright while staying an
// allocation nobody notices.  The tail is real but it is a THIN one: a depth of
// 1074 is a left-leaning expression spine, one node per level, so beyond 64 the
// doubling costs about five more allocations for that one branch of that one
// walk.  Sizing for the tail instead would put a 17KB allocation on every walk
// of every script to spare a handful of them.
//
// This is why the constant beat the alternative the maintainer offered -- a
// preliminary pass that measures each tree's depth and sizes the chain to fit.
// That pass is itself a whole-tree walk, so it would spend one of the very
// traversals this is trying to make cheaper; its answer would be stale as soon
// as a pass rewrote the tree; and on the numbers above it would only ever tell
// us "15" for half the corpus and "1074" for the one script where sizing to fit
// is the expensive answer.
//
// Exceeding it is not a correctness problem and barely a cost one: append does
// exactly what it always did, and only the nodes below depth 64 pay.
const chainCap = 64

// chainAppend extends the ancestor chain by one node, pre-sizing it at the root
// so that no node below has to grow it.
//
// The `cap(chain) < chainCap` test is true exactly once per walk -- at the root,
// where the chain is nil or a caller-supplied literal -- and false for every
// node under it.  Written as a capacity test rather than `chain == nil` because
// two callers start a walk from a one-element chain of their own
// (types_util.go), and those walks deserve the same treatment.
func chainAppend(chain []Node, n Node) []Node {
	if cap(chain) < chainCap {
		grown := make([]Node, len(chain), chainCap)
		copy(grown, chain)
		chain = grown
	}
	return append(chain, n)
}
