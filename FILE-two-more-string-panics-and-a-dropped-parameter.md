NEW -- three residues in `optimize-elide.go` / `optimize-labels.go` that [[T15]] passed over: two more unrecovered string panics, and a parameter `WalkStates` never uses

T15's `panic("break")` is settled (proved unreachable, retyped as
`breakSurvived`, invariant pinned by `TestNoBreakSurvivesTranslate`).  These
three are in the same code and are the same shapes, but each needs its own
answer and none of them belongs in that fix.

## 1.  `panic("There should be no switches")`, `optimize-labels.go` in `FixBreaks`

Same class as `panic("break")` exactly: a raw string, no recover anywhere in the
package, re-raised out of `Translate`'s `default:` arm as a crash.  It fires if a
`*Switch` is still in the tree when `FixBreaks` runs.

Argued unreachable on the same grounds -- `ExpandSwitchAndSlice` runs earlier in
`Translate` and replaces every `*Switch`, and a `Replace` that fails reports
E7016/E7035, which is fatal and bails before `FixBreaks`.  NOT measured, and not
given the treatment `breakSurvived` got.  Whoever takes it should reuse that
pattern: type the value, write the proof at the raise site, instrument once over
the suite and the corpus, and pin the invariant (no `*Switch` survives
`ExpandSwitchAndSlice`) as a Go test rather than trying to reach the arm.

## 2.  `panic("looping")`, `optimize.go`, both optimize loops

Raised when a fixpoint loop passes 50 iterations.  Unlike the two above this one
IS reachable -- it is the guard against a non-converging pass -- and it is the
worst of the three to meet, because it names neither the loop nor the script.
It should carry the loop number and the pass counts (`s.lexer.passes1` /
`passes2` are right there), and it should probably be a diagnostic rather than a
panic: a compiler that cannot reach a fixpoint has a bug, but the user can act on
"pass N did not converge on this script" and cannot act on `looping`.

## 3.  `WalkStates(fn func(Node))` ignores `fn`

`script/optimize-elide.go`:

    func (s *Script) WalkStates(fn func(Node)) {
        ...
        w := &walker{funcs: ..., states: ...}   // w.fn is never assigned

`sweep` reads `w.fn` and calls it when non-nil, so the hook exists and is wired
at the consumer end -- it is only the producer that was never connected.  All
three call sites pass `nil`, so nothing is broken today; what is there is a
parameter that reads as a working callback and is not one.

Either drop the parameter (three call sites, all `nil`) or assign it.  The second
is one line and would make `WalkStates` usable for the "which nodes did the sweep
reach" question that instrumenting it currently requires a patch for -- that
question came up twice while settling T15 alone.

---

Found 2026-08-06 by the batch-19 agent while settling T15, outside its scope.
