# Optimizer Safety Guide

A practical guide for anyone — human or Claude — adding new optimizations,
extending existing passes, or modifying the lowering pipeline in
`script/optimize-*.go` and `script/types.go`.

The audit history that produced this guide:
**15 adversarial rounds, 41 correctness bugs found and fixed**, all of the
same handful of shapes.  This document exists so you do not have to
rediscover them.

## 0. A note on the oracles

Several entries below say a behaviour was "verified against `lslcomp`".
`lslcomp` is a local build of the LSL compiler and is the only local oracle
that answers "would Second Life accept this?" -- but it is built from an **old
snapshot**, and it is measurably wrong in places.  On integer-literal overflow
it truncates to the low 32 bits (reporting `4294967296` as `0`) where live
Second Life clamps to `-1`; that was confirmed in-world on 2026-07-27, and eLSL
had it right all along.

It is reliable enough to be worth reaching for first -- it is free, instant, and
has driven several of the fixes recorded here -- but treat a `lslcomp` result as
a **lead, not a verdict**:

- Most trustworthy on core type rules and parsing (which is what the
  "verified against `lslcomp`" claims below rest on).
- Least trustworthy on lexer-level numeric edge cases and on recently-added
  builtins, which an old snapshot may predate or model differently.
- **Never change eLSL to match `lslcomp` on a numeric or newly-added-builtin
  question without an in-world probe first.**

`autobench` measures the real thing in-world and is the tiebreaker.  See
`Documentation/CILCostModel.md` for the same caveat applied to the cost model.

## 1. The Two Dominant Bug Classes

Every correctness bug found in the audit fits one of these patterns.

### 1.1 Side-effect mishandling

The optimizer rewrites an expression in a way that changes how many
times — or in what order — its side-effecting subterms run.

Three sub-patterns:

- **Drop**: the optimization deletes a subterm.  Original ran it once,
  optimized runs it zero times.
- **Duplicate**: the optimization clones a subterm and uses both copies.
  Original ran it once, optimized runs it twice.
- **Reorder**: the optimization moves a subterm past another
  side-effecting statement.  Original ran them in order A, B; optimized
  runs them in order B, A.

Examples from the audit:

| Pattern   | Where it bit us                                            |
|-----------|------------------------------------------------------------|
| Drop      | `llGetListLength((list)bump() + bump())` folded to `2`     |
| Drop      | `$len([bump()])` folded to `1`                             |
| Drop      | `<fbump(), 0, 0, 1> == <0, 0, 0, 1>` folded to `0`         |
| Drop      | `[bump()] != [1, 2, 3]` folded to `-2`                     |
| Drop      | `#pragma elide-assignments` killed `int x = bump()`        |
| Duplicate | `s[bump():3] = "X"` expanded to two `bump()` calls         |
| Duplicate | `$inline twice(integer x) { return x+x; }` with side-effect arg |
| Duplicate | `arr[bump()].X = v` evaluated `bump()` twice               |
| Reorder   | `auto-inline` substituted arg at use site past body statements |
| Capture   | `auto-inline` substituted arg whose free var shadows a body local |

### 1.2 Type leaks

The optimizer changes the runtime type of a value in a context where
the type is observable.  In LSL, this matters most for **float vs
integer**, because `(string)1.0` is `"1.000000"` and `(string)1` is
`"1"`.  Same for list elements: `[1.0]` stringifies differently from
`[1]`.

Examples from the audit:

| Original                | Wrong rewrite        | What broke                    |
|-------------------------|----------------------|-------------------------------|
| `[2.0]`                 | `[2]`                | `llDumpList2String([2.0], ",")` |
| `(string)2.0`           | `(string)2`          | output `"2"` instead of `"2.000000"` |
| `_new_float(2.0)`       | `_new_float(2)`      | runtime type assertion fails  |
| `f(key)`/`string p`; `[p]` | inlined arg kept as `key` | `llListFindList` over a string list returns -1 (key != string) |

This class is structurally closed by `floatTypeObserved` in
`optimize-math.go`: walks up Binop/Prefix/Compound chains, returns
`true` (do not convert) for the type-observing wrappers and a
fail-safe `true` for any unrecognised wrapper type.  The auto-inline
argument-binding variant is closed by `inlineNeedsCast` (see sec 3,
"Inlining must preserve the implicit argument->parameter conversion").

## 2. The Two Reliability Maps You Must Internalize

### 2.1 When is `hasSideEffect` reliable?

`hasSideEffect` only returns accurate answers for `Call` nodes **after**
`CheckSources` has run.  `CheckSources` is what fills `Call.Source`
(`optimize-check.go`); before it, `Source` is `nil`, `hasSideEffect` returns
`true` without setting `found`, and the helper UNDERREPORTS -- the unsafe
direction, and the one this map exists for.

`CheckSideEfects` is a different pass and a different hazard.  It classifies a
user `*Function`'s `Source.SideEffect` from `SideEffectUnknown` to
`Has`/`NoSideEffect`; before it runs, a `Source` that exists but is still
`Unknown` makes `hasSideEffect` answer `true`, which OVERREPORTS and is
conservative.  So the "No" rows below are about `CheckSources`, not about this
one -- both were previously attributed to `CheckSideEfects`.

| Pass / function                          | Phase            | `hasSideEffect` reliable? |
|------------------------------------------|------------------|---------------------------|
| `ExpandAlias`, `ExpandPragmas`           | Translate        | No                        |
| `ExpandConst`, `ExpandRange`             | Translate        | No                        |
| `ExpandLen`, `ExpandStructs`             | Translate        | No                        |
| `ExpandSwitchAndSlice`, `Slice.Expand`   | Translate        | No                        |
| `ExpandLeftToRight`                      | Translate        | No                        |
| `inlineForced` (`optimize.go:257`)       | Translate, AFTER `CheckSources` | Conservative |
| Everything inside `Optimize()`'s main loop | Optimize       | **Yes**                   |
| `Optimize1`, `Rewrite`, `mathBinop`      | Optimize         | **Yes**                   |
| `FoldStructInit`, `FoldWriteChains`      | Optimize         | **Yes**                   |
| `Sweep` / `optimize-elide.go`            | Optimize         | **Yes**                   |
| `ElideUnusedAssignments`                 | Optimize         | **Yes**                   |

Source of truth: `optimize.go` — `Translate()` runs first (always, even
under `no-optimize`), then `Optimize()` is gated by the pragma.
`CheckSources()` is the last-but-few pass of `Translate`, which is what the
"No" rows above are bounded by.

The one Translate row that is not a "No" is the inline expansion, and the row
used to name a pass -- `Inline` -- that no longer exists: forced `$inline` is
`inlineForced` -> `inlinePass` -> `autoInlineOne`, and it runs five lines AFTER
`CheckSources`.  So every `Call.Source` is filled, an unresolved user call reads
`SideEffectUnknown`, and `hasSideEffect` answers yes for it -- conservative, not
underreporting.  It still does not call `hasSideEffect`, for a different reason
entirely; see `autoHasSideEffect` under "Inline argument side effects" below.

`CheckSideEfects()` is called from the FIRST optimize loop only, and not at the
top of it: eight passes run ahead of it in every iteration (`TailRecursion`,
`Optimize1`, `FlattenBlocks`, `JumpToReturn`, `ElideTailReturns`,
`ElideDeadLabels`, `Rewrite`, `CheckUndefined`), and the second loop does not
call it at all.  So "**Yes**" above means "after `CheckSources`, and
conservative rather than exact until the first `CheckSideEfects` of the
compile" -- which is the safe direction.  The first `WalkStates` runs before the
loop entirely.

`TailRecursion` is the FIRST pass of iteration 1, so it must not call
`hasSideEffect`, and today it does not -- section 18 is the pass wanting exactly
that and using a whitelist instead.  It used to run once ahead of the loop;
it now runs inside all three optimize fixpoints -- loop 1, loop 2 and
`resolveUsedRound` (`optimize-used.go`) -- because every one of them can CREATE
a tail position, by eliding a tail return, flattening a block, or (in the $used
round) deleting the guarded statement that followed the self-call.  A self-call
that was not in tail position the one time the pass ran was otherwise never
reconsidered, which showed up as a missed rewrite and a first compile whose
output was not idempotent (C49, S20).

It deliberately does NOT run at the post-`Simplify` `JumpToReturn` /
`ElideTailReturns` pair near the end of `Optimize()`, and that exclusion is
load-bearing rather than an oversight: `ElideDeadInits` has run by then, and it
opts out of a body by asking `hasJump()` first.  Introducing a backward jump
after it has dropped an init would invalidate the assumption it was allowed to
make.  The pass has to stay upstream of it.

`MergeVars` and `ReorderDecls` ask `hasJump()` too and used to be named here
alongside `ElideDeadInits`; since T20 they run BELOW that pair (see section
"MergeVars and ReorderDecls run last" below), so a jump introduced there would
be visible to them and they would decline the body rather than act on a stale
assumption.  `ElideDeadInits` alone is what keeps `TailRecursion` out.

If you write an optimization for a pre-`CheckSideEfects` pass, do **not**
call `hasSideEffect`.  Use a conservative whitelist instead:

```go
// structIndexNotTrivial — borrow this exact pattern.
func structIndexNotTrivial(e Expression) bool {
    switch t := e.(type) {
    case *IntConstant, *FloatConstant:
        return false
    case *LValue:
        return false
    case *CompoundExpression:
        return structIndexNotTrivial(t.Expr)
    }
    return true
}
```

Anything else — `Call`, `Binop`, `Prefix` on a non-LValue, anything you
have not enumerated — is rejected.  The user must hoist.

### 2.2 When is converting a `FloatConstant` to `IntConstant` safe?

Use `floatTypeObserved(parent)` from `optimize-math.go`.  It walks up
the AST looking for the first **type-observing** ancestor.  The list
of safe (non-observing) wrappers is small and explicit:

- `Binop` whose result type is not `LIST` **and neither of whose operands is
  `INTEGER`** -- an integer sibling makes narrowing change the OPERATION
  (int/int truncates, int arithmetic wraps at int32, comparisons become
  integer compares), so the code answers "observed" for it
- `Prefix` (unary +/-)
- `CompoundExpression` (parens)
- `Vector`, `Quaternion` — components auto-promote at runtime
- `AStatement`, `If`, `While`, `Do`, `For`, `Return` — boundary statements

A `VariableDecl` is on the list too, but conditionally: it is observing exactly
when the declared type is `float`, because a global float constant is inlined at
its uses and narrowing it there loses the float-ness at every list/string-cast
site that reads it.

Anything not on that list returns `true` (do not convert).  This is the
**fail-safe default**: if you add a new wrapper node type to the
grammar, the optimizer will conservatively skip the float-to-int
conversion for values inside it.  Better to miss an optimization than
silently corrupt a runtime value.

If you want to enable the conversion for a new wrapper type, add it to
the explicit allowlist with a comment explaining why.

**Independent of the wrapper: never narrow a negative zero.**  `floatTypeObserved`
lists `Vector`/`Quaternion` as safe because a component auto-promotes back to
float at runtime -- but a **negative zero** component is still observable
(`(string)<-0.0, 1, 2>` -> `"<-0.00000, 1.00000, 2.00000>"`; SL does not fold the
sign away), and int has no signed zero, so narrowing `-0.0` -> `IntConstant 0`
loses it.  The scalar `(string)(-0.0)` case was safe only because its parent is
the `(string)` cast, which `floatTypeObserved` already treats as observing; a
vector component's parent is the `*Vector`, which does not.  Guard: `mathFloat`
(optimize-math.go) refuses to narrow a `FloatConstant` whose value is a negative
zero, regardless of wrapper.  See E4 for the sibling `x + 0 -> x` fold, which
loses `-0.0` the same way and is now INTEGER-only.

## 3. The Side-Effect Checklist

Apply this checklist **every time** you write code that rewrites an
expression tree.  These are the questions every past bug failed to
answer correctly.

### Before calling `Replace(old, newExpr)`

(The signature is `Replace(t, n Node)` and the FIRST argument is the node being
REPLACED, not its parent -- `Replace` finds the parent itself.  `old` below is
that first argument.)

1. **Does `newExpr` reference every side-effectful subterm of `old`
   that was in the original?**  If you are extracting a single element
   from a list and the other elements have side effects, you have
   dropped them.  Guard with `hasSideEffect` (in optimize) or a
   conservative whitelist (in translate).

2. **Does `newExpr` reference any subterm more than once?**  If so, you
   have duplicated its side effects.  Either guard with
   `!hasSideEffect`, hoist into a temp, or reject with an error message
   asking the user to hoist manually.

3. **Does the order of side-effecting subterms in `newExpr` match the
   original?**  LSL parameter evaluation order is fixed; reorderings
   change observable trace.

### Before calling `node.Clone()`

`Clone()` is the most dangerous primitive in the optimizer.  Every
audit round that found a duplication bug found a `.Clone()` of a user
expression.  Before cloning ask:

1. **Is the thing I am cloning user input or a constant?**  Constants
   (`IntConstant`, `FloatConstant`, `StringConstant`, `Vector`/`Quaternion`
   of constants, `List` of constants) are pure — clone freely.  An LValue is
   pure -- a memory read -- **when `LValue.Expr` is nil**.  It is not otherwise:
   auto-inline OVERLAYS the caller's argument there (`e.Expr = sub`), `Walk`
   descends into it and `hasSideEffect` can legitimately answer yes for what
   looks like a bare variable read.  That is why `mathBinop`'s `x*2 -> x+x`
   tests `lv.Expr == nil` before cloning, and why the `*LValue` arm that dropped
   a bare statement without asking had to go (C76, section 16).

2. **Is it anything else?**  Anything that could contain a `Call`,
   assignment, or `++`/`--` must not be cloned without an SE guard.
   The audit shows that in practice this means: cloning any user
   expression that is not certified constant or LValue is a bug
   waiting to be filed.

The safe `Clone()` callers in the codebase today:

| File / line                          | What it clones      | Why safe                                |
|--------------------------------------|---------------------|-----------------------------------------|
| `optimize-fold.go` chain folders     | `currentVal`        | `constEval` guarantees constants only  |
| `optimize-math.go` `x*2 → x+x`       | LValue              | guarded on `lv.Expr == nil`, so a pure read |
| `optimize-autoinline.go` `autoInlineOne` `f.Body.Clone()` | function body | Definition, not user expression   |
| `optimize-rewrite.go` `expandListAppend` | LValue          | the append target, never an overlay    |
| `optimize-rewrite.go` `foldChainListOp` | list elements    | `hasSideEffect` guards on dropped elements + `replaceCallWithList` reorder guard |

If you are about to add a new `Clone()` call, write a one-line comment
naming the invariant that keeps it safe.

**Cloning a body duplicates its labels.**  A function body is safe to clone
for inlining (it is a definition, not a user expression), but the clone keeps
every label name verbatim.  Inlining a callee that contains a label -- a user
`@label`, a `$continue` label, or an end-label left by an *earlier* inline --
at two call sites in one event/function emits the same label twice, which
Second Life rejects (it compiles fine in the simulator, so a RESULT test will
*not* catch it; assert distinct labels with an OUTPUT test).  `autoRelabel` in
`optimize-autoinline.go` closes this for `auto-inline` by giving every label in
the clone a fresh name and rewriting the jumps and loop break/continue targets
that reference it.  Any new pass that clones a body and may place more than one
copy in the same scope must do the same.

Both `$inline` (forced) and `auto-inline` (cost-based) now run through the same
routine, `autoInlineOne`: `shouldInline` decides the disposition (`$inline`
always, `$no_inline` never, otherwise the cost formula), `inlineForced` drives
`$inline` from `Translate` (so it works under `--noopt`), and the `Optimize`
loop drives the cost-based case.  There is no second inliner to keep in sync.

### Before walking up to a parent and mutating

`optimize-inline.go` once contained `if len(f.Body.Statements) == 0`
where `block.Statements` was meant.  The fields look identical at a
glance but `block` had been cloned and mutated — `f.Body` had not.
**Whenever you clone-then-mutate, only consult the cloned-and-mutated
copy.**  If you find yourself reading from the original, double-check
why.

### Rebuilding a list chain as a literal reverses evaluation order

A list *chain* `(list)a + b + c` evaluates its elements **right-to-left**
(LSL `+` is right-to-left), but a list *literal* `[a, b, c]` evaluates them
**left-to-right**.  `foldChainListOp` rebuilds structural list calls
(`llList2List`, `llDeleteSubList`, `llListInsertList`, `llListReplaceList`)
from a source chain into a literal.  When the literal that results keeps two
or more side-effecting elements, the order of those side effects flips and the
fold miscompiles -- e.g. `llList2List((list)tA() + tB() + 99, 0, 1)` evaluated
`B, A` but the naive fold `[tA(), tB()]` evaluates `A, B`.

The guard is `replaceCallWithList`: it bails when the rebuilt list holds `>= 2`
side-effecting elements, and when the ONE side-effecting element it does allow
fails `listElemReorderSafe`.  Both halves are `rewriteListLiteral`'s, applied
here for the same reason -- see the mirror image below.

Do NOT read the safety of the one-element case as "the later pass turns the
literal back into a chain anyway, restoring the original order".  It used to say
that, and it stopped being true in 2026-08: `rewriteListLiteral` now also keeps
the literal on SIZE grounds (S19, next section), so a result that passes both
reorder guards may well be EMITTED as a literal, left to right.  What makes that
sound is the guards themselves and nothing else -- with at most one side effect
and `listElemReorderSafe` satisfied, neither order is observable.  A guard whose
justification is another pass's behaviour is a guard that a change to that pass
can silently invalidate; these two do not depend on it.

The separate per-case `hasSideEffect` guards on *dropped* elements remain
necessary -- they prevent losing a dropped element's effect entirely, which the
reorder guard does not cover.

The mirror image lives in `rewriteListLiteral`, which turns literals into
chains: reversing two or more side-effecting elements is observable, so it
keeps the literal at `>= 2`.  It must also keep the literal when *exactly one*
element has a side effect and that effect is a write a pure sibling reads:
`[g, g++]` becomes `(list)g + (g++)`, where the `++` runs first and the read
sees the new value.  `listElemReorderSafe` performs that dependency check.

### The chain is not always smaller, so the pass costs both (S19, 2026-08)

`RewriteListLiterals` is a SIZE transform, and until 2026-08-06 it consulted no
size model: it rewrote every eligible literal.  That is safe in the correctness
sense -- the two spellings denote the same list, and the order guards above
settle the only observable difference -- but it is not free, because the same
order difference that the guards reason about also moves where values are SPILLED.

A call is a preemption point: everything already on the evaluation stack is
written to migration-safe storage across it and read back, at about 40 heap bytes
per live value.  A list literal evaluates its elements left to right, so a call
in element *i* of an *n*-element literal is reached with *i* values live.  A `+`
chain evaluates operands right to left, so the SAME call is reached with the
*n-1-i* values that follow it live.  For a call near the front of a long list the
rewrite therefore trades a small number of spills for a large one -- measured in
live Second Life at 657 bytes on a 20-element list whose element 0 calls, and
about 1000 bytes on the corpus's 39-element `llParticleSystem` list whose element
6 calls.

So the pass now asks `ListChainDelta` (`cilcost.go`) which spelling is cheaper
and keeps the literal when the chain is not strictly smaller.  Three things make
that a trustworthy question to ask of a model that is only approximately right in
absolute terms:

- **It is a comparison of two spellings of ONE expression in ONE method.**  The
  elements' own evaluation cost is identical in both forms and cancels exactly,
  so `ListChainDelta` prices only structure and needs no `cilCostCtx`.  Every
  per-method term -- the 269-byte migration base, the per-local migration cost,
  the one-time per-method offset that is still unexplained -- is paid once by the
  enclosing method whichever spelling it holds, and cancels too.  What is left is
  the per-element overhead and the spill slope, which are the parts measured
  against live Second Life (`cilcost_spill_test.go`).
- **It is asked directly, not through a proxy.**  "Does any element contain a
  call" is the tempting guard and it is wrong in one direction: a call in the
  LAST element spills nothing in the chain form, so the rewrite still wins there.
- **A tie keeps the literal**, which is the source form.  The model is indifferent
  between `[x]` and `(list)x` for some types, and the standing rule when a rewrite
  cannot be shown to pay is to emit what the author wrote.

The comparison has to know one thing about its context: `tightenListChains`
(below) rewrites `X + ((list)e0 + e1)` into `(X + e0) + e1` when the literal is
appended to another list, so in that shape the two forms being compared are not
the ones this function would otherwise build.  `listAppendTarget` detects it and
`ListChainDelta` prices the tightened form, including the fact that a call in `X`
then spills at every link rather than only at the append.

KNOWN LIMIT, now measured and modelled everywhere EXCEPT here (C62, 2026-08-12):
the spill charge is per METHOD, not per site, and it is sized by the MAXIMUM over
the method's preemption points.  Sixteen copies of the same call-containing
literal in one function measure the same as one; a shallower second statement
beside a deeper one adds nothing; a deeper one raises the maximum.  The method
cost model does that now (`cilCostCtx.liveDepth` / `noteSpill`, charged once in
`cilCallableCost` -- see Documentation/CILCostModel.md).

`ListChainDelta` deliberately does NOT.  It compares two spellings of ONE
statement, and under a per-method maximum that difference is realised only when
the statement is the method's deepest preemption point; pricing it exactly would
require deciding all of a method's literals jointly, because each one's spelling
changes the maximum the others are measured against.  So this guard prices an
UPPER BOUND on what keeping the literal saves.  Two consequences, and neither
makes it unsafe:

- The guard can keep a literal whose spill advantage another statement in the
  same method already pays for.  That is a missed size win, not a loss -- the two
  spellings denote the same list, and a tie keeps the source form by policy.
- It cannot claim a saving that does not exist in the other direction: rewriting
  when the chain is cheaper at statement level can only lower that statement's
  live count, which can only lower the method's maximum or leave it alone.

The shapes measured bear that out: sixteen copies in one function measure
identical either way, because the per-statement structural difference and the
once-paid spill cancel, and the corpus averages 1.7 kept literals per affected
file.  A method holding many long call-bearing literals is where the bound is
loosest.

### Tightening the chain a list literal lowers to (S1, 2026-08)

`RewriteListLiterals` runs AFTER the optimize loops, so the `(list)a + b + ...`
chains it creates are the one shape the loops' two list cleanups never see:
`optimizeTypecast`'s `list_expr + (list)T -> list_expr + T` and `mathBinop`'s
`A + (B + C) -> (A + B) + C` left rotation.  A literal appended to another list
therefore shipped a cast that means nothing -- `notes + (list)name` -- and
compiling elslc's own output removed it, six bytes at a time (75 corpus files,
642 bytes).  `tightenListChains` re-applies both rules where the casts appear.

Why each is safe in this position:

- **The rotation** is evaluation-order neutral, not merely order-preserving:
  LSL evaluates binary operands right-to-left, so `A + (B + C)` evaluates
  `C, B, A` and `(A + B) + C` evaluates `C, B, A` as well.  It is also the
  shape `rewriteListLiteral` already commits to -- it builds the chain
  left-heavy from the head element -- so nothing here decides an order that
  pass had not already decided.  `rewriteListLiteral` refuses to build a chain
  at all when its elements could not be reordered (see the section above), so
  the reorder question is settled before this pass runs.
- **Dropping the cast** is a no-op on evaluation and depends only on the LEFT
  operand being a list: `list + T` and `list + (list)T` both append `T` as one
  element, but `string + (list)T` is not `string + T`, so the guard is on
  `Left.GetType() == LIST` rather than on the cast alone.

Neither rule may run before `RewriteListLiterals`: they consume the chain form,
and until that pass runs the literal is still a `*List`.

### A constant list has two spellings and both must be recognized (S1c)

`[a, b]` and `(list)a + b` are the same list, and the second is the spelling
elslc PRINTS.  Only the literal was recognized as a compile-time constant, so a
global initializer written the way elslc emits it was demoted to a runtime
assignment in `state_entry` while the identical literal source stayed a global.
`constListChain` recognizes the chain, and the reason it is allowed to is that
it requires EVERY element to be constant: a literal evaluates left-to-right and
a chain right-to-left, so the two spellings are interchangeable exactly when
there are no side effects to reorder.  A chain with one runtime element is not
the literal it resembles and still hoists.

### Splitting a list append into sequential appends exposes the partial list

`expandListAppend` rewrites `lst += [e1, e2, e3]` into `lst += e1; lst += e2;
lst += e3;` (the per-element form is smaller in Mono).  The original evaluates
the whole `[e1, e2, e3]` literal *against the pre-append `lst`* and only then
appends; the sequential form appends `e1 .. e(i-1)` before `ei` is evaluated.
So any element after the first that observes `lst` sees a longer list -- e.g.
`L += [llGetListLength(L), llGetListLength(L)]` yields `..., 1, 1` unsplit but
`..., 1, 2` split.  The guard bails when any element past the first names `lst`
directly, or -- when `lst` is a global -- contains a function call (which could
read the global `lst`).  The first element is always safe: it runs before any
append in both forms.  A list append's only effect on shared state is mutating
`lst` itself (LSL lists are values, not references), so no other read can be
disturbed.

### A list `==` / `!=` is not a 0/1 boolean

For lists these operators compare *lengths*, not contents, and do **not** return
a clean boolean: `L != []` evaluates to the list's element count (which is why
`llGetListLength(L)` is rewritten to `(L != [])`), and `L == M` reflects length
equality rather than 0/1.  Any peephole that assumes a comparison "always
returns 0 or 1" must therefore exclude list-typed operands.

`isBoolBinop` (`optimize-math.go`) feeds the `cmp == 1 -> cmp` / `1 == cmp ->
cmp` strip.  It returns `nil` for an `EQ`/`NEQ` whose either operand is `LIST`.
Without that guard, `llGetListLength(L) == 1` -- which the length rewrite turns
into `(L != []) == 1` -- would collapse to `(L != [])`, i.e. the list length,
making the test true for *any* non-empty list (and yielding the count, not 0/1,
in a value context).  Found in a user script's `changed()`/`CHANGED_LINK`
handler (`len(someList) == 1`).  RESULT regression:
`test-result-listlen-eq-one`.
(`< > <= >=` are not valid on lists, and `&& ||` genuinely yield 0/1, so only
`EQ`/`NEQ` need the type guard.)

### Inlining a substituted argument must not be captured by a body local

`autoInlineOne` renames labels (`autoRelabel`) and temp'd parameters to fresh
names, but callee **locals keep their original names** -- the pass relies on the
inlined body being a nested block.  A parameter whose argument has no side
effect and is not written is substituted *inline* at each use
(`e.Expr = wrapExpr(p)`).  If that argument references a caller variable whose
name matches a body local, the splice lands inside the local's scope and is
captured.

Guard: a parameter is also forced into a temp when its argument references a
name declared as a body local (`autoArgCaptured` over `autoBodyLocalNames`).
The temp's initializer is prepended above the body's locals, so it still binds
to the caller's variable.  Without it, a user script's
`showMenu(id, int(msg))` inlined into `link_message` (parameter `msg`) had
its dialog channel `(integer)msg` read the callee's `string msg` sort-hint local
-> `0` (the owner menu escaped only because its colliding local was dead-
eliminated).  RESULT regression: `test-result-autoinline-arg-capture`.

### No call on a call CYCLE may be inlined (C75, 2026-08)

The substitution above is an **overlay**, not a replacement: `e.Expr = sub`
leaves the node an `*LValue` whose `Source` still names the CALLEE's parameter,
merely printing as the argument.  Every spliced copy therefore carries LValues
tagged with a parameter that belongs to a function the copy is no longer inside.

That is harmless as long as a body is only ever absorbed by OTHER functions:
`f`'s parameter tags can only be met again by an inline of `f`, and no other
function's body contains them.  A call cycle breaks the "only other functions"
part.  Around `f -> g -> f`, `g`'s body absorbs a copy of `f`'s body, and then
`f`'s body absorbs a copy of `g`'s -- so `f`'s body now holds LValues tagged
with `f`'s OWN parameters whose overlay is an expression in `g`'s terms.  The
next inline of `f` matches them by symbol and overwrites the overlay,
**discarding the argument the earlier inline installed**: `g(n - 1)` inside the
copy became `g(n)`.

The consequence is a silent wrong answer, and in the two-statement form not even
that -- a mutually recursive pair summing 4+3+2+1 returned 14, and

```lsl
g(integer n) { total = total + n; f(n - 1); }
f(integer n) { if (n > 0) g(n); }
```

compiled to `total = total + 3; @ L; total = total + 3; jump L;`, which does not
terminate.  `TailRecursion` is not a participant: the pre-C49 compiler produces
the same wrong answer with no jumps in it at all.

Guard: `autoCallCycles` (optimize-autoinline.go) computes the strongly connected
components of the call graph with Tarjan's algorithm and reports every function
whose component has more than one member, or that calls itself.  `inlinePass`
refuses every call to such a function, and `willInline` reports `false` for it
so the cascade arithmetic does not credit copies that will never be made.  The
old test was `autoIsRecursive`, a direct self-call only; it survives solely to
choose the wording of the E4001 message, because "`g()` is recursive" names a
call the author cannot find in `g`.  Tarjan rather than back-edge detection
because a depth-first search alone does not find every member of an SCC: with
`a -> b`, `b -> a`, `a -> c`, `c -> b` all three are on a cycle, but a search
that finishes `b` before it reaches `c` sees only a cross edge out of `c`.

This is a REFUSAL, not a repair.  Inlining one step of a cycle is a partial
unroll and would be sound if the binding were, but the break-even formula prices
a call count that a cycle makes meaningless, and nothing bounds how many times a
body may absorb itself.  What would make the refusal wrong is inlining a call
that is NOT on a cycle -- so the boundary is pinned from both sides:
`test-inline-cycle` has a non-recursive chain of three that must still inline
completely, next to the 2-cycle, the 3-cycle and the value-returning pair that
must not.  Note the smallest case is pinned by OUTPUT and deliberately has no
RESULT: without the guard it compiles to an endless loop, and a regression must
fail rather than hang.

### Ask what an overlay stands for, not what its node says

Five questions about an inlined parameter's LValue have a wrong answer when the
overlay is ignored.

- **Which variable is it?**  `Source` is the callee's parameter in every copy, so
  `id(a) == id(b)` compared equal and folded to TRUE.  `sameVariable`,
  `autoParamIsFieldBase` and `autoArgFoldsToLiteral` go through
  `unwrapInlineExpr`.
- **Is it the base of a component access?**  The variable's parent is the
  parameter's LValue, not the `.`, so a pass that asks `lv.Parent()` puts a
  literal there and prints `<1,2,3>.x`, which LSL rejects.  `CheckVars` and the
  folds in `optimize-fold.go` ask `fieldAccessOf`, which climbs the overlay, and
  replace the whole access with the component.
- **What consumes the value?**  The same climb, `sameValueRoot`.  A string
  constant put in place of a key needs its `(key)` cast in a list or a condition,
  and `isListContext` and `isBoolContext` lost it under an overlay.  The constant
  can be under one too, so `replaceKeyAware` unwraps it.
  (`test-key-under-overlay`)
- **Is it a variable or a constant?**  `p.x` where `p` stands for a variable is
  a float32, so `floatSubstSafe` and `floatMag` ask `isVariableBase`.  A constant
  under an overlay is not `isConstant`, so `autoInlineOne` stores it in a temp
  without the overlay.
- **What does it read?**  Its argument, not a variable with the parameter's name.
  `autoBodyOutsideReads` skips the overlay and lets the walk reach the argument;
  counting the name made `autoHoistConflicts` refuse calls that read nothing.

An argument with a constant initializer is substituted at `p.x` without a temp,
which relies on all of this: a pass that replaces a variable with a value and
tests `lv.Parent()` would make it invalid.  So would one that calls `Replace`
while parent pointers are stale, which is why `FoldWriteChains` and
`CSEPureCalls` start with `reparentIfNeeded`: `FoldStructInit`, which runs before
them, moves expressions.  (`test-inline-overlay`)

### Whether a name in an inlined body is the body's own is asked of its `Source`

An argument that names a variable the callee also declares is stored in a temp
above the callee's locals: `f(x)` becomes `{ integer t = x; integer x = ...; }`.
The first `x` is the caller's.  `autoBodyObservable`, `autoBodyOutsideReads` and
`autoBodyOutsideWrites` used to match names, so they missed it, and
`f(x) + (x = 99)` was hoisted ahead of the store that SL runs first.  They ask
`autoBodyLocals`, which holds each declaration's `Source`.  `$inline` was wrong
under `--noopt` too, so comparing the two outputs cannot find this.
(`test-inline-shadowed-arg`)

### The parameter remap rewrites the callee's body, never the caller's arguments (C111)

The same overlay tags meet a second inline of the same callee WITHOUT a cycle
when one call is an argument of another: `h(P, h(Q, R, 0), nx())`.  The inner
call is substituted first, leaving `a * 10 + b` whose `a` and `b` are LValues
tagged with `h`'s parameters.  The outer call then needs temps (a later
argument has a side effect), and the temp initializers ARE the argument
expressions -- `integer __v_00002_b = <a * 10 + b>;` -- prepended to the outer
body.  The remap walk that rebinds `h`'s parameters to this call's temps ran
over the whole body, temps included, so it matched the inner copy's tags too
and emitted `integer __v_00002_b = __v_00001_a * 10 + __v_00002_b;`: the inner
call reading the outer call's temps, and `b` initialised from itself, which SL
refuses with and without `--noopt`.

Guard: `autoInlineOne` walks only `body.Statements[len(decls):]`, the callee's
own statements, when it remaps parameters.  An argument is the caller's
expression, already bound in the caller's terms; nothing the callee's
parameter list means can apply inside it.  What would break it: prepending the
temps somewhere other than the front, or building a temp whose initializer is
not exactly the argument.  Regressions: the three `C-F3` cases in
`test-inline-arg-effects` ($inline, auto-inline, and a body reading a global).

### Each inlined copy owns its locals (C107)

`Clone` copies a `*VariableDecl`'s and an `*LValue`'s `Source` pointer
verbatim, so every inlined copy of a callee used to share ONE `Source` per local
with every other copy and with the callee itself.  Every pass that tracks
variables keys on the `Source` (or its `Uid`), so the copies aliased: `-P
merge-vars` merged the second copy's `t` into a `__ZZ` slot and renamed every
LValue bound to that `Source` -- the first copy's uses included -- while the
first copy's declaration kept its name: `__ZZ0 = t; integer t = __ZZ0 + 7;
++__ZZ0;`, 4 for 11.  Read/write counts were the sum over all copies, too, which
blocked copy propagation inside each one.

Guard: `freshenInlineLocals` (optimize-inline-locals.go), called on the clone
in `autoInlineOne`, registers each cloned local under a new `Source` in a fresh
scope minted under the original one (the scope exists only to give the new
`Source` a distinct `Uid`; no node's `yy.scope` points at it, so a lookup by
name from inside the copy finds what it found before), and rebinds the clone's
LValues to it.  Parameters are not freshened: they are rebound to temps or
substituted by the remap.  What would break it: a pass that clones a body
holding local declarations some other way -- the same aliasing returns unless
it freshens too (stamped stencils already do, see `stampStencil`).
Regression: the `E-F3` case in `test-merge-vars-inline`; the copy propagation
it unblocked shows in `test-result-autoinline-duplabel`.

### Inline argument side effects, snapshots, and hoist order (2026-06 review fixes)

Three related `autoInlineOne` invariants, all violated by the original code and
fixed together (fabel review 2026-06-09/10):

1. **A side-effecting argument means more than a Call.**  `autoHasSideEffect`
   (the needsTemp test) originally detected only `*Call` nodes, so `twice(G++)`
   substituted `G++` at both parameter uses and incremented twice.  It now also
   reports assignment Binops, Postfix, and INC/DEC Prefix.  It stays syntactic
   on purpose, but not for the reason the code used to give.  `inlineForced` is
   `optimize.go:257`, inside `Translate`, and the single `CheckSideEfects` call
   (`optimize.go:520`, `Optimize`'s first loop) is indeed still ahead of it --
   yet `CheckSources` ran five lines earlier, so every `Call.Source` is filled
   and an unresolved user call reads `SideEffectUnknown`, on which
   `hasSideEffect` answers YES.  Running early is the CONSERVATIVE direction.
   What rules `hasSideEffect` out here is what it answers: observable EFFECTS,
   not re-evaluation.  It says no for any callee marked `NoSideEffect` -- every
   pure builtin, and every user function once `CheckSideEfects` has run -- and
   substituting `llGetUnixTime()` at two parameter uses calls it twice where a
   real call evaluates the argument once.  Measured on an instrumented build:
   for that argument `hasSideEffect` is false and `autoHasSideEffect` is true.

2. **Substitution must preserve the pass-by-value snapshot.**  A real call
   binds the parameter to the argument's value BEFORE the body runs; inline
   substitution re-evaluates the argument at each use.  When the body writes a
   variable the argument reads -- directly, or (for an argument reading a
   global) via any user-function call -- the substituted reads see the body's
   writes: `f(G)` with `f(integer p) { G = 99; return p + p; }` returned 198
   instead of 2.  Guard: `autoArgStaleAfterBody` over `autoBodyWriteNames`
   forces a temp.  Builtin calls are exempt from the global-write assumption:
   a builtin can never write a script global (its effects live outside script
   memory).

3. **The general (result-variable) strategy hoists the body above the whole
   statement -- which reorders it past subexpressions that evaluate FIRST.**
   LSL evaluates binop operands right-to-left and call arguments
   left-to-right, so in `f2(1) + m()` the `m()` call runs before `f2`.
   Hoisting f2's multi-return body above the statement produced trace "fm"
   instead of "mf".  Guard: `autoConflictsBeforeCall` (which models exactly
   those evaluation-order rules and is conservative for unmodeled parents)
   bails the general strategy -- but only when `autoBodyObservable` says the
   inlined body (including prepended argument temps) has effects visible
   outside it: a side-effecting call, a global write, or a state change.  An
   unobservable body commutes with anything and may always be hoisted; this
   keeps pure helpers (the common case) inlining exactly as before.  A
   cost-based candidate that bails here usually succeeds on a later loop
   iteration, after the earlier-evaluated call has itself been inlined; a
   forced `$inline` surfaces the documented "could not be inlined" error and
   the user hoists the conflicting operand manually.

RESULT regressions: `test-result-autoinline-probes` (cost-based path; the
dual run exposes all three).  `test-result-inline-probes` covers the forced
`$inline` path -- note its expectations are HAND-DERIVED from call semantics,
because $inline expands in Translate, which runs in both harness modes, so
the dual run alone cannot judge it (its third case is an ERROR test for the
hoist refusal).

### A void call in a `for` clause (C9, 2026-08)

A `for` loop's init and post clauses are the only positions in LSL where an
expression is evaluated and its value discarded, which makes them the only
positions besides a statement of its own where a call to a *void* function is
legal.  `autoInlineOne` treated "parent is not an `*AStatement`" as "used as an
expression" and refused, so `for (bump(); g < 3; bump())` -- valid LSL that SL
compiles -- was rejected, and told to call it as its own statement when the init
slot already IS the statement.  `autoForClauseSlot` now names the clause and
`autoInlineVoidForClause` does the work.  What makes each shape safe:

- **One expression statement: substitute in place.**  Same argument as the
  single-return case for a value-returning callee -- the expression is evaluated
  exactly where the call was, so it is sound in the post clause too, which runs
  every iteration.  It has to be a real expression: `*VariableDecl` satisfies
  `Expression` and `integer t = 1` cannot go in a clause, so `autoStmtAsExpr`
  enumerates the node types rather than asserting the interface.
- **Statements: hoist in front of the whole `for`, INIT ONLY.**  The init clause
  runs exactly once and before everything else in the loop, so statements placed
  ahead of the `for` statement run when the clause would have.  The post clause
  runs once per iteration and has no such position -- hoisting there would run
  the body once, before the loop -- so it stays refused, with the end of the loop
  body named as the place that does run every iteration.
- **The clause's own ordering.**  The hoist still moves the body ahead of
  anything to the call's left in a comma clause, so it is gated on the same
  `autoBodyObservable`/`autoConflictsBeforeCall` pair as the general strategy.
  Two arms were added there for precision rather than pessimism: `*ExprList`
  (a clause's comma list evaluates left-to-right, exactly like a list literal, so
  only elements to the left have run) and `*For` (a call in `Expr1` is a
  statement boundary -- nothing in the loop runs before the init clause -- while
  `Expr2`/`Expr3` keep the conservative answer).  Without the `*ExprList` arm the
  common `for (bump(); ...)` was refused for conflicting with siblings it does
  not have: its clause is still a one-element `ExprList` at `inlineForced` time,
  because `optimize-const`'s unwrap runs later, in `Optimize`.
- **Removing the call.**  An emptied clause becomes an empty `*ExprList`, which
  is what the parser builds for a clause the author omitted -- not a nil
  `Expression`, which `For.variableStatus` and the printer would dereference.

Regressions: `test-inline-void-for-clause` (OUTPUT, ERROR and dual-run RESULT
cases, each mutation-checked), alongside `test-inline-for-slots` for the
value-returning half of the same two clauses.

### 2026-06 review fixes: moved code vs. unseen writes and SL numeric edges

The remaining fabel-review fixes (Bugs 1, 2, 4, 5, 6, 7, 9, 13-16; fixed
2026-06-10).  Each is a one-line invariant worth internalizing:

- **Chain->literal folds need the same reorder predicate as literal->chain.**
  `replaceCallWithList` assumed a 1-side-effect literal would be re-emitted
  as a chain (restoring R2L order) by RewriteListLiterals -- but that pass
  KEEPS the literal exactly when `listElemReorderSafe` fails, which is
  exactly when the flip is observable.  Both directions now apply the same
  predicate.  (`test-result-chainfold-one-se-reorder`)

- **A written global is stateful across calls.**  FoldGlobalWriteChains
  treated one function body as a linear write chain, but the function can be
  called twice -- the second call must see the first call's value.  Only
  READ-ONLY globals fold.  (`test-result-fold-probes` case a)

- **A "read statement" can also write the variable.**  tryFoldChain's
  AStatement read path substituted the computed constant into `y = x + (x++)`
  and elided the decl, emitting `y = 3 + (3++)`.  Every read path now bails
  via `foldStmtWritesUID` when the statement also writes the uid.
  (`test-result-fold-readwrite`)

- **Syntactic write scans cannot see writes inside a callee.**  Scanning for
  assignment/inc-dec nodes misses `wr() { G = 99; }`.  Any pass that moves an
  expression past a statement must treat a side-effecting USER call (or a
  call with unresolved Source) as a write to every global the expression
  reads -- `stmtHasGlobalWritingCall` (optimize-fold.go), used by
  tryFoldNonConstList and ElideDeadInits/isTransportable.  Builtins are
  exempt: they can never write a script global.  (`test-result-fold-probes`
  case b, `test-result-elidedead-dep-call`)

- **`x/c -> x*(1/c)` is exact only for power-of-two c.**  Any other
  reciprocal rounds, and the product can differ from the quotient by 1 ulp
  (float32 5/3 vs 5*(1/3.0)).  The rewrite requires math.Frexp frac ==
  +/-0.5 and a float32-exact reciprocal.  (`test-result-recip-div-ulp`)
  That is the rule for a FLOAT x.  A VECTOR x is different, because SL itself
  divides a vector by multiplying it by the float32 reciprocal (A-F3, below),
  so for a vector the rewrite would be exact for any c whose float32
  reciprocal is finite; the power-of-two restriction is kept for both anyway,
  which costs size and never correctness.

- **`vector / scalar` is `v * (1/f)` with a float32 reciprocal, in the fold and
  in elslsim.**  Measured in SL 2026-12-13 (A-F3, C96): `<49,0,0> / 7.0` has an
  x of 7.0000005, not 7.0 -- 1/7 rounds to float32 0.14285715 and 49 times that
  rounds up -- and `<3, 1e-30, 1e30> / 7.346840e-40` is `<Infinity, Infinity,
  Infinity>`, because the reciprocal of the denormal overflows float32 before
  1e-30 multiplies it (a double reciprocal would leave the middle component at
  1.36e9).  `Vector.Binop` folds `/` as `foldComponent(c, '*', r)` with
  `r = lslmath.VectorDivisor(float32(f))`, and elslsim's `vectorOp` computes
  the same.  A zero divisor is a Math Error in SL (D65): the fold declines it,
  mathBinop refuses a constant zero divisor at compile time (E9101), and
  elslsim raises the Math Error at run time (`TestVectorDivideByZero`).  Whether
  a NaN divisor also faults is not measured; elslsim does not fault on it.

- **A slot-reuse boundary is the last REFERENCE, not the last read.**
  MergeVars phase 2 reused a parameter's slot after its last read; a later
  WRITE to the parameter (kept by CheckVars because of the earlier reads)
  clobbered the merged local.  Boundary is now any non-VIgnored status.
  (`test-result-mergevars-param-write`)

- **`LValue.variableStatus` must follow the inline-expansion overlay.**  When
  auto-inline substitutes a callee parameter with the caller's argument it may
  overlay the reference on the LValue (`LValue.Expr`, which `String()` emits and
  `Walk` descends into) rather than replacing the node.  `variableStatus`
  reported status from the stale `Source` and ignored `Expr`, hiding an argument
  threaded through an inlined parameter from liveness analysis; MergeVars phase 2
  then saw a still-live parameter as dead and reused its slot for a local,
  clobbering it.  Any hand-written liveness that inspects an LValue must consult
  `Expr` first, mirroring `Walk`.  (`test-merge-vars-inline-param`)

- **Separated initializers run in original declaration order.**  ReorderDecls
  emitted them in separation (frequency) order, letting `a = b + 1` run
  before `b = c + 1`.  In valid LSL an initializer only references earlier
  declarations, so original order satisfies every dependency.
  (`test-result-reorder-sep-dep`)

- **A single-index slice assignment aliases its index node.**  Slice.Expand's
  list branches put the SAME `s.Start` node in both llListReplaceList index
  slots, so `L[bump()] = 9` ran bump() twice.  Translate-phase (hasSideEffect
  unreliable), so the guard is the syntactic `structIndexNotTrivial` hoist
  error the string path already used.  (`test-slice-list-index-se`)

- **Constant folds of builtins must match in-world SL, not a plausible
  formula.**  Ground-truthed via automate (sl_bench/verify-foldsem.lsl):
  llModPow does not reduce by a negative modulus (fold bails on exp<0 and
  mod<=0); llChar(0) is "" (not a 1-char NUL); llInsertString clamps ANY
  negative position to 0 (no end-relative indexing); llOrd indexes negatives
  from the end.  elslsim shared some of the wrong formulas, so the dual run
  was blind here -- regressions are OUTPUT pins (`test-foldconst-sl-edges`),
  and fixing elslsim is companion work.

  llDeleteSubString counts a forward range in 32 bits, as end - start + 1
  from the start AFTER a negative start is clamped to 0, and a range whose
  count overflows deletes nothing: `llDeleteSubString("abc", 0, 0x7FFFFFFF)`
  is "abc", while `(0x80000000, -1)` counts 3 and is "".  The fold clamped the
  END to n-1 before it counted, so it never saw the overflow and folded the
  first to "".  It now checks the count before clamping the end, which is the
  only order that sees the one overflowing range (clamped start 0, end
  0x7FFFFFFF).  The llGetSubString fold cannot overflow: it folds only indices
  inside the string.  Probed in-world 2026-12-19; pinned by
  `test-fold-string-bounds` and conformance `edge.lsl` (del_ovf0 and others).

  llChar(0) is no longer folded at all: it is REFUSED (C14, checkCharZero,
  run from Translate).  The fold was right about the value -- SL returns "",
  re-verified in world 2026-07-30 -- but a right answer nobody asked for is
  not the point.  The author asked for a NUL, an LSL string cannot hold one,
  and the fold left no trace of that in the source, the emitted text or the
  run.  Note what this is NOT: it is not the $char(9)/$char(13) no-fold guard
  (`stringLiteralSafe`), which defers them to a runtime llChar.  For $char(9)
  that guard is correctness: a tab in a literal IS four spaces to SL's
  compiler, so the fold would emit the WRONG BYTES.  For $char(13) it is
  policy since C56 -- SL keeps a raw 0x0D in a literal and elslc's lexer now
  reads one back, so the fold WOULD round-trip, and the guard stays only
  because writing an invisible byte into generated source that the author did
  not write buys a few bytes and costs everyone who reads the file.  NUL has no correct runtime form
  to defer to either, so the answer is a diagnostic and not a wider guard.
  The refusal is a front-end check on purpose: a zero the optimizer alone can
  see (an inlined argument) still folds, because a diagnostic that only fires
  with `-O` is the C13 shape.  (`test-charzero`)

  The llChar fold spells the code point with Go's `string(rune(n))`, which
  agrees with SL on surrogates and out-of-range values -- both sides give
  U+FFFD -- but not on U+FFFE and U+FFFF, which SL also rewrites to U+FFFD and
  Go passes through.  Folding those two emitted a character the running script
  would never have produced, so they are special-cased to match.  Measured in
  world 2026-08-12; it is exactly those two code points, and widening this to
  the Unicode non-character range would be wrong -- U+FDD0, U+FDEF, U+1FFFE,
  U+1FFFF and U+10FFFE all come back unchanged.  This is the same lesson as the
  entry above, one function further along: the borrowed formula was right for
  most of its domain, and a fold has to be right for all of it.
  (`test-char-nonchar`)

- **llBase64ToString is deliberately NOT folded, and should stay that way.**
  It is not the inverse of llStringToBase64.  SL scrubs the decoded string of
  the C0 controls XML cannot carry (tab and LF excepted, U+007F and the C1
  controls unaffected) -- and the scrub loop stops one character short, so the
  LAST character is never scrubbed: `llBase64ToString("AQ==")` is "\x01" while
  `llBase64ToString("AQID")` is "??\x03".  Invalid UTF-8 becomes '?' too, by a
  rule that differs from llUnescapeURL's for the same bytes.  A fold would have
  to reproduce all of that, off-by-one included, and any drift is a miscompile;
  the payload it could fold is also mostly unfoldable anyway, since
  `stringLiteralSafe` refuses the tab and CR such a decode readily produces.
  Measured in world 2026-08-12 (632 fuzz vectors, model fitted on half and
  blind-predicted on the other half); the simulator implements it in
  `simulator/lsl/string.go`, which is where the rules are written down.

- **A string literal can hold a raw CR, and every re-emission must pass it
  through (C56, 2026-08-09).**  Measured in world: SL's compiler keeps a raw
  0x0D inside a literal ("a<CR>b" is three characters, base64 YQ1i) and keeps
  both bytes of a CRLF there.  elslc used to fold every CR to a newline before
  the lexer ran, which was a silent miscompile; it now keeps the byte, so
  `StringConstant.Val` may contain one.  What that costs the optimizer is one
  invariant: the ONLY spelling of a CR that round-trips is the raw byte -- LSL's
  `\r` decodes to the letter `r` -- so `encodeLSLString` writes it raw, and any
  new code that re-escapes a literal must do the same.  The reachable path is
  the llGetSubString fold, the one encodeLSLString call site with no
  `stringLiteralSafe` guard: a substring of a CR-bearing literal is a CR-bearing
  value handed straight to the encoder.  Guarded by
  `TestCRInLiteralFoldsThroughEncodeLSLString` and the rest of `crlf_test.go`;
  the test-case format cannot carry the byte (DecodeTest splits on `\n`), which
  is why the pins are Go tests.

- **$len of a string literal counts decoded code points.**  ExpandLen used
  `len(c.Val)` -- the ENCODED byte length -- while the non-constant lowering
  is llStringLength (rune count of the decoded string).  Fold via
  `utf8.RuneCountInString(decodeLSLString(...))`.  Translate-phase, dual-run
  blind: OUTPUT pins (`test-len-runes`).

### A `@label` is a join point: write-chain const-prop must not cross it (E8, 2026-06-10)

`FoldWriteChains`/`tryFoldChain`, `tryFoldNonConstList`, and the write-once
constant propagation in `CheckVars` (optimize-vars.go) all track a local
variable's value across the statements following its declaration.  None of
them had any handling of `*Label`, so a value tracked before a label survived
across it -- even though a `jump` can reach that label having bypassed the
declaration or a tracked write entirely.  Two live-confirmed cases
(`sl_bench/verify-edge-06-mergevars.lsl`, `verify-edge-30-deadstore.lsl`):

```
if (one()) jump skip;
integer x = 5;
@skip;
llOwnerSay((string)x);   // live SL: 0 (x's decl was skipped -> type default)
                         // buggy opt folded this to 5

integer x = 5;
if (one()) jump skip;
x = 7;
@skip;
llOwnerSay((string)x);   // live SL: 5 (the x = 7 was skipped)
                         // buggy opt folded this to 7
```

A label is a join point with unknown predecessors, so any value tracked
before it must be treated as unknown afterward.  Fix: `isLabelStmt`
(optimize-fold.go) recognizes a `*Label` (directly or wrapped in
`*AStatement`, both forms occur); `tryFoldChain` and `tryFoldNonConstList`
bail outright if a label appears before the read site is found, and
`declBlockHasLabelAfter` (optimize-vars.go) blocks the write-once constant
propagation when a label follows the declaration in the same block.  Once
labels kill tracked values, a `jump` itself needs no special handling.
`FoldGlobalWriteChains`/`tryFoldGlobal` is unaffected: it only folds
READ-ONLY globals, so `currentVal` is always the compile-time initializer
regardless of control flow.  `$switch` lowering is also unaffected -- case
arms sit inside `If` blocks, which already reset write-chain tracking.
(`test-result-fold-label-join`)

### Round-2 numeric/Unicode edge cases (E1-E10 except E8, 2026-06-10)

A follow-up adversarial pass (`Documentation/fabel-review/Report2.md`) found
nine more constant-fold correctness bugs, all confirmed against live SL.
Regression tests: `test-edge-review2` (OUTPUT and RESULT cases) plus
`types_util_test.go` (direct unit tests for the non-finite-float helpers).

**E1 -- non-finite float folds emit invalid LSL source.** `mkFloat`/
`mkFloat32` folds (llSqrt, llPow, llAtan2, llFabs, trig/log, and the
parse-time float `Binop` constant fold) could produce a `FloatConstant`
holding NaN or +/-Infinity.  LSL had no source token for these at the time
(`NaN.0` and `+Inf.0` are not valid LSL and fail to compile in SL) -- this was a
**compile-break**, invisible to the RESULT dual-run because the simulator
executes the AST and never re-parses the emitted text.  Fix: a float64
result is non-finite *as an LSL float* if `float64(float32(result))` is NaN
or +/-Inf -- this also catches a finite float64 that overflows float32 (e.g.
`3.0e38 + 3.0e38 == 6.0e38`).  `nonFiniteAsFloat32` (types_util.go) is the
shared guard; `replaceFloatFold`/`replaceFloat32Fold` (optimize-foldutil.go)
wrap `Replace` for foldConstCall sites and bail (leave the call in source
form) on a non-finite result; `FloatConstant.Binop`'s `tof` closure
(types.go) returns `nil` (an untyped nil `Expression`, not a nil
`*FloatConstant` boxed in the interface -- that would be non-nil and crash
later) so `doBinop` falls back to the unfolded `Binop`.

The premise has since changed, and ONE caller has been re-decided on evidence
(S21, 2026-08-11).  An INFINITY does have a source spelling now:
`FloatConstant.String` prints `+Infinity` as the literal `1e3000` in every
position, and `-Infinity` as `-1e3000` in a global initializer (where a cast is
a syntax error) or `((float)-1e3000)` in a body (T26, C46, C71).  Only NaN
still has no spelling outside a `(float)"nan"` cast.

`foldFloatBoundary` (optimize-floatwide.go) therefore bails on NaN alone.  It
folds at a float32 STORE, and the two things that had to be re-checked before
it could were checked:

* **The wide-float model (D46).**  The fold is `f32Store(evalFloatWide(tree))`,
  which is the store SL performs, applied where SL performs it.  An infinity is
  a value that store PRODUCES -- `1e30 * 1e30` is finite as a double (1e60) and
  becomes `+Infinity` only on the way into the slot -- so materializing it is
  not reaching past the boundary, it is stopping at it.  The literal is a round
  trip in both compilers: `1e3000` overflows a float64 as well as a float32, so
  elslc's own lexer reads its output back as the same infinity, and SL's
  compiler saturates it to the same infinity.
* **`llList2CSV`'s formatting.**  Neither `llList2CSV` nor
  `llDumpList2String` is constant-folded by elslc at all, so the fold changes
  the VALUE they receive and never the spelling they choose.  Measured
  anyway, because that is the check the entry asked for: the same source
  compiled with and without the fold prints the same bytes on the live grid,
  through `(string)` (`Infinity`), `llList2CSV` (`inf`) and
  `llDumpList2String` (`Infinity`), at both signs, from a variable, a list
  element, a vector and rotation component, a return value and a global
  initializer -- and through the downstream folds an infinite constant then
  reaches: `(integer)` (`-2147483648`), `llRound`, the comparisons, and
  `llFabs`/`llPow`/`llSqrt`, which still decline.

NaN keeps the bail at that caller too, and it is reachable from ordinary
source: `Infinity - Infinity` is a constant float tree and is not a division,
so `evalFloatWide` returns the NaN as a value rather than as a math fault.  The
sign is why this is not merely tidy -- in world `llList2CSV([1e3000 + -1e3000])`
prints `-nan`, showing the sign bit of the NaN the runtime computed, which no
choice of literal could reproduce.

Every OTHER caller still bails on both, and none may be widened by analogy.
`FloatConstant.Binop` materializes into a LIVE expression, where SL has not
narrowed and no literal denotes the double on the stack.  `replaceFloatFold`
folds a BUILTIN, and what a builtin answers for an infinite argument is a
measurement about that builtin: `llPow(1.0, Infinity)` is `NaN` in SL where C's
`pow()` is `1.0` (D28/D29, re-measured 2026-08-11), so a fold by Go's
`math.Pow` would ship it wrong.

**E2 -- `(string)` of +/-Inf prints `+Inf`/`-Inf`; SL prints
`Infinity`/`-Infinity`.** `floatToLSLString`'s `lex == nil` fallback path
used Go's `strconv` spelling.  After E1's bail this is unreachable from any
fold, but `nonFiniteLSLString` (types_util.go) and `lex.float2str` (lex.go,
including the `full-float` pragma path) were both fixed so no future caller
can reintroduce the mismatch.  `(string)NaN` is "NaN" in both Go and Mono
(no change needed there).

**E3 -- `a == a -> 1` / `a != a -> 0` breaks the float NaN test.** The
self-compare fold (mathBinop EQ/NEQ, optimize-math.go) fired for any LValue
compared with itself, including FLOAT/VECTOR/QUATERNION.  IEEE NaN compares
unequal to itself, and `if (x != x)` is the standard LSL NaN check -- folding
it to `0` deletes the check.  Fix: `selfCompareSafe(t)` restricts the fold to
INTEGER, STRING, KEY, and LIST, where no NaN-like value exists.  (`v.x ==
v.y` was probed and is unaffected -- field LValues with *different* names
never match the same-name check.)

"Compared with itself" means the same VARIABLE, decided by `Source` Uid
(`sameVariable`), not by name: a global and a local or parameter can share a
name, and `a == a` or `a = a` between two such variables is not an identity.
An LValue with no `Source` matches nothing (G6.9.1, G6.9.2).

**E4 -- `x + 0 -> x` / `0 + x -> x` fires for FLOAT and loses -0.0.**
`-0.0 + 0` normalizes to `+0.0` under IEEE 754; dropping the `+ 0` keeps
`-0.0`.  SL observably distinguishes the two: `llAtan2(0.0, -0.0)` is `pi`
but `llAtan2(0.0, +0.0)` is `0`, and `(string)(-0.0)` is `"-0.000000"`.  Fix:
the rule now requires `t.GetType() == INTEGER` (where `x + 0 == x` always,
no sign-of-zero concept).  `x - 0 -> x` is unaffected and stays for all
types: `(-0.0) - 0` is still `-0.0`.  LIST was already excluded (`list + 0`
appends the element `0`).

**E5 -- `0 / x -> 0` deletes SL's divide-by-zero Math Error.** When `x` is
non-constant, its zero-ness can't be proven at compile time; `0 / 0` is a
runtime Math Error that kills the script in SL.  Folding `0 / x` to `0`
unconditionally removes that crash for the `x == 0` case.  Fix: the rule was
**deleted outright** (not narrowed) -- a constant nonzero divisor is already
handled by the ordinary both-operands-constant fold at the TOP of `mathBinop`,
which runs before any of the per-operator rules.  One fallout fix was needed
once this path became reachable with both operands constant-zero (e.g. `integer y = 0; integer q = 0 / y;`
after write-chain const-prop substitutes `y -> 0`):
  - `IntConstant.Binop` for `/` and `%` previously did unguarded
    `i.Val / t.Int().Val`, which **panics** in Go on division by the
    constant zero `0`.  It now returns `nil` (unfolded) when the divisor is
    `0`, for both operators, so the both-constant fold declines instead of
    crashing the compiler.

  The optimizer must never *emit* code that it can prove will crash at
  runtime -- so a divisor that the optimizer can see is the constant `0`
  (whether written literally as `expr / 0`, or arrived at via const-prop as
  in the `0 / y` example above) is a **hard compile error**
  (`t.yy.Errorf(E9101, "divide by 0")` for a float/vector divisor and
  `t.yy.Errorf(E9102, ...)` for an integer one -- `Errorf` takes the diagnostic
  code first), exactly as it was for the literal case before E5.  This is the
  same `err-divide1`/`err-divide2` error path in
  `test-divide`.  The distinction E5 actually fixes is: when the divisor is
  *not* a compile-time constant (e.g. a parameter `y` whose value isn't
  known), the `0 / x -> 0` fold no longer fires at all -- the division is
  left in source form, preserving SL's runtime Math Error if `x` happens to
  be `0`.

**E6 -- llModPow fold uses signed math; SL is unsigned u32.** SL's
`llModPow(base, exponent, modulus)` treats **all three** arguments as
`uint32`, including a negative `base` (`llModPow(-2, 2, 5)` is `1` in SL,
not the `4` the old signed `big.Int` fold produced).  Fix
(optimize-rewrite.go): compute with `uint32(base)`, `uint32(exponent)`,
`uint32(modulus)` via `big.Int.Exp`.  `modulus == 0` still bails (unprobed
edge).  Negative-modulus and negative-exponent SL semantics remain
unverified beyond what's noted in code comments, so those still bail too.

**E7 -- llListInsertList chain fold: negative position off by one.** The
known-structure `llListInsertList((list)e0+e1+..., src, pos)` fold
(optimize-rewrite.go) normalized a negative `pos` via `getIndex(...,
len(elems)+1)`, the same `limit+index` convention used by the *slice*
folds. For an insert, that maps `pos == -1` to `len(elems)` (append),
but in SL `pos == -1` means "insert before the last element" --
`llListInsertList([1,2,3], [9], -1)` is `[1,2,9,3]`, not `[1,2,3,9]`. Fix:
a negative `pos` is normalized as `pos += len(elems)` directly (not
`len+1`), then the result must satisfy `0 <= pos <= len(elems)` -- the
upper bound stays inclusive of `len(elems)` so a non-negative `pos ==
len(elems)` still means append.

**E9 -- float->int folds (llFloor/llCeil/llRound, `(integer)` cast) are
host-arch-dependent.** Go's out-of-range float->int conversion is
implementation-defined: on arm64 it saturates to `2147483647` for an
out-of-range positive float and to `0` for NaN; SL's Mono VM (x86
`cvttss2si`) always yields `-2147483648` (`INT_MIN`) for NaN or any
out-of-range value, in *both* directions. The old folds used Go's native
`int32(f)` truncation directly, so they were both wrong vs SL and
non-deterministic across elslc build hosts. Fix: `slFloatToInt(f)`
(types_util.go) is the single shared helper -- `f` is NaN or outside
`[-2147483648, 2147483648)` -> `-2147483648`, else `int32(f)` (truncation
toward zero, which IS host-independent for in-range values). Used by
llFloor/llCeil/llRound (optimize-rewrite.go) and `constTypecast`'s
`(integer)FloatConstant` case (types_util.go). `mathFloat`
(optimize-math.go) was already safe via its own round-trip check and is
unchanged.

**E10 -- llToUpper/llToLower folds use Go's Unicode tables; Mono's
invariant-culture casing differs for several code points** (`i` with dot
above U+0130/U+0131, micro sign U+00B5, Cherokee U+AB70 range, sharp S
U+1E9E, and the `ǅ`/`ǆ` digraphs) -- Mono leaves these unchanged where Go's
`strings.ToUpper`/`ToLower` would map them. Matching Mono's table exactly is
not practical. Fix: `isASCII(s)` (optimize-rewrite.go) gates both folds --
`llToUpper`/`llToLower` of a constant string are folded only when every byte
of the string is `<= 0x7f`; a non-ASCII constant is left as a runtime call so
its casing matches SL exactly (elslsim companion gap L2, separate repo).

### Inlining must preserve the implicit argument->parameter conversion

A function call performs an implicit conversion when an argument's type differs
from the parameter's: LSL allows `int->float` and `key<->string` at an
assignment/binding (the `'='` rows of `allowedOps`).  When `auto-inline`
substitutes a non-temp'd argument directly at a parameter use
(`e.Expr = wrapExpr(p)`), it was emitting the argument with its **own** type,
dropping that conversion.  Mostly invisible (a `string` and the `key` it came
from print and concatenate identically), but **list element types are
preserved**, and `llListFindList` (and `==`/`!=` on list elements) treat a
`key` and a same-text `string` as distinct.  So `f(string id)` called with a
`key` and inlined, where `id` feeds `llListFindList(stringList, [id])`, searched
the list with a `key` element and never matched -- confirmed in SL:
`orig=0 buggy=-1 fixed=0`.

Guard: `inlineNeedsCast(from, to)` (optimize-autoinline.go) reports the three
differing implicit conversions (`int->float`, `string->key`, `key->string`);
when it fires the substituted argument is wrapped `(to)arg`.  The cast is itself
wrapped in a `CompoundExpression` so it is parenthesized in any enclosing
context -- an unparenthesized nested cast like `(list)(string)id` is rejected by
LSL, but `(list)((string)id)` is fine.  The temp path needs no change: its
`VariableDecl{Type: paramType, Value: arg}` already carries the conversion.
Found reviewing a user script (a function with a `string` parameter called
with a key; there it was masked by an outer `(string)id` guard and
`llList2String` reads, but it is a latent miscompile in general).  OUTPUT regression:
`test-inline-arg-cast` (all three conversion directions).

### Inlining a value-returning `$inline` must preserve the return-type coercion

The exact sibling of the argument case above, on the way out.  A `$inline`
function's declared return type can differ from its return **expression**'s type
by the same implicit conversions (`int->float`, `key<->string`).  A real call
performs that conversion when the value is used; the general inlining strategy
gets it for free from the typed `__result` temp, but the simple-case
substitution spliced the return expression **bare**.  So

```
$inline float half() { return 1; }
llOwnerSay((string)(half() / 2));
```

inlined to `1 / 2` (integer division, `"0"`) instead of `1.0 / 2` (`"0.500000"`)
-- a silent miscompile, confirmed against the non-inline and auto-inline
baselines, which both give `0.5`.  Guard: wrap the substituted return expression
in `(f.Return)expr` when `inlineNeedsCast(expr.GetType(), f.Return)` fires (same
helper as the argument path).  Fold note: for the `key<->string` direction the
inserted `(key)"literal"` is not currently folded, so an `$inline key` helper
compared to `NULL_KEY` ships an unfolded branch -- correct, larger; the safe fix
is a comparison-only unwrap that keeps the key type tag in list contexts.

### Constant folding must not fold a type-invalid operation (fold-before-check)

`BasicChecks` rejects an invalid operator/operand-type combination by consulting
`allowedOps`, but a constant-folding method that runs **before** BasicChecks can
compute a result for that same invalid combination and replace the node with a
literal -- so the type error never surfaces, and eLSL silently accepts an
operation real SL rejects.  `Vector.Binop` and `Quaternion.Binop` did this for a
constant `<...> * n` / `<...> + n`: `rotation * scalar` and `vector +/- scalar`
are not valid LSL (verified against `lslcomp`), yet a constant folded to a
component-wise result before the check.  For non-constant operands the same
combinations were correctly rejected, so the bug was constant-only and easy to
miss.  Guard: both `Binop` folders consult `allowedOps[{op, thisType, operandType}]`
and decline (`return nil`, leaving the node for BasicChecks) when the combination
is not a valid LSL operation.  General rule: **a fold that can run before
BasicChecks must not fold a combination `allowedOps` would reject** -- fold only
what SL would also accept.  (The valid folds -- `vector * / scalar`,
`vector +/- vector`, `rotation +/- * / rotation` -- are unaffected.)  Regressions
in `test-result-types`.

### The cost model must honour the elided-store (nil-`Left`) convention

`elideAssignments` (optimize-vars.go) marks a dead, write-only store by setting
the assignment `Binop`'s `Left` to `nil` -- the surviving `Right` is still
evaluated for its side effects.  `Binop.Skip`/`String`/`GetType`/
`variableStatus` all special-case `Left == nil` (emit/type just the surviving
side).  The CIL cost model (`cilcost.go`) was the one place that did not: when
such a store sat in the body of an auto-inline candidate, `shouldAutoInline` ->
`CILFunctionCost` walked it and `binopCost`'s op-assign case called
`arithOpCost(b.Left, b.Right)` with `b.Left == nil`, panicking in
`isCallTypedOperand` (nil-pointer deref).  `binopCost` now mirrors the
convention up front (`Left==nil && Right==nil -> 0`; one side nil -> the other
side's cost), and `isCallTypedOperand` is nil-safe as defence in depth.
Trigger: a write-only variable mutated by `+=`/`=` inside an inline candidate
(e.g. `store(integer k){ dead += k; ... }` with `dead` never read).  Found
while reviewing a user script; regression: `test-inline-deadstore-cost`.
Lesson: any new traversal that reads `Binop.Left`/`Right` must handle the
nil-operand (elided-store) shape, exactly as the display/type methods do.

### String-literal storage is a per-SCRIPT cost and must stay out of the per-function model (C61)

A string literal's characters are not in the method body.  The body holds a
5-byte `ldstr` token; the characters live once per assembly in the PE
user-string heap, and **identical literals intern to one blob** (measured:
`LOCAL/autobench-survey` share-literal series, re-confirmed live in S17).  So the
storage cost is per DISTINCT literal per SCRIPT, and `CILScriptCost` charges it
there (`cilStringHeap`, reported as `ScriptCILCost.UserStrings`); `exprCost` and
`CILFunctionCost` keep charging only the `ldstr`.

The natural-looking alternative -- charge `2*len+2` in `exprCost`, where the
literal is -- is a correctness bug in the cost model, not just an inaccuracy.
`shouldAutoInline` duplicates a callee body at *n* call sites and compares
`N*(C-I)` against `D`; every literal in that body is duplicated too, and then
interns straight back down to one blob, so the duplication costs nothing.  A
per-occurrence term would price *n* copies of one literal as *n* times its
storage and turn `shouldAutoInline` against exactly the string-heavy wrappers
that inline best.  The same reasoning bans it from `InlineCodeSize`.

Invariant to preserve: **nothing in `CILCost` (the per-function struct) may
depend on the LENGTH of a string literal**, only on the number of `ldstr`s.
Regression: `TestCILFunctionCostIgnoresLiteralLength` compares a 4-character
against a 32-character literal in the same function shape.

The inverse is an optimizer fact worth remembering: two occurrences of one
literal cost what one costs, so a pass that rewrites a shared literal into two
different ones -- or that declines to unify two equal ones -- is trading 2 bytes
per character.

String-concatenation folding is that pass, and it is gated on it (S25).
`mathBinop` asks `concatFoldGrows` before it replaces a STRING `+` -- the
both-constant fold, the `constEval` partial fold and the `(x + "a") + "b"`
merge -- and declines when the script would grow.  The price is the heap
delta over a census of the literals the script emits
(`stringLiteralCensus`, the same elements `CILScriptCost` charges; a test
keeps the two equal) plus the code delta from `exprCost`.  A literal the fold
removes saves its bytes only when no other emitted code uses it; the joined
literal costs only when the script does not already hold it.  Every
concatenation joining the same two literals is priced with it, since the
fold will be offered at each in turn, so identical copies fold or stay
together.

Why declining is safe: the declined form is the expression the author wrote
(or that propagation produced), evaluated at run time -- the same value by
definition, and literal-safe because each operand already is a literal.  What
would make it unsafe: gating a fold that something requires to reach a
literal.  A global initializer is one (LSL admits only a literal there), so
the gate answers "fold" outside a function or event body.  A `$const` that
must reduce to a value is evaluated by `constEval`/`globalEval` directly, which
the gate does not touch; only the optimizer's REPLACEMENT of a body expression
is gated.
Write-chain folding (`FoldWriteChains`) and builtin-call folding can create new
literals too and are not gated: they also remove a variable, stores or a call,
and they are not concatenation folds.

### A charge that names an emitted variable must be predicted asymmetrically (C81)

`autoCallerAccounting`'s per-site `__result` charge pays for a REAL LSL local --
the `integer _v_3;` `autoInlineOne` declares in the destination's own scope --
and `autoInlineOne` has two strategies, only one of which declares it.  Charging
it on the simple substitution path (a body that is exactly one `return expr;`,
with no argument temp to prepend) was charging for a variable that is never
emitted; `siteSimple` now predicts the strategy so the charge follows it.

Keep this charge distinct from the C60 CIL return temp, which is a different
object with a different fate: the temp was measured at ZERO for a call to a user
function on 2026-08-13, and two C81 credits built on it were reverted.  This one
survives that measurement untouched, because a `_v_N` is a variable in the
emitted LSL that anyone can read, not a slot inferred from a heap model.

That is a real coupling: the accounting has to re-test guards that live in
`autoInlineOne`, and they can drift apart.  The rule that makes drift safe is
that the prediction is **asymmetric, in the direction of the general strategy**.
`siteSimple` tests ALL of `autoInlineOne`'s `needsTemp` conditions -- including
the float-narrowing and field-base ones that `siteSlots` still leaves uncharged
-- and returns false on anything it cannot decide (an arity mismatch, a body it
does not recognise).  Wrongly answering "general" only keeps the old, more
conservative charge and can cost a marginal inline; wrongly answering "simple"
drops a slot that really exists and can turn a keep into an inline the model
does not support.  **A new `needsTemp` condition in `autoInlineOne`, or a new
way for the simple path to be refused, must be mirrored into `siteSimple`; a
new reason to take the simple path need not be.**

Note also that a `siteSimple` site charges nothing at all, not merely one slot
less: a one-statement `return' body declares no locals either, so `localSlots`
is already zero and `shouldAutoInline`'s `C <= I && slotCharge == 0`
always-inline shortcut becomes reachable for such wrappers.  This is not a
correctness hazard -- inlining is behaviour-preserving on either answer -- but it
means an error in `siteSimple` moves more than its own 37 bytes.

### Substituting a return expression into a for clause is per-element, not per-slot

`autoSubstituteExpr` handles the simple inline strategy: the callee body is a
single `return expr`, so the call is replaced by `expr` in place.  That is sound
wherever the substituted expression is evaluated exactly where the call stood --
which is why it may be used in a loop-evaluated position (a while/do/for
condition, a for post) that the general result-variable strategy must refuse.

A for-loop's init and post clauses are `*ExprList` out of the parser.
`optimize-const.go` unwraps the single-element case, so `for (f(); ...; ...)`
arrives with the `*For` as the call's parent -- but anything with a comma keeps
the `*ExprList`, and that type was missing from the switch.  The call then fell
to the top-level `default` and returned false, so `for (...; ...; f(), i++)`
kept the call while `for (...; ...; f())` inlined, and a FORCED `$inline` in the
two-expression form was rejected outright (the general strategy will not touch a
loop-evaluated slot, so there was no fallback).

A for clause is the only place an `*ExprList` survives to the optimizer.  The
other `expressionlist` productions copy their elements into their own node and
drop the list; the one exception, `StencilInstantiation.Args`, is a globals-only
node that `ExpandStencils` removes unconditionally -- the `*StencilInstantiation`
case appends only the stamped result, never the node itself, on every path
including the error ones -- and that runs before any inline pass.

The fix enumerates `*ExprList` and substitutes at the matching element index,
for the same reason as `*List`: the elements are comma-delimited and each is
evaluated where it stands, so the expression lands exactly where the call was.
**Substitute at the element, never at the clause.**  Writing to a fixed index --
or to the `*For` slot -- moves work between clauses: pinning the write to index
0 of `i++, bump()` drops the `i++`, and the loop never terminates.  That is
caught at COMPILE time, by `Script.Optimize`'s fixpoint guard (`E7044`, from
`loopDidNotConverge` in optimize.go -- it was a bare `panic("looping")` until
2026-08) rather than by anything in the simulator: non-convergence shows up
while rewriting the tree, before a run.

Regressions: `test-inline-for-slots`.  The OUTPUT cases discriminate the arm;
the RESULT cases pin init-runs-once against post-runs-every-iteration.  Note
that a test whose call sits FIRST in its clause cannot catch a fixed-index
write, because the correct index is 0 there too -- so one case deliberately puts
the call second (`i++, bump()`).

Related: a refusal in one of these slots must name the slot it found.
`autoLoopExprSlot` returns the name and `autoInLoopCond` is defined in terms of
it, so the guard and the diagnostic cannot disagree -- the for POST used to be
reported as "a loop condition", sending the reader to the wrong clause.

### The $no_fold barrier is enforced by absence, so it must be checked

`$no_fold(E)` must not be folded, propagated, or treated as constant.  No folding
code refers to it and none needs to: every constant evaluator in the package --
`isConstant`, `isTrue`, `isFalse`, `constEval`, `globalEval`, `keyOrStringConst` --
is a type switch whose `default` refuses an unrecognized node.  A `*NoFold` is
therefore non-constant everywhere for free.

**Two guards cover it, and they answer different questions.**  Adding
`case *NoFold:` to one of those six switches -- the natural thing to do while
"tidying up" a wrapper type -- would destroy the barrier, and every test relying on
it would revert to being a constant-fold test.  That is BYPASS.  A pass that unwraps
the node, or replaces its parent with something rebuilt from the child, is REMOVAL.
Neither guard sees both:

- `nofold_test.go` pins the six evaluators directly, so BYPASS is caught.  Each of
  the six has been verified by mutation -- adding the case to `isConstant`, `isTrue`,
  `isFalse`, `constEval`, `globalEval` or `keyOrStringConst` fails the suite -- so
  treat those tests as the specification of the barrier rather than as incidental
  coverage.  Note that a bypassed barrier leaves every node in place, so
  `CheckNoFold` stays quiet on it, correctly.
- `CheckNoFold` (`optimize-nofold.go`) catches REMOVAL: it records each barrier's
  CHILD before `Translate` and, after `Optimize`, reports any child still reachable
  with no wrapper above it.  The census is taken before `Translate` because forced
  inlining runs there and runs even under `--noopt`.  Duplication needs no special
  case -- inlining a body containing a `$no_fold` gives each copy its own wrapper.

  **It must compare child identity, not counts.**  A count-based version shipped and
  made valid programs fail to compile: dead-code elimination legitimately deletes a
  `$no_fold` along with the statement holding it, so `list l = $no_fold([1]);` with
  `l` unused dropped the count to zero and was reported as an internal error.  The
  distinction is that a bypass leaves the guarded expression in the tree while a
  deletion removes it too.  Regression: `TestCheckNoFoldAllowsDeadCodeRemoval`.

Two further invariants:

**Erasure must preserve grouping.**  `String()` drops the wrapper, so
`$no_fold(a + b) * 2` would become `a + b * 2` if it emitted the child bare.  It
uses `wrapExpr` as the oracle for whether parentheses are needed -- the same
discipline as the `*Vector` component case above -- rather than duplicating the
rules.  Regression: `test-no-fold` has OUTPUT and RESULT cases that both
discriminate, with opaque operands so the sum cannot fold away and hide the
question.

**Transparency and opacity are different properties.**  Side-effect status passes
through (`hasSideEffect` walks generically and the generated `Walk` descends into
`Expr`); constant-ness does not.  Treating a `NoFold` as side-effecting would
suppress unrelated optimizations and make every test using it measure the wrong
thing; treating it as pure would let a pass move or duplicate a call inside it.

Scope note: the barrier seals the boundary, not the interior, and the documented
idiom is what makes that sufficient.  Callers wrap the LEAVES --
`$no_fold(2) + $no_fold(3)`, never `$no_fold(2 + 3)` -- and a Binop with a
non-constant operand cannot fold, so the whole expression survives.  Sealing the
interior as well would require an ancestry check at every fold site, which is
precisely the discipline-based approach this document's history argues against, to
buy something the idiom already provides.

### A `${ }$` block is out of reach, and its pins say what it does

`${ ... }$` asks for the opposite of `$no_fold`'s scope note: the INTERIOR is
sealed, every statement of it.  An ancestry check at every fold, propagation,
inlining and elision site is the discipline-based approach the previous section
rejects, so the barrier is absence again, one level up.  `SealBlocks`
(optimize-sealed.go), first thing in `Optimize`, replaces each sealed block with
a `*Sealed` node that holds the block in an UNEXPORTED field.  The generated
`Walk`, `Replace` and everything built on them skip unexported fields, so no pass
-- including one not yet written -- can see a node of the block, let alone change
one.  `UnsealBlocks` puts the block back after the last transform and before the
re-parse guard, `ShrinkNames` (which must rename inside too) and the state
checks.

**What makes it valid: the passes outside see the block's effects.**  A pass that
could not see a read would delete the store before it; one that could not see a
write would propagate a stale value past it; one that could not see a call would
delete the callee.  So `*Sealed` carries PINS, ordinary statements every pass
already understands, computed from the body when it is sealed:

- `v = $no_fold(v);` for every variable declared outside the block that the block
  names, read or written.  The read keeps stores before the block and keeps `v`
  declared; the write makes `v` non-constant and its value afterwards unknown.
  The `$no_fold` is load-bearing: `Rewrite` collapses a bare `v = v` to `v`.
  `Sealed.variableStatus` answers VReferenced for these, so `variableStatus`
  summaries see a read before any write.
- a call with zero arguments of each user function the block calls, so the
  sweep reaches it and side-effect inference counts it;
- `state S;` for each state the block changes to.

and `hasSideEffect` reports a `*Sealed` as an effect unconditionally, so the
block is never deleted while it can run and nothing is moved across it.  That
is the stated semantics -- the block may read and write anything it references
-- and it is deliberately coarse: a global read inside a `${ }$` is not a
constant anywhere.

**What would make it invalid.**  (1) A pass that rewrites a pin: substituting
into one, dropping it as a dead store, renaming its variable, inlining or caching
its call, or dropping an argument from it.  The passes that act on call sites or
stores skip pins (`isPin`: auto-inline, `CSEPureCalls`, `UnusedParams`,
`ElideUnusedAssignments`), and `CheckSealed` reports any rewrite as E7047 --
from `CheckYY`, so at the coarse check points by default and after the guilty
pass under `-P verify-tree`.  It compares a pin's meaning, not its spelling:
`Rewrite` respells the zero `0.0` argument of a call pin, harmlessly.  (2) A pass
that copies a `*Sealed`: the copy's body is not renamed for its new home.
`shouldInline` refuses a callee holding one, and `CheckSealed` reports a body
restored twice.  (3) A pass that renames variables outside: `MergeVars` declines
a body holding a `${ }$` block, since the references inside are out of its
reach.  (4) Control crossing the boundary: a pass that rewrites a jump would
rewrite the half it can see, so a jump out of the block is refused (E4080), and
`hasJump` looks inside a `*Sealed` so the passes that decline a body with a jump
still do.  Regressions: `sealed_test.go` (out of reach, pin damage, copy,
matches `--noopt`, `--pp` round trip) and `test_cases/test-sealed-block`.

### Eliding a jump is safe only at its true fall-through successor

`Optimize1` drops a `jump X` when its fall-through successor is `@X` -- removing
the jump then lets control fall exactly where the jump went.  The successor is
**not** simply the next sibling statement: a jump can be buried as the last
statement of nested blocks or `if` arms.  `fallThrough` (optimize-labels.go)
finds it by walking outward through the parent chain -- past the end of enclosing
blocks, and out of an `if`'s then-/else-branch to the statement after the whole
`if`.

Two boundaries are correctness-critical and `fallThrough` returns `nil` (do not
elide) at both:

- **Loop bodies.**  Falling off the end of a `for`/`while`/`do` body loops back
  to the test; it does *not* reach a label after the loop.  Eliding a loop-body
  jump-to-after-the-loop would turn a break into an infinite loop.
- **Function/event bodies.**  Falling off the end returns; there is no sibling
  label to reach.

Also note the sibling `if` branch is never a then-arm's successor (control skips
the else when the then falls through), so a then-arm `jump X` must not be elided
just because the else arm, or any later-but-not-immediate statement, is `@X`.
OUTPUT regressions: `test-jump-elide` (cascade + deep-block elision plus the
loop-keep and statement-between-keep negatives) and `test-jump`.

### Converting a jump to a return is safe only for a tail label in void context

`JumpToReturn` (optimize-labels.go) rewrites `jump L` to `return;` when `@L`
sits at the **tail** of the enclosing body -- nothing executable runs between the
label and the body's end, so reaching `L` is the same as returning.  `Optimize1`
deliberately *keeps* such a jump (its fall-through boundary returns `nil` at a
body, see above); this pass is what handles it.  `atBodyTail` reuses the
`fallThrough` walk but succeeds only on reaching a `*Function`/`*Event` -- it
returns `false` for a loop ancestor (control loops back, not returns) and for any
executable statement after the label (reaching it would run that code, not
return).

Two restrictions are correctness-critical:

- **Void context only.**  The pass runs only on events (always void) and
  functions with no return type (`Function.Return == 0`).  In a value-returning
  function a bare `return;` is a type error, and falling off the end yields a
  default value rather than an explicit return, so the substitution would be
  unsound.
- **Tail position.**  If any executable statement follows `@L`, jumping to `L`
  runs that statement; returning skips it.  `atBodyTail` rejects this case.

The transformation is iterative-safe: once a tail jump is converted and its
label reaped, a label that previously had code after it (that label) may itself
become a tail and convert on a later loop iteration.  OUTPUT/RESULT regressions:
`test-jump-return` (void-function and event positives, a RESULT behaviour check,
plus non-tail-label and loop-label negatives).

### One node, one parent: lowering must never put a node in two slots

A `Node` carries a single `.parent`, so a node stored into two AST slots has two
parents and only one of them is recorded.  Whichever pass rewrites, replaces or
reparents it through one use silently changes the other, and the damage surfaces
far from the cause.  One instance was found and fixed by hand; the rest of the
class came from two habits:

- **Per-parse literal singletons.**  `yyLex` used to hold one `*IntConstant` 1,
  one 0, one 65536, one `""`, and every lowering that needed such a literal
  stored THAT node -- so two `for()` loops, or two `$range` expansions, shared
  one node.  They are now constructors (`x.True()`, `x.One()`, `x.ZeroInt()`,
  `x.End64K()`, `x.EmptyStr()`), one fresh node per call.
- **Desugarings that mention the lvalue twice.**  `a &= b` lowers to
  `a = a & b`, and the two `a`s were one node.  Same for `|=`, `^=`, `<<=`,
  `>>=`.  The read side is now `$1.Clone().(Expression)`.
- **Lowerings that mention their operand twice.**  A slice write lowers to a
  call that names the sliced variable again -- `L[i] = v` becomes
  `L = llListReplaceList(L, [v], i, i)`, three re-used nodes in one statement --
  and the struct write (`s.F = v`), the string replace, the one-index read
  (`llGetSubString(s, i, i)`) and the struct-field zero (`<0,0,0>` built from
  one `*FloatConstant`) all had the same shape.  Each such slot now gets its own
  node: `dupForSlot` (types_util.go) for the plain case, `dupSliceStop` for a
  slice bound, and the generated `Clone()` in `cloneExpr` for a `$const` value
  substituted at a use site.  This is not a size question -- the emitted TEXT is
  identical, byte for byte across the whole `src.lsl` corpus -- and it is not the
  double-EVALUATION question either: whether a duplicated index may run twice is
  settled earlier, by `HoistSliceAssignIndices` and the E2017/E2020/E4021
  refusals.

`Script.SharedNodes()` reports every node reachable through two slots.  **It is
wired into the test harness** (`checkShared` in grammar_test.go), so every case
in `test_cases` is checked, on both legs of a RESULT test -- a lowering's sharing
can be optimized out of the `-O` tree and still be there under `no-optimize`,
which is a tree elslc emits.  There is no skip list: every report that reaches
the harness is a defect.  `TestSharedNodes` additionally runs the detector over
sources that exercise one lowering twice in one body, which is the shape that
produces the second parent.

**One sharing is deliberate and must stay.**  A one-index slice (`a[1]`) puts
the same node in `Slice.Start` and `Slice.Stop`: `Start == Stop` is how the tree
says "one index, not a range", and the slice type rules, the
`llListReplaceList` lowering, `optimize-expand.go` and
`optimize-expand-struct.go` all test that pointer identity.  Cloning it makes
`a[1]` read as `a[1:1]`, which is rejected outright.  Replacing it needs an
explicit `Slice.Single` flag and a sweep of those tests -- not a clone.
`SharedNodes` exempts exactly it, and exempts it by COUNT rather than by marking
the node: one extra reference for the node a one-index `*Slice` holds, so the
same node in a third slot is still reported
(`TestSharedNodesOneIndexSliceExemption` pins both halves).  The exemption stops
at the `*Slice`: once the bound is copied into two argument slots of the call
the slice lowers to, nothing tests identity any more, so the second slot gets
its own node.

### A pass that reads Parent() repairs a dirty tree first

Parent pointers are repaired lazily.  A pass that moves or clones nodes without
fixing their parents sets `Script.needsReparent`, and the NEXT pass that reads
`Parent()` -- directly, or through `Replace`, which climbs to the parent to
patch it -- must call `reparentIfNeeded()` before its first read.  A pass that
skips the call works on whatever the last writer left: a clone has a nil parent
(a panic in `Replace`), and a moved node keeps its old one, which is worse --
`Replace` then patches the node it used to belong to and the live tree is left
unchanged, a silent miss rather than a crash.

`CheckVars` was such a reader.  `ElideDeadInits` and `SubstituteSingleUseTemps`
both run right before a `CheckVars` at the end of `Optimize` and both leave the
tree dirty; `ElideDeadInits` stores a CLONE of the folded store's right operand
as the declaration's initializer, so the propagation walk met that
declaration's reads with no parent at all (C110, C112: a default-options
panic, and two under `elide-assignments` and `auto-inline`).  It now repairs
first.  A pass that moves a node and does NOT mark the tree dirty has to fix
the parent itself: CheckVars' own "useless lhs/rhs" arm lifts the kept operand
into the statement and now sets its parent there.  Regressions:
`test-checkvars-reparent`.

**The invariant is checked (I17).**  Under `verify-tree` -- and so after every
pass in the test suite, which forces it on -- `CheckYY` compares every node's
`Parent()` with the node that actually holds it, on any tree NOT marked
`needsReparent`, and reports a mismatch as `E7045`.  A dirty tree is accepted
as it stands: the flag is the promise that the next reader repairs it.  The
rule a pass has to keep is therefore one of two: set the parent of everything
it moves or builds, or set `needsReparent`.  Moving a node and doing neither is
the defect.  For the same reason the parser's tree arrives marked dirty (the
grammar sets no parents), so a pass run directly on a fresh parse is not
mistaken for a broken one.

The first run of the check found five passes that broke the rule, none of
which marked the tree dirty:

- `RewriteListAppends` spliced `L += e` statements it had just built into the
  block: the statements and their Binops had no parent, the list's elements
  still named the discarded `List`, the target still named the discarded
  `Binop`.  It now reparents each new statement.
- `Rewrite`'s `x << n -> x * 2^n` rewrites the Binop in place: the new constant
  had no parent, and a left operand wrapped in parentheses still named the
  Binop rather than the wrapper.  It now reparents the Binop.
- `HoistNonConstGlobalInits` stored `constEval`'s result as a global's
  initializer without parenting it (a fresh node, or one lifted out of a
  parenthesis), and `CheckInit` added the `__init_called` global and a new
  `state_entry` event without parenting them.
- `returnsToJumps` (`LowerInitReturns`) appended the end label and the
  statement that keeps a tail return's value without parenting them.
- `autoInlineOne`, refusing an inline AFTER binding the arguments into the
  cloned body, left each argument pointing into that discarded body while it
  stayed in the call.  A later candidate in the same pass can be such an
  argument, and `autoFindEnclosingStmt` and `Replace` both climb through it.
  A refusal now reparents the call.

None of them was found to produce a wrong output, and attempts to build one
failed: each window closed at the next full `reparent(s)` (`JumpToReturn`,
`ElideTailReturns`, `inlinePass`, `Simplify` and the end of `Optimize` all
make one) before
anything replaced the stale node, and in the `Rewrite` case the old parent no
longer holds the node, so a `Replace` there fails loudly (`E7035`) rather than
silently.  They are fixed because those windows are an accident of pass
order, not a property anything guarantees.

The parent half is NOT part of the coarse check an ordinary compile makes: a
stale parent is a hazard rather than a wrong program, and refusing a user's
script over one would trade a possible miss for a certain failure.

### No body may emit two labels of one name, and the passes assume it

A label name is scoped to the whole event or function in SL: two labels of one
name anywhere in one body fail to compile, even in disjoint blocks, while the
same name in a different body is fine.  **Verified in-world 2026-07-27**, and
worth restating because `lslcomp` accepts the duplicate and is wrong here -- an
audit lead (P1) built on it proposed narrowing `CheckLabels` to the block, which
would have shipped scripts SL refuses on save.  `verify-labelscope1.lsl` (two
`@L` in one body) fails to save; `verify-labelscope2.lsl` (same shape, distinct
names, plus one name reused across a function and an event) saves and runs.

`CheckLabels` enforces this for user source.  The compiler must not violate it
either, and that is easy to do accidentally, because the passes that MINT labels
(`FixBreaks`, `FixContinues`, `Simplify`, the per-site renaming the inliner
does) all run after `CheckLabels`, so nothing re-checks their output.  Two
guards keep it honest:

- `nextLabel` skips any name already declared or minted in the parse
  (`labelNames`, recorded in `Scope.addIdentifier`).  Without it a script that
  writes `@L_00001` and also uses `$break` got a minted `L_00001` on top of it:
  in the same block the output re-parse caught it as "internal error: generated
  code failed to re-parse" and refused a valid program; in sibling blocks
  `--noopt` emitted the duplicate with exit 0 and SL refused it on save.
- The output re-parse itself, which runs `CheckLabels` over the emitted text, so
  a duplicate that reaches emission is an internal error rather than a script
  the user cannot upload -- but only when `verify-output` is set, so this one
  catches it in the suite (where the guard is forced on) rather than for the
  user.  See 7.5.

The passes below have a second reason to care: `JumpToReturn` collects the
NAMES of tail labels and converts every jump bearing one, the `Optimize1` jump
elision compares `fallThrough(j).Name` with `j.Name`, and `Sweep` and
`ElideDeadLabels` key on the name.  With two labels of one name in a body those
matches pick a target the program never had -- so the uniqueness invariant is
load-bearing for the optimizer, not only for the upload.  Regressions:
`test-jump-label-scope`.

### Eliding a bare tail return is the same tail test, plus printability

`ElideTailReturns` (optimize-labels.go) is the complement of `JumpToReturn`: a
bare `return;` for which `atBodyTail` holds is a no-op (control falls off the
body end, which returns) and is removed.  It inherits both restrictions above
-- void context only, tail position via the same `atBodyTail` walk -- and adds
one of its own:

- **The elided slot must stay printable.**  Inside a `*Block` the return
  becomes a `NoStatement` (prints as nothing, like other elisions).  But when
  the return IS an if branch (`if (c) return;` / `else return;`), a
  `NoStatement` branch would print as nothing and the emitted LSL would not
  reparse (a braceless-printing reparse hazard); the branch becomes an
  `EmptyStatement` (prints as `;`) instead.

`Rewrite`'s if cleanup then finishes the job: an else branch reduced to an
`EmptyStatement`/`NoStatement`/all-elided block is dropped (`branchElided`),
and an emptied *then*-branch with a live else is folded by negating the
condition (`if (c) ; else X` -> `if (!c) X`).  The negation is
`complementCondition` (optimize-rewrite.go), and it is INTEGER-only only in its
`!` form: LSL's `!` is integer-only, so the other five types it accepts --
float, string, list, vector, rotation -- are complemented by an equality against
the type's zero value (`c == 0`, `c == ""`, `c == []`, `c == <0,0,0>`,
`c == <0,0,0,1>`) instead.  The one type it refuses, returning nil, is **key**,
where truthy means "valid UUID and not `NULL_KEY`" and no such equality
expresses the complement.  The condition is wrapped
via `wrapExpr` so `!` cannot capture only the left operand of a binop
(`!a == b` parses as `(!a) == b`); `fixNotPrefix` later folds `!(a == b)` into
`a != b`.  OUTPUT/RESULT regressions: `test-elide-tail-returns`.

### Reassociating an associative integer chain to gather constant operands

`foldAssocConst` (optimize-math.go) rewrites `(e OP C) OP D` (in any operand
order, OP one of `+`/`*`) to `e OP (C OP D)` for **integer** operands, collapsing
a left-associative chain like `e * 24 * 60 * 60 * 10` to `e * 864000` or
`e + 1 + 2 + 3 + 4` to `e + 10`.  This is exact for integers: both `+` and `*`
are associative in Z/2^32 and LSL integer arithmetic wraps rather than traps, so
the folded constant -- computed with Go's `int32` wraparound -- is bit-identical
to the chained result (regression `mul-chain-result-overflow` proves the overflow
case).

Three restrictions:

- **Integer only.**  The guard `t.GetType() == INTEGER` (on both the outer node
  and the inner op) excludes float, where neither `+` nor `*` is associative
  under rounding.  Regressions `float-mul-chain-kept`, `float-add-chain-kept`.
- **Same operator.**  `inner.Op != t.Op` bails, so a `+` is never reassociated
  with a `*` (they are not mutually associative).
- **Order preservation.**  The fold fires only when one operand is a literal and
  the other is the same op with a literal, so exactly one non-constant operand
  survives; it keeps its place (with any parentheses it needs), and constants
  carry no side effects, so a side-effecting operand is still evaluated once in
  its original order.

The constant and the inner op are located through `unwrapExpr`, so redundant
parentheses (`CompoundExpression`) do not block the fold -- `(e * 2) * 3 * 4`
still collapses to `e * 24` (regressions `paren-mul-chain`, `paren-add-chain`).

### Folding a `(string)` float cast must reproduce SL's lossy display

`constTypecast` (types_util.go) folds `(string)<floatConst>` into a string
literal, so that literal must equal what Second Life would print at runtime,
not the full-precision value.  SL renders a float through Mono's
`float.ToString()`, which keeps only **7 significant digits**, and then to the
fixed decimal count (`6` for a lone float, `5` for a vector/rotation component
via `lslVecComp`).  `float2str`/`floatToLSLString` therefore round to 7
significant digits before formatting: `(string)16777217.0` folds to
`"16777220.000000"` (the float32 value is `16777216`, shown at 7 sig-figs), not
`"16777216.000000"`.  The 7-digit rounding is Mono's, not strconv's: an exact
tie rounds half UP, away from zero (`(string)1234568.5` is `"1234569.000000"`,
measured, B-F5), where Go's `FormatFloat` rounds it half to even.  The step is
`lslmath.FormatG7`, shared with elslsim so that the fold and the run time agree.
Emitting the unrounded value would be a miscompile -- the
folded string literal is printed verbatim in-world, so it would differ from the
runtime `(string)` cast.  Verified against real SL via `automate`; regression
`test-float-string-precision` (RESULT dual-run for scalar and vector, plus the
`full-float` OUTPUT case).  The `full-float` pragma is the explicit opt-out: it
emits the full-precision value for a programmer who wants the exact number and
accepts that it differs from SL's display.  This is a *display* concern only --
the folded numeric value is unchanged; `FloatConstant.String()` (the float
*literal* emitter, `formatFloat` in types.go) keeps full precision so emitted
literals still re-parse to the identical float32.

### Folding `(vector)"..."` and `(rotation)"..."` of a constant string (U5)

`constTypecast` folds the cast of a constant string to a vector or rotation
literal, which is only valid if the literal is what SL's cast computes at run
time.  The parse is `lslmath.ParseVectorComponents`, the one rule elslsim runs
too, and it was measured in SL (2026-07-01 and 2026-12-13): `<` must be the
first character; each component reads like `(float)"..."`; the byte after it
must be `,`; the rest of the string is ignored; any malformed component makes
the whole cast `ZERO_VECTOR`, or `<0,0,0,1>` for a rotation (a rotation string
with three components is malformed).  One quirk lives in that function and not
in the float parser: an exponent marker with no digits (`1e`, `1.5E+`, hex
`0x1p`) is part of the component, so `"<1e,2,3>"` is `<1,2,3>` although
`(float)"1e"` stops before the `e`.  Components are float32 (`ParseFloatPrefix`
rounds), so the literal built from them re-parses to the same value, negative
zero included (SL prints `<-0.00000, ...>` for the cast and for the literal).

What invalidates the fold: a NaN or infinite component (no literal spells it,
and `-0.0`-style tricks do not help), so `constStringToVector` declines and the
cast stays for SL to evaluate; and any change to `ParseVectorComponents` that is
not measured, since the fold and the simulator now agree by construction and a
disagreement with SL would be a miscompile in both.  `(key)"..."` is NOT folded
(the cast carries the list-entry type); a `$const` holding one is accepted as
the cast, which is what lets the same const be a list element of type `key`.
Tests: `test-const-cast` (RESULT dual-run, with the SL-measured forms),
`TestParseVectorComponents`, `TestVectorRotationCastGrammar`.

### Slice element type self-heals for forward-referenced globals

A slice `g[a:b]` takes its element type from the backing list/string variable.
The parser caches it (`checkSlice`/`checkList`), but bails to `0` when `g` is a
global declared **later** in the file -- not yet in scope while the slicing
function is parsed.  A `0`-typed slice used to trip the pre-expansion checkers
(`BasicChecks` return-type check: "void expression ... has void return") before
`Slice.Expand` could recover the type, so the only workaround was moving the
global's declaration up.  `Slice.GetType()` now performs the same self-heal that
`Slice.Expand` already did (`if s.Type == 0 { s.Type = s.LHS.GetType() }`): by
the time any checker reads a slice's type the LHS LValue is resolved (it is a
descendant, so `BasicChecks` resolves it earlier in the same walk), so the type
is available on demand.  Invalid slices are still rejected -- a genuinely
undefined name by `CheckUndefined`, and a non-list/string LHS by `Slice.Expand`
("cannot slice type ...").  RESULT regressions in
`test-result-slice-forward-ref`.

The same forward-reference class affects `$range`: `Range.Expand` (run by
ExpandRange, before BasicChecks) builds `$len(list)` and an element slice whose
type both come from the list-variable LValue, which is unresolved for a
forward-declared global -- `ExpandLen` then errored "$len ... does not support
type 0".  `Range.Expand` now resolves the list LValue from scope (it is in scope
by Translate time) before building either, ahead of the `r.Reverse` dispatch so
`$egnar` is covered too.  RESULT regressions in `test-result-range-forward-ref`.

### Late resolution must mirror newLValue's kind rules (no bare non-variables)

Every site that resolves a forward-referenced name **after** parsing must apply
the same kind rules `newLValue` applies at parse time for the backward form;
binding whatever `Lookup` returns is a silent compile-break.  Two failure modes,
both confirmed by probe before the fix:

  - **$const:** `ExpandConst` runs immediately after parsing and skips
    nil-Source LValues, so a `$const` declared later in the file is never
    substituted -- the emitted LSL references an identifier that no longer
    exists (the `$const` declaration is consumed).  A late resolver that finds a
    `*Const` must **substitute the value** (`cloneExpr(v.Value)`), reproducing
    what `ExpandConst` does for the backward form, or error where the backward
    form errors.  (`.x` on a forward `$const` used to be one of the errors, but
    the backward `V.x` folds to the component, so the error made behaviour
    order-dependent; `ResolveFieldRefs` now substitutes the value and resolves
    the component on it, which also covers a stencil instance's const formal,
    `Inst.v.x` -- G5.17.)
  - **Function (or any other non-variable):** `GetType()` on a `*Function`
    returns its return type, so a vector-returning function `g` slipped through
    `ResolveFieldRefs`' type dispatch as a component access and `g.x` was
    emitted with `g` swept away.  A late resolver must error
    ("not a variable, is a function") for anything that is not `*Variable` /
    `*VariableDecl` / `*Const`.  (That message used to interpolate the Go type with
    `%T`; U17 replaced it with `userKind`, which names the kind of thing the
    author actually wrote.)

The three late-resolution sites are `BasicChecks` (the generic LValue late bind;
substitutes consts, errors on the rest), `Range.Expand` (substitutes a const
list into `r.List`, errors on the rest), and `ResolveFieldRefs` (substitutes a
const and resolves the component on its value, errors on anything else that is
not a variable, matching the backward parse-time errors).
`ResolveStructArrayRefs` was never exposed: `structNodeInfo` already rejects
non-variable nodes.  RESULT + ERROR regressions in
`test-result-const-forward-ref`, plus ERROR cases in
`test-result-field-forward-ref` and `test-result-range-forward-ref`.

### shrink-names: every surviving name is forbidden to the generator -- including labels

`ShrinkNames` may only hand out a name that nothing surviving with its original
name already uses.  Skipped sources ($reference-protected, event handlers) add
their names to the forbidden set in Phase 1.  **Labels too**: labels are never
renamed (a `Jump` carries only a `Name`, no `Source` pointer, so the target
could not be updated), and SL puts labels and variables in ONE namespace -- a
variable sharing a label's name is a compile error ("Name previously declared
within scope" for a local in the label's scope; "Name not defined within scope"
when the label shadows a global).  A FUNCTION sharing a label's name does
compile, but the single generator alphabet serves all renames, so label names
are conservatively forbidden for everything.  In-world ground truth 2026-06-12:
`sl_bench/verify-labelns-{global,local,func}.lsl` (func runs and prints 9; the
other two are SL compile errors).  Note `elslsim` cannot simulate the colliding
shape (elslc's scopes also use one namespace) and the RESULT dual-run
executes the optimized AST without re-parsing the emitted text, so a naming
collision is invisible to RESULT -- the regression is pinned by an OUTPUT
assertion in `test-shrink-names-collision`.

### `var.field` resolves after parsing (vector/rotation component, struct field)

`identifier PERIOD identifier` must pick its node shape from the variable's
type -- a vector/rotation component (`Binop '.'`) or a struct singleton field
(`StructFieldRef`) -- but the type is unknown for a global declared later in the
file, so the grammar used to reject it with "invalid type void in v.x".  The
parser now parks the unknown case as a deferred `Binop '.'` with a **type-0
Right LValue** (the resolved component accesses carry a FLOAT Right, so type-0
is an unambiguous marker -- `Binop '.'` is built nowhere else), and
`ResolveFieldRefs` (optimize-expand-struct.go) resolves it post-parse, before
ExpandStructs: VECTOR/QUATERNION validate the component name and set the Right to
FLOAT; a struct singleton is replaced with a `StructFieldRef` (which
ExpandStructs then lowers); anything else errors.  Field writes (`v.z = e`) and
the negative cases (`.x` on a non-aggregate, a bad component name) are covered.
RESULT + ERROR regressions in `test-result-field-forward-ref`.

### A component-access base must stay an addressable variable (no `<1,2,3>.x`)

In LSL the base of a component access (`v.x`, `r.s`) must be an addressable
variable.  `<1,2,3>.x` is a **syntax error** -- the parser rejects it
("unexpected PERIOD") -- and so is `llGetPos().y`.  Any pass that substitutes a
value for a variable read therefore must never put a non-lvalue (a literal or a
compound expression) into a field-access base.  Six substitution sites had to
be made field-aware (the first four are the original set; the `$const` read and
the struct-field lowering joined them later):

- **Inline (`optimize-autoinline.go`)** substitutes a simple-variable argument by
  setting the parameter LValue's `.Expr` to the argument rather than replacing
  the node.  When that argument is a vector/rotation literal -- or a variable
  that constant folding later turns into one -- `p.x` renders as `<1,2,3>.x`.
  `autoParamIsFieldBase` + `autoArgFoldsToLiteral` now force such an argument
  into a temp, so the base is a real local (and `temp.x` then folds to the
  component).  A plain non-constant variable base (`v.x`) is left as-is.
- **Single-use temp fold (`optimize-fold.go`, the non-const initializer fold)**
  replaced the read directly; for a field-base read it now folds to the
  component when the initializer is a constant literal, and otherwise keeps the
  temp (so it never emits `llGetPos().y`).
- **Write-once-constant propagation (`optimize-vars.go` `CheckVars`)** mirrors
  `FoldWriteChains`: a constant value substituted at a field-base read is folded
  to the component (`foldGetField`) instead of producing `<lit>.field`.
- **Stencil instantiation (`optimize-stencil.go` `stampStencil`)** substitutes
  the bound constant for a const-formal reference.  Inside a stencil body the
  formal is not in scope, so `.base.z` is one of the deferred `Binop '.'` shapes
  the section above describes, and the substitution runs BEFORE
  `ResolveFieldRefs` -- which found a `*Vector` where it expects an `*LValue`
  and handed the node back untouched, emitting `<1.0, 2.0, 3.0>.z`.
  `resolveConstFieldRef` (optimize-expand-struct.go) folds the component out
  there instead.  This one is unlike the three above in two ways: the fold is
  mandatory rather than an optimization -- there is no source form to fall back
  to -- and it therefore belongs in **Translate**, not Optimize.  Constant
  folding hid it in the default mode, so only `--noopt` ever saw it (C16).  A
  temp is not needed here because a stencil argument and a stencil default are
  both required to be constants (E4058, E4043) -- and, since C55 let them be
  constant EXPRESSIONS, to be materialized as literals before they are bound
  (`stencilSlotFold`).  That materialization is what this fold reads: an
  unfolded `<210.0/255.0, 1.0, 1.0>` substituted here has no component for
  `constEval` to find.  It is RECURSIVE (C73): a container element is
  materialized at its own slot, so a vector inside a `list` formal is a literal
  vector too, and the value bound is a literal all the way down.  A vector and a
  rotation still end at `foldContainer`, whose `isConstant` gate carries the
  per-kind element rules, so making the materializer deeper did not make it
  wider -- `[(vector)"<inf,2,3>"]` is still refused, exactly as the bare
  `(vector)"<inf,2,3>"` is (a finite `(vector)"<1,2,3>"` folds to a literal
  since U5, and is accepted).  A LIST ends at `stencilFoldList`, which is that same
  gate element by element with one addition: a legal `(key)` cast stands as
  itself (C77).  It has to be a separate rule because `isConstant` declines
  every `*Typecast` and is consulted by every pass in the compiler, so widening
  the predicate to admit one cast would be a far larger change than the question
  needs.  Widening it HERE is safe because the AST it produces already exists:
  `$const L = [(key)"...", 1];` is accepted and `ExpandConst` substitutes that
  same List-holding-a-Typecast at every use, so no pass downstream meets a shape
  it does not already meet.  The `key` arm is the one that materializes nothing:
  a key has no components, so `(key)"..."` binds AS THE CAST, which is what
  keeps its type where a bare string would not.  That arm therefore has to ask a
  question the others do not -- whether the cast exists at all.  LSL casts to
  `key` from `string` and from `key`; a constant operand of any other type is
  not made castable by being constant, and substituting `(key)1` into every
  stamp emits a script SL will not compile (C74, `keyCastLegal`).  The list end
  applies `keyCastLegal` too, and only that -- the two ends of the arm admit the
  same set, which is the point of doing it there rather than "any cast whose
  target is key" (the C74 bug, one arm up).

  The general rule this is a local instance of: **a cast is only a value the
  optimizer may carry if LSL has that cast.**  elslc does not check cast
  legality anywhere else, so `key k = (key)1;` written by hand still passes
  through; that is a type-checker gap, not a licence for a pass to manufacture
  the same shape at a slot where the input was previously refused.

- **A `$const` component read (`scope.go` `lookupConstComponent`)** is the same
  constraint one step earlier.  A `$const` is not a variable, so `V.x` on a
  const vector has no lvalue base available and no source form to fall back to:
  the fold is MANDATORY, like the two above, and it happens in the parser
  because that is the only point where the name and its value are both in hand.
  A component is a float32 slot, so the value taken is the narrowed one -- the
  same store rule `toFloat` and `floatSlotConst` carry.  Before this the read
  was refused ("V: not a variable vector"), which is the other safe answer to
  the same constraint and the less useful one.

- **Struct field lowering (`optimize-expand-struct.go` `ExpandStructs`)** turns
  `s.V` into `llList2Vector(s, 0)`, so `s.V.x` would put a **call** in the base.
  This is the one member of the family where no fold is available: the base is
  not a constant and never becomes one.  `expandStructFieldComponents` runs
  ahead of the lowering loop, while `s.V` is still a `StructFieldRef`, and
  declares the local the author would otherwise have to write, initialized with
  that same node so the lowering puts the call where it is addressable.  A write
  cannot use a copy, so `s.V.x = e` becomes read / set / write-back.  Also in
  **Translate**, for 6a's reason: there is no valid source form to fall back to,
  so the rewrite is mandatory in every mode (C23).

A synthesized temp is sound only where it does not move WHEN the field is read
or change HOW MANY TIMES, and the positions where it does not hold are refused
(E3027) rather than rewritten:

- a loop condition or a `for` post clause -- the enclosing statement runs once
  and the clause runs once per iteration, so a temp in front of the statement is
  pinned at the entry value.  This is the hazard `sliceEnclosingStmt` documents
  for a BARE loop body, with the difference that a bare body has an answer (give
  it a block of its own inside the loop, where re-evaluation is correct) and a
  condition has none;
- a position with no enclosing block, such as a global initializer;
- after anything in the same statement that may have a side effect.  The read is
  pure, so this only matters when that side effect can write the struct
  variable, but this runs before `CheckSideEfects`, where a call's
  classification is not yet trustworthy -- `indexIsSimpleMath`'s syntactic
  purity is the test that can be relied on there;
- a write that is not a statement of its own, because the read-modify-write
  needs three statements and an operand position has room for none.  "Write"
  here is `structWriteOp`'s question, and it has to include `++` and `--`:
  they were once left out, took the plain READ path, incremented the temp and
  dropped it, so `s.V.x++` compiled to a silent no-op.

One more ordering rule belongs to the write: an impure right-hand side is
captured in a float temp BEFORE the field is read.  SL evaluates an assignment's
right-hand side before the store, so a right-hand side that writes the same
struct must see its own effect survive; capturing the field first would write
back the pre-call components and silently discard it.

The ARRAY spelling, `arr[i].V.x`, is the same rewrite with one extra
obligation: the index must be evaluated exactly ONCE (C26).

- On a WRITE the ref is cloned into the write-back, so the index is duplicated
  across two statements.  `hoistStructArrayIndices` captures a side-effecting
  index into an integer temp, and that is why it runs BEFORE
  `expandStructFieldComponents`: capture afterwards is capture of two copies,
  and `arr[i++].V.x = 1.0` increments `i` twice with no later pass able to tell
  the copies apart.  A `RESULT:` case pins it -- swap the two passes and the
  index runs twice, so the read addresses one entry and the write-back another.
- On a READ no capture is needed: the temp's initializer holds the one and only
  copy of the ref.  But the hoist MOVES that index's side effect to the front of
  the statement, which is the mirror of the impurity rule above -- there the
  hazard is something impure standing before a pure read, here it is an impure
  read being carried ahead of a PURE sibling that would have seen the old value.
  So the test is coarser: anything at all evaluated before the position refuses,
  with `conflictsBeforePosition` supplying SL's orders (call arguments left to
  right, binary operands right to left).  E3028 names the index and the remedy.

The index temp lands ahead of the right-hand side's, which is
`hoistStructArrayIndices`' placement rather than this lowering's, and is the
order `arr[i].F = e` (no component) already has for the same reason -- the two
spellings agree deliberately.

The class is easy to miss because a `RESULT:` simulation runs the in-memory AST,
where `<1,2,3>.x` evaluates fine; the bug only shows in the emitted **text**, so
it is an `OUTPUT:` regression -- or, for the stencil case, a `RESULT:` whose
no-optimize half fails to re-parse.  Covered in `test-inline-field-base`,
`test-deferred-field-refs`, `test-struct-field-component` and
`test-struct-array-field-component`.

### A `$const` holds an EXPRESSION, and the boundary that narrows it is the use

`$const` is not a slot.  `lookupConst` substitutes a clone of the value at every
use, at parse time, so a `$const` means at each use exactly what writing its
initializer there would mean.  That is the whole safety argument for accepting
an initializer that does not reduce to a literal, and it decides where the
folding may happen.

`constEval` is asked first and folds what it can.  What it hands back unfolded
is either an expression with no literal spelling or a genuinely non-constant
one, and `isConstExpr` separates them: literals, operators, casts, aggregates
and the parse-time-foldable builtins on one side; a variable, a slice, an
assignment, an unfolded call on the other.  Only the first is a legal `$const`.

The one that matters for correctness is float arithmetic.  D46: SL evaluates in
double and narrows to float32 only at a store, and a source literal is narrowed
by SL's compiler -- so `512.0 / 303.0` has no literal that denotes its value,
which is why `FloatConstant.Binop` leaves it in source form.  It would be
tempting to treat the `$const` declaration as the narrowing boundary and fold
it to `1.68976903` there.  That is wrong for the same reason `floatSubstSafe`
refuses to substitute arithmetic at a call boundary: it narrows where SL does
not.

    $const A = 512.0 / 303.0;
    llSetTimerEvent(A * 1000000.0);

    narrowed at the const:  1.68976903 * 1000000.0     wrong -- SL is wide here
    substituted:            512.0 / 303.0 * 1000000.0  what the author wrote

Left in source form, the expression reaches each use and the ordinary boundary
folds do the narrowing where SL has a boundary and not where it does not:
`foldFloatBoundary` for a store, a list element or a `(string)`, `toFloat` and
`lookupConstComponent` for a vector or rotation component, `narrowFloatArg` for
a folded builtin argument.  The test for it is a pair of cases in
`test-const-expr` -- the same script written with a `$const` and with the
expression inline -- whose `OUTPUT:` and `RESULT:` must agree line for line.
By default (S29) a use whose consumer is live arithmetic with a non-constant
operand also rounds, in `roundLiveFloatOperands` (section 74) -- still at the
use, so the `$const` and the inline spelling still agree.

Two consequences worth knowing:

- a `*Const` value may now be an operator tree, so anything reading one must go
  through the precedence-aware printer (it does -- `operandString`) and must not
  assume `isConstant`.  The places that require a literal are unchanged, because
  they ask `isConstant` about the substituted expression at the use site, where
  a global initializer that did not fold is hoisted into `$init` as always;
- two declarations of one such const cannot be compared by folding a `==`
  between them, which is what a header included twice produces.  `sameConstExpr`
  compares wide float values by evaluation and everything else by type plus
  printed form, so a redeclaration with the same text is not reported as a
  change from a value to itself.

### A struct-array write evaluates its INDEX before its right-hand side

That placement is a LANGUAGE DECISION, not a consequence, and this is where it
is recorded (C28).  `arr[k()].V = <f(), 0.0, 0.0>` runs `k()` first, and there
is no oracle for whether it should: LSL has no assignable indexed expression, so
`arr[i].F = e` is an eLSL construct Second Life has no counterpart for, and
nothing in world can be measured to settle it.  It is index-first for three
reasons, in order of weight:

- The index says WHICH storage the assignment names.  Every language that HAS an
  indexed assignment settles the target before computing the value -- Java (JLS
  15.26.1), C#, JavaScript and Go all evaluate the index of `a[i()] = v()` before
  its right-hand side -- and it is also plain left-to-right source order, which
  is what an author reading the line predicts.
- SL's measured order (call arguments left to right, binary operands RIGHT to
  left) is about operands that are both VALUES.  Reading `=` as a binary
  operator and the index as part of its left operand is an analogy, not a
  measurement: no LSL expression can have a side effect on the left of `=`, so
  the rule has never had to answer this question and cannot be extended to it.
- It is the order the necessary capture already produces.  Right-hand-side-first
  would need an impure right-hand side captured into a temp of the FIELD's type
  as well, ahead of the index temp, on every struct-array write -- a second temp,
  and a second order to settle it against the field read -- to buy an order
  nobody can check.

The rule is that the index is evaluated first for EVERY spelling of the write:
`arr[k()].F = e`, `arr[k()].F.x = e`, the compound forms, `arr[k()].F++` and the
whole-element `arr[k()] = e`.  The full order for a component write is index,
right-hand side, field read, write-back.  `test-struct-array-write-order` pins
it -- without a pinning test the order is whatever the pass order last happened
to produce, which is the state C28 was filed against.

Where the index temp CANNOT be placed at all is a loop condition or a `for`
clause: the enclosing statement is then the LOOP, so the index would be
evaluated once before the first iteration and every iteration would address the
entry that one named (E3032).  This is `structCompRepeatsEval`'s question asked
of the index rather than of a component read, and it has no answer --
`for (i = 0; i < 2; arr[next()].N = 7) i++;` hoisted `next()` above the loop and
wrote entry 0 twice, silently, since the emitted LSL is valid.  The capture is
still performed after the report, as error recovery, so that the lowerings
downstream do not report the same mistake again in vaguer words; the diagnostic
is fatal, so the misplaced temp is never emitted.

### The block a temp is declared in must run exactly when the statement does (C35)

Five call sites synthesize a local and declare it in front of the statement
being lowered -- `HoistSliceAssignIndices`, `hoistStructArrayIndices`,
`lowerStructFindBind`, `expandOneStructFieldComponent` and
`rewriteStructCompWrite` -- and all five get the block from
`sliceEnclosingStmt`.  The invariant that makes any of them sound is that the
block it answers with runs **exactly** as often, and under exactly the same
condition, as the statement.  A block that runs MORE often is the bare-loop-body
hazard above; a block that runs LESS conditionally is C35.

`sliceEnclosingStmt` walks up to the nearest `*Block`, so every statement
container that is NOT a `*Block` has to be handled rather than walked past.
There are exactly two, and the grammar is what makes that list short:

- the `Body`/`Else` slots of `If`/`For`/`While`/`Do`.  The parser braces these
  (`blockBody`), so they are normally Blocks already; when an optimizer pass has
  unwrapped one, `sliceBareBody` gives it a Block of its own containing that one
  statement.  The one exception the parser makes is an `else if` chain, whose
  `Else` holds a bare `*If` -- and that `If`'s own body is braced, so the walk
  meets a Block before it ever reaches the chain.
- a `Case`'s `StatementList` -- the body of a `$case` or `$default` in any of
  the three switch modes.  This was walked past, and the block it answered with
  was the one the whole `$switch` sits in, so the temp and the expression
  initializing it ran whether or not the case matched: `bump()` called for a
  case that did not match, and a `$find` in a case answering from the array as
  it stood before the case's own `+=`.  The case body is now given a Block of
  its own, the same answer for the same reason.

The WHOLE case body is wrapped, not just the statement being lowered.  That
statement can be a declaration (`$struct P p = ps[bump()];`), and a Block around
it alone would take the name out of the case's scope and emit LSL that no longer
resolves.  Wrapping the list adds no scope boundary that was not there:
`switch_case` already brackets each case in its own parser scope and
`Case.AsBlock` already turns the body into a `*Block` when `Switch.Expand` runs.

Wrapping rather than REFUSING is the deliberate choice.  Refusing would have
made `lowerStructFindBind`'s `E4033` reachable and turned three other shapes
into errors -- including a case that MATCHES, where the emitted code was
correct all along.  Correctness first, but a refusal is only better than a wrong
answer when there is no right answer available, and here the right answer is
well defined: the temp belongs at the top of the case body that uses it.

A `*StatementList` in any other position answers nil (decline).  The only other
one in the tree is `Function.Inits`, and its children are always `*Block`
(`CollectInits` appends `Init.Block`), so the walk meets the block first and
never reaches it.

### A temp cannot be hoisted out of a `$case` TEST at all (C39)

The same invariant, one slot over, and the half that wrapping cannot fix.  A
case BODY is a statement container, so C35 could give it a Block.  A case TEST
is not a container at all: `sliceEnclosingStmt` correctly reaches the block the
`$switch` sits in, and correctly is the problem, because a `$switch` lowers to
an else-if chain in which the second and later tests are evaluated only if every
earlier one failed, while a temp in front of the switch is evaluated always.

    $case llStringLength(gs[bump():2] = "Z") - 5:

hoisted `integer __v_00001 = bump();` above the dispatch, so `bump()` ran with
`$case 0:` matching -- where the same tests written by hand as an if / else-if
chain do not call it.  All three switch modes are exposed, measured: the default
`$switch` chains with `else`, `$returnSwitch` emits independent `if`s whose
bodies return, and `$ifSwitch` emits independent `if`s.  In the first two an
earlier case that matches means a later case's test is never evaluated at all;
in `$ifSwitch` it is evaluated, but only after the earlier case's body has run,
so hoisting it in front of the whole dispatch still moves it past that body.
Either way the hoist changes when the side effect happens.

There is no placement to move the temp to, because the chain does not exist yet:
every hoisting pass runs in `Translate`, BEFORE `ExpandSwitchAndSlice` calls
`Switch.Expand`.  So this one is REFUSED (`E3033`), by `refuseCaseTestHoist`,
asked by the two passes that can reach a case test -- `HoistSliceAssignIndices`
and `hoistStructArrayIndices`.  The message says the construct is not supported
*yet*, because the script has a well-defined meaning and making it work is a
feature request: it needs the hoist to happen at or after `Switch.Expand`, or
`Switch.Expand` to carry a pending declaration per case.  The remedy it names is
the one the author can apply today -- compute the value into a local before the
`$switch` and use that local in the test.

What the refusal must NOT do is widen.  The test asked is "does this position
hoist", not "is there a call here": a call in a case test that needs no temp is
lowered where it was written, inside the arm's `if`, and keeps running only when
that arm is reached.  The other three `sliceEnclosingStmt` callers cannot reach a
case test -- `lowerStructFindBind` is a statement, `rewriteStructCompWrite`
requires its own `AStatement`, and `expandOneStructFieldComponent` is already
refused by `structCompCrossesImpurity`, whose `conflictsBeforePosition` walk does
not model a `*Case` and answers conservatively.

The FIRST case is exempt: its test is the chain's unconditional first `if`, so a
temp in front of the switch is evaluated exactly as often as the test is.  That
is about how OFTEN, not about WHEN -- the temp is still declared ahead of the
switch's own subject expression, which for a subject with a side effect is a
separate and narrower defect, filed rather than folded into this refusal, since
covering it means refusing shapes (`$switch (mode) { $case cfg.P.x: ... }`) that
are perfectly sound.

### A node reachable twice is rewritten twice (C38)

Every walk-driven pass visits a node once per ROUTE from the root and applies
its rewrite each time.  So a subtree filed in two slots is not merely untidy: it
is a duplicated side effect waiting for the next pass that walks.

`CollectInits` filed a named `$init f` under `f` in the script-wide init map AND
appended the same `*Block` to `f.Inits` on the function.  `Script.Walk` reaches
both -- the map directly, and `f.Inits` through `Globals -> Function` -- so from
`CollectInits` (pass 12) until `CheckInit` drains them, every walk-driven pass
saw a named `$init` body twice and an unnamed one once.  Three symptoms, one
cause:

- `HoistSliceAssignIndices` captured `gs[bump():2] = "Z"` into TWO temps, so
  `bump()` ran twice: `n=2`, where the same body written `$init { ... }` gave
  `n=1`.  Exit 0, valid LSL, no diagnostic.
- a `$switch` in a named `$init` had its case wrapped twice, and the duplicated
  `$break` label then made the generated code fail to re-parse (`E1024`) or the
  splice fail outright (`E7035`): the script did not compile at all.  That
  particular symptom is no longer reachable -- a `$switch` mints no label of its
  own now that it does not capture `$break` -- so the case in `test-init` pins
  the double-wrap through its `RESULT` (`bump()` must run zero times) instead.
- `FoldGlobalWriteChains` looks for the one function containing every reference
  to a global and then scans that function's BODY.  Reached through `f.Inits`
  the chain says `f` -- but `CheckInit` splices the block into `state_entry`,
  where it runs before `f` is ever called, so the write was not in the body the
  pass went on to scan.  A global written only by `$init f` was folded to its
  initializer at every read, and the assignment vanished with it.  This one was
  LATENT: the map route, whose chain has no enclosing function, made the pass
  bail, and it became reachable the moment the double filing was removed.
  `enclosingFunctionBody` now answers "no enclosing function" for anything under
  `Function.Inits` -- the same answer an unnamed `$init` has always got, and the
  honest one, since a `$init` block is code that runs from `state_entry`.

The fix is one owner per block -- an unnamed `$init` in `Script.Inits`, a named
one on its function and nowhere else -- rather than a visited-set in the pass
that noticed.  A dedup keyed on the node would have fixed the temp and left the
structure that produced it for the next pass to rediscover.  The function is the
right owner because elision reaches a named `$init` only through a call to the
function, which is what makes `$init f` run exactly when `f` is reachable.

The property to test is not "the temp is emitted once" -- that is one pass's
symptom -- but that a named `$init` body is walked exactly as often as an
unnamed one, which is once (`TestNamedInitIsWalkedLikeAnUnnamedOne`, and
`TestInitBlocksAreReachableByOneRouteOnly` for the same statement made over the
whole tree).  C32 (a struct diagnostic reported once per lowering iteration) and
C35 (a temp hoisted to the wrong block) are the neighbours in this family:
reported once, run once, walked once are one question asked of a diagnostic, a
statement and a node.

### A ++ or -- on a whole struct field is the compound assignment (C29)

`s.N++` is `s.N += 1`, rewritten before the lowering loop reaches it and lowered
by the machinery that was already there.  What it must not be is what it was:
`lowerStructRead` replaced the field reference with its `llList2Integer` call
whatever context it stood in, so `s.N++;` emitted `++llList2Integer(s, 0);`,
which Second Life refuses outright ("Syntax error", slprobe 2026-08-04).

Three things make the rewrite safe, and each is a way it could be got wrong:

- **Only integer and float.**  SL refuses `++` on string, key, vector, rotation
  and list alike ("Type mismatch", all five measured 2026-08-04).  Rewriting
  those into `s.T = s.T + 1` would replace `checkUnaryOperand`'s exact message
  with one about a string plus an integer -- and for a list field, if one were
  ever allowed, `+ 1` is an APPEND and the rewrite would silently do something.
  So they decline the rewrite, are lowered as reads, and E3025 names the type.
- **Only where the value is discarded.**  What the rewrite leaves behind is an
  assignment to the backing LIST, so `x = s.N++` would see a list, not the old
  field value.  A statement of its own and the two `for` clauses qualify; an
  operand position and a loop condition do not, and are refused (E3031) naming
  the local that does work.
- **The index is still captured once.**  `structWriteOp` already counts `++` and
  `--` as writes, which is what tells `hoistStructArrayIndices` to capture
  `arr[bump()].N++`'s index before the compound expansion clones the reference.

Unlike the COMPONENT form this needs no temp and no extra statement -- the
result is one expression -- which is why a `for` post clause is served here and
refused there.  `test-struct-field-incdec` covers it.

### $egnar (reverse $range) decrements at the body top, not the loop post-step

`$egnar` counts the loop variable from `len` down while the guard is `i > 0`,
and reads `list[i]`.  Decrementing in the loop's post-step (`for (i = len;
i > 0; --i)`) reads `list[len]` (out of bounds) down to `list[1]` and skips
`list[0]` -- e.g. `$egnar([1,2,3])` yielded `0,3,2` instead of `3,2,1`.  The
decrement must instead be the **first statement of the body** with an empty
post-step (`for (i = len; i > 0; ) { --i; ... }`), so the index runs
`len-1 .. 0`.  The empty post-step is a non-nil empty `*ExprList` (For.String
and For.variableStatus dereference Expr3 unguarded, so it must not be nil).
This was latent for a long time: `$egnar` had only OUTPUT tests, which baked in
the buggy expansion; no RESULT test ever ran a reverse loop.  RESULT dual-run
coverage now in `test-result-egnar`.

### $switch lowering: clone the switch value per case, and do not touch $break

`Switch.Expand` lowers `$switch (e) { $case k: ... }` to an `if (e == k) ...`
chain.  Two rules:

- **Clone the switch value at every comparison.**  `Case.ExpandWith` must place a
  fresh `e.Clone()` in each `e == k` Binop, never the same node.  A single Node
  has one parent pointer; sharing the switch-expression LValue across every
  comparison meant that when the value was a write-once constant, `CheckVars`
  const-propagated into the shared node and `Replace` panicked (so any
  `$switch(constant)` with >=2 cases failed to compile).  Note `cloneExpr()` does
  **not** clone an `*LValue` (it returns the node unchanged) -- use the `Clone()`
  method.  Same invariant as `Range.Expand`'s per-slot `Clone()`.

- **The lowering does not touch `$break` or `$continue`, and must not.**  A
  `$switch` is a Go-style switch -- the chain is an else-if chain, so only the
  first matching case runs and there is no fallthrough.  With no fallthrough a
  `$break` at the end of a case is redundant with the end of the case, so
  capturing it would buy only the ability to skip the rest of a case, which an
  `if` already expresses, at the price of making "leave the enclosing loop from
  inside a switch" unwritable: eLSL has no labelled break, so there would be no
  other spelling.  `$break` and `$continue` therefore apply to the immediately
  enclosing LOOP and never to a switch (BNF.md 5.4).

  This is a LANGUAGE DECISION, not an implementation convenience, and it is what
  makes the lowering free of it.  Nothing has to be written to get it:
  `ExpandSwitchAndSlice` runs before `FixBreaks`, so by the time a `$break` is
  looked at, the switch around it is an `If`/`Block` like any other and
  `FixBreaks`' climb to the innermost `*For`/`*Do`/`*While` passes straight
  through it.  With no loop it reports `E4040`, which is the correct refusal --
  there is nowhere for that `$break` to go.  `FixContinues` has never had a
  `*Switch` arm and needed no change.

  What the lowering DOES do to a case `$break` is mark it
  (`Switch.markCaseBreaks` -> `Break.CaseOf`, the switch keyword as written),
  and that is a diagnostic aid with no semantics in it: nothing reads the mark
  but `FixBreaks`, which uses it to name the switch in `E4040`'s remedy and to
  raise `W9208` when the climb does find a loop (C65).  The safety condition is
  that it stays that way -- a mark that ever decided a binding would be the
  deleted retarget wearing a different hat.  The marking walk therefore makes
  the same stop the retarget made, at a nested `for`/`do`/`while`, so a `$break`
  that belongs to a loop inside the case is not marked and is not warned about;
  and an already-marked `$break` keeps its name, so a switch nested in a switch
  names the inner one and reports once.

  A `Switch.retargetBreaks` existed briefly and rewrote a case's `$break` into a
  jump to a per-switch end label.  It was deleted, along with the `Switch.Label`
  field it filled and the "all breaks share ONE end label" rule that only
  mattered because it existed.  What survives the deletion is `FixBreaks`'
  `*Switch` arm, which is an assert on an unexpanded switch (see
  `switchSurvived`) and not a break rule.

RESULT/regression coverage in `test-switch-break-label`: a `$break` passing
through each of the three switch modes to the loop outside, the same `$break`
refused in each mode with no loop, a `$break` reaching a `while` and a `do` as
well as a `for`, a `$break` inside a loop inside a case binding to that loop, a
loop inside a case inside a loop pinning both bindings in one script, and both
`$continue` shapes -- plus, for the diagnostics, the `W9208` assertions on the
warning cases, the `E4040` remedy text in each mode, a `$range` body as the loop
that is left, and `switchbreak_test.go` for what a case file cannot say: that
the nested-loop shapes warn ZERO times, that one `$break` warns ONCE however
many switches lower past it, and that `#pragma no-warn` silences it.

### A struct field carries its DECLARED width into storage

A `$struct` lowers to a `list`, and its fields to elements of that list.  The
element's TYPE is therefore part of what the declaration promised, and a write
has to honour it: `$struct S { A float }` with `s.A = <an integer>` emitted
`(list)16777217`, an integer element in a field declared float.

This is M6's rule -- "an integer constant occupying a float32 slot narrows,
because a slot is a store" -- reaching one more storage class than that
enumeration found (T17).  It looked harmless because `llList2Float` converts on
read, so every access through the field's own accessor gave the right number.
What it did not survive is the struct being a list: `llList2CSV`,
`llList2String`, `llDumpList2String` and `llGetListEntryType` all read the
element as written, and eLSL lets an author pass the struct variable to any of
them.

`lowerStructWrite` now casts the right-hand side to the field's declared type
when that type is `float`, which is also what the struct-LITERAL path
(`lowerStructVarDecl`) already did -- before this the same field had one width
written as `$struct S{A: 1}` and another written as `s.A = 1`.

**Only `float` is coerced, deliberately.**  A `key` field is stored as a plain
string on this path and the global zero value is chosen to match it (see
`zeroStructFieldExpr`); aligning those two is a separate decision with a
separate in-world question behind it, and widening the coercion without asking
it would change the representation of every key field.  Coverage:
`test-float-slot-narrowing`, the two struct cases, each asserting
`llGetListEntryType` as well as the arithmetic -- the arithmetic alone passes
either way and pins nothing.

### Struct-array references resolve after parsing, not in the grammar

`arr[i].field` (a `StructFieldRef` with a non-nil `Index`) and
`$find(arr, Field: value)` (a `StructFind`, including the one inside a
two-target `StructFindBind`) need the array variable's struct type
(`StructName`) to lower.  Resolving that during parsing -- as the grammar
actions originally did -- rejects a perfectly legal forward reference: a
function or handler may use a struct-array **global declared later in the
file**, and that global is not yet in scope while the body is parsed (the
symptom was a spurious `"<name>: undefined"`).  Ordinary identifier references
avoid this by deferring resolution to `BasicChecks`; these two eLSL constructs
get their own deferral, `ResolveStructArrayRefs` (optimize-expand-struct.go),
run in `Translate` after parsing (every global is now registered) and **before**
`ExpandStructs` consumes `StructName`.  The grammar now builds both nodes with
`StructName: ""`; do **not** move resolution (or the `undefined` /
`not a struct array variable` diagnostics) back into the grammar action.  RESULT
+ ERROR regressions in `test-result-struct-array-forward-ref`.  (The singleton
`var.field` and `vector.x`/`rotation.s` forms are handled by `ResolveFieldRefs`
-- see "`var.field` resolves after parsing" above.)

### Two-target `$find` lowering: slice before rewrite, and validate target types

`lowerStructFindBind` (optimize-expand-struct.go) lowers
`idx, e = $find(arr, Field: value);` into a single `llListFindStrided` call
plus an `if/else`.  `llListFindStrided` returns the **flat** list index of the
match (or `-1`); the *entry slice* for `e` is computed from that flat index,
while `idx` must end up holding the **strided ordinal** (flat / stride).  Two
correctness traps live here, both guarded.

- **Reorder.**  When both targets are present, the perf path writes the call
  result straight into `IndexTarget` (no temp -- the `-1` sentinel already
  doubles as the not-found value) and later rewrites it in place to
  `(idx - fieldIdx) / N`.  The `EntryTarget` slice
  (`llList2List(arr, idx - fieldIdx, ...)`) reads the *flat* index, so it must
  be emitted into `elseStmts` **before** the `idx`-rewrite statement.  Compute
  the slice after the divide and any match past entry 0 reads the wrong bounds
  (e.g. ordinal 1 / flat 3 would slice at 1 instead of 3).  The code appends the
  `EntryTarget` block ahead of the `IndexTarget` block for exactly this reason;
  RESULT regression `struct-find-two-target-update` matches at the second entry
  and dual-runs to `26`.

- **Type leak / silent miscompile.**  Both `$struct Person *e` and a plain
  `list e` lower to bare `list`, so once lowering clears
  `VariableDecl.StructName` the generic type checker cannot tell a *mismatched*
  `$struct Widget *e` from the correct `$struct Person *e` -- field accesses on
  `e` would silently read the wrong field offsets.  `checkStructFindBindTypes`
  runs **before** the lowering loop (which is where `lowerStructVarDecl` zeroes
  `StructName`) and rejects an `EntryTarget` declared as a pointer to a struct
  other than the array's element type, and an `IndexTarget` that is not
  `integer`.  ERROR regressions `struct-find-err-entry-target-wrong-struct` and
  `struct-find-err-index-target-not-integer`.

Each re-read of `IndexTarget`/the index temp uses a fresh `Clone()` per call
site (the `flatIdx()` closure), never one shared node reused across slots.
Duplicating a target is safe here, but NOT because "LValues are pure" -- an
LValue can carry an inline-substituted `Expr`, which is the whole point of the
correction in "Before calling `node.Clone()`".  It is safe because
`ExpandStructs` has exactly one call site, in `Translate` (`optimize.go:222`),
ahead of `inlineForced` (:257), so no LValue it sees can carry an overlay yet.

### Braceless printing before `else` exposed a dangling `if` (2026-07-01, closed structurally 2026-07-25)

`If.String` (types.go) used to print a single-statement body braceless.  Its
guard only kept braces when the statement was directly an `*If`, but any
statement that **ends** in an else-less `if` -- a `while`/`for` whose (possibly
nested) body trails off in one, or an `if/else` chain whose final `else` is
open -- captures the outer `else` when the emitted text is reparsed:

```
if (a)
    for (i = 0; i < 2; i++) if (c)   // old printer output
        llOwnerSay("x");
else                                  // SL binds this to if(c)!
    G = 99;
```

Confirmed in live SL (verify-dangling-braced/braceless.lsl: `G=0` vs `G=99`).
It is invisible to the two AST legs of a RESULT test, which execute the tree and
never see how the text reparses.  The leg that does see it is the third one,
`runEmittedLeg` (grammar_test.go): it re-parses the EMITTED text under
`no-optimize` and runs THAT, and every RESULT case runs it.

Originally closed by `elseWouldBind`, an analysis that decided when braces were
needed.  Replaced on 2026-07-25 by `bracedBody` (types.go): every
compound-statement body -- both `if` arms, and the `while`, `for` and `do`
bodies -- is now printed inside braces **unconditionally**, so no analysis has
to be right.  There is no shape a pass can build that reparses to a different
tree, and braces compile to nothing, so the fidelity costs no bytecode.  The
one remaining flat spelling is `else if`, where this `if` has already consumed
the `else` keyword and the nested `if` cannot capture it.

Regression: `test-result-dangling-else`, which carries both an OUTPUT and a
RESULT section.  Both harness paths compare OUTPUT textually and fail on any
difference: `runSimTest` for a case with RESULT, and `runScriptTest`'s
OUTPUT-only path, which reports the mismatch before it ever reaches the
structural `Compare` -- that compare adds a tree diff and cannot pass a case
whose text differs.  What the RESULT section buys is the emitted leg above.

Rule of thumb: a printer must never let the emitted text be grouped
differently from the tree it was printed from.  Braces and parentheses are
free; spend them.

### ReorderDecls separation must respect everything that depends on the init

`reorderBody` (optimize-declreorder.go) may "separate" a blocked
high-frequency declaration: emit a bare decl in the fast-slot header and move
its initializer to an assignment placed **after the entire header**.  Two
confirmed miscompiles (2026-07-01, both under `#pragma reorder-decls`):

- **Dependent header init.**  `integer x = w; integer y = x;` -- separating
  `x` unblocked `y` via the bare decl, so `y` read the implicit zero init
  (`y == 0` instead of `w`).
- **Moved past a side-effecting init.**  `integer x = w + G;
  integer b = bump();` where `bump()` writes global `G` -- the separated
  `x = w + G` ran after `bump()` and saw `G == 100`.

Both are the Reorder sub-pattern of section 1.1 and share one fix: a
candidate with a non-empty `blockedBy` edge list is never separated.  The
dependency graph already encodes exactly the two hazards -- a read of the
candidate by another header init, and (via the side-effect ordering edges,
which pin every Group-B pair containing a side-effecting init) any
side-effecting init that originally ran after the candidate.  Regressions:
`test-result-reorder-sep-blocked` (both cases); the earlier
`test-result-reorder-sep-dep` covers the separated-vs-separated ordering fixed
in the 2026-06-09 review.

### A local's initializer is bound before the local exists (C106)

In SL `integer x = x + 1;` reads the OUTER x -- a global, a parameter or an
enclosing block's local -- and with none it is "Name not defined within
scope".  The grammar used to add the name in a mid-rule action BEFORE parsing
the initializer, so the initializer's x bound to the local itself.  Every pass
then reasoned correctly about the wrong program: the global looked unread and
was deleted, shrink-names emitted `integer l = l + 1;`, auto-inline dropped
the parameter, merge-vars reused the parameter's slot for `a = a + 1`.  The
fix is at the root: the `declaration` rule calls `addIdentifier` in its final
action, after the initializer.  Three places then had to agree with it:

- **Late binding.**  A reference left unbound at parse time is looked up again
  in `BasicChecks`, and by then the lookup finds the declaration it sits in.
  `inOwnDecl` refuses that bind, so `integer q = q + 1;` with no outer q is
  E1005, as in SL.
- **Simulator.**  Evaluating the initializer before `Define` was already right
  on the first pass, but a jump back above the declaration re-ran it against
  the value the previous pass left in the block's scope.  `execBlock` now
  `Forget`s the block's own declarations at or after the label on a jump, so
  the names mean the outer variables again until they re-run.
- **ReorderDecls.**  Its dependency edges are by `Source`, which cannot see
  NAME capture: hoisting `integer x = x + 1;` above `integer y = x;` (both
  reading the global x) makes y's x the local.  An initializer that reads an
  outer variable whose name a header local takes now pins that local below it,
  and neither is separated -- a separated init runs after the whole header,
  where every header name is in scope, so `x = x + 1;` would read the local.

The passes that rename or merge locals (shrink-names, merge-vars, auto-inline's
alpha renaming) work by `Source` and needed nothing once the binding was
right.  What would break it: any pass that MOVES an initializer below its own
declaration or below another local of a name it reads, judged only by
`Source`.  Regressions: `test-scope-initializer`.

### MergeVars and ReorderDecls run last, and the three constraints that fix it there (T20)

Both passes moved from the middle of `Optimize`'s tail to the bottom of it, just
above the re-parse guard and `ShrinkNames`.  The ruling behind the move is about
robustness -- `merge-vars` is a RENAMING pass (it redirects references onto a
shared `__ZZ*` slot), and a renaming pass upstream of nothing is a renaming pass
nothing verifies -- but three ordering constraints decide exactly where "last"
is, and each of them was found by measurement rather than argument.

- **Below the jump-removing passes, which is the point.**  Both passes decline a
  function body when `hasJump()` finds a `Jump` in it.  `Simplify` lowers a
  loop's break label and `JumpToReturn` then converts the jump, so a body whose
  only jump is a `$break` is untouchable from the old position and mergeable
  from the new one.  That is what `TestMergeVarsRunsAfterTheJumpsAreGone` and
  `TestReorderDeclsRunsAfterTheJumpsAreGone` observe: neither can be written as
  a case file, because a case both positions can see gives the same answer at
  both.

- **The two must move TOGETHER.**  `MergeVars` creates declarations (the `__ZZ*`
  slots, prepended at the body top) and moves references onto them;
  `ReorderDecls` sorts the leading declaration run by `Source.Read+Write`.  Run
  MergeVars-then-Reorder and the slot competes for a fast slot on its real
  frequency; run them the other way round and the slot lands in position 1
  whatever its frequency, sorted on pre-merge counts.  Measured: moving
  `MergeVars` alone left the corpus **309 bytes bigger** under
  `-P merge-vars,reorder-decls` (63 of 341 entries differing, +19 on each of the
  fifteen HUD receivers); moving the pair is **byte-for-byte identical** to the
  old order on all 341 entries of both corpora.

- **The follow-up is `CountVars`, not `CheckVars`.**  Something has to recount
  between the two, since a fresh `__ZZ*` slot starts at Read=Write=0 and
  `ReorderDecls` sorts on those counts; at the old position the conditional
  `CheckVars` under `MergeVars` did that job.  It cannot do it here.
  `CheckVars` is not a check: it propagates a write-once constant variable to
  its read sites and elides the declaration -- exactly the transform
  `HoistConstants` exists to run in reverse, since a hoist CREATES a write-once
  constant global so that N read sites can share it.  Any `CheckVars` downstream
  of `HoistConstants` silently un-hoists.  Measured: with a `CheckVars` in this
  position all three `test-hoist-constants` cases lose their `_K_*` global.
  `CountVars` re-establishes the counts and transforms nothing.
  `TestHoistSurvivesTheMergeVarsFollowUp` pins it.

The general rule the third constraint is an instance of: **a pass whose name
begins with `Check` is not necessarily a check.**  Before moving one, read what
it rewrites, not what it is called.

### One question about a block, one implementation of it (T20)

"Does this block declare anything" is the safety test for every transform that
DISCARDS a block's braces -- `FlattenBlocks`' splice, `Simplify`'s unwrap of a
one-statement block, `Optimize1`'s one-level merge.  All three ask
`blockDeclares` (optimize-flatten.go), which looks at the STATEMENTS.

`Optimize1` used to ask it a second way, `len(b.yy.scope.Identifiers) == 0`,
kept deliberately on the grounds that the scope count was the more precise of
the two.  That was backwards in both halves:

- The two disagree when a declaration is ELIDED (its scope entry outlives its
  statement) and when one is INSERTED without a `scope.Add`.  Only the second
  is unsafe, and the scope count is the form that gets it wrong -- it is the one
  that can call a block holding a live `VariableDecl` statement empty, splice it
  into its parent and widen the declaration's scope.  `blockDeclares` cannot.
- Instrumented over the 341 compiling corpus entries the two disagreed on 421 of
  4149 blocks at the `Optimize1` site and 429 of 4039 in `FlattenBlocks`, every
  one of them the elided-declaration case and none the unsafe one.  So the scope
  count was the CONSERVATIVE form, not the precise one, and adopting the helper
  ADDS merges rather than refusing them.

Adopting it is free: byte-identical output on all 341 entries of both corpora,
because `FlattenBlocks` runs immediately after `Optimize1` in both optimize
loops and splices every block the helper clears -- so those 421 blocks were
being merged one pass later anyway, which is also why the change cannot widen a
scope this pipeline did not already widen.  Going the other way was measured
too: teaching `blockDeclares` the scope count instead makes `FlattenBlocks`
refuse those 429 splices, for **+10028 bytes** over the two corpora (80 files).
`TestBlockDeclaresAsksTheStatements` pins the direction.

### A reach mark is only safe to skip where nothing reads it (D1)

`(*Script).Sweep` marks reachable nodes and then makes ONE use of the marks: it
walks the tree for `*Block` nodes and replaces every entry of
`(*Block).Statements` that is unmarked with a `NoStatement`.  Nothing else reads
`reached` in that epoch -- `WalkStates` bumps `s.lexer.reachEpoch` on entry, so
its own marks are a separate set.

That is what licenses the one skip in the pass: the loop over
`s.Globals.Globals` does not call `Sweep` on a `*Const`.  `Sweep` has no `*Const`
arm, so all it ever did to one was `markReached`, and a member of `Globals` is a
child of the `*GlobalList`, never of a `*Block` -- so the mark could not be read
and setting it could not change what the pass concludes.  The point of skipping
is compile time: `Globals` carries the builtin constant table, so the loop is
~317 constants and ~1 of anything else, and `Optimize1` calls `Sweep` once per
iteration.

The trap, and the reason the skip is at the CALL SITE rather than at the top of
`Sweep`: a `$const` is a `Statement`, and it may legally BE a block statement --
`foo() { $const a = 1; ... }`.  That one arrives through `SweepBlock`, is read by
the block scan, and must still be marked; skipping `*Const` inside `Sweep` would
elide it as unreachable code.  It is the same node type in both places and only
the parent tells them apart.  Regressions: `test-grammar` case `const as
statement` and `test-range-opt-interact` both declare a block-local `$const`;
`sweep_const_test.go` asserts both halves directly (it was a case file once;
the Go test is where it lives now).

The general rule: a marking pass may skip a node only where its mark has no
reader, and "no reader" is a property of the node's POSITION, not of its type.

### Substituting a tracked value into the RHS that reads it (S13)

`foldEvalWrite` folds `x OP= e` by evaluating `cur OP e`, where `cur` is the
value `tryFoldChain` says `x` holds at that statement.  `foldSubstSelf` extends
the same reasoning to a plain `x = <expr reading x>`, which is not an exotic
shape: grammar.y desugars the five eLSL-extension compound assignments (`&= |=
^= <<= >>=`) into `x = x <op> e` at parse time while keeping `+= -= *= /= %=`
as compound opcodes, so those five only ever exist in the desugared form.

What makes the substitution valid is that `cur` is a CONSTANT.  Replacing a
read of `x` by a constant cannot observe the store the statement is about to
perform, and cannot be re-ordered wrongly against the other operands -- which
matters, because SL evaluates binary operands right to left and the substituted
expression no longer records that order.

What makes it invalid, and therefore what `foldSubstSelf` refuses:

- **A second write to `x` inside the RHS.**  `x = x | (x = 3)` and `x = x |
  (x++)` have no single value of `x` for the duration of the RHS -- the answer
  depends on operand order -- and eliding the statement would drop the second
  write as well.  Any `assignment` opcode, and any `Prefix`/`Postfix` `++`/`--`,
  bails.
- **Anything that can have an effect.**  A `*Call` is not in the switch, so a
  subtree containing `x` and a call bails.  A subtree NOT containing `x` is
  handed to `constEval` unchanged, which is exactly the treatment it had
  before, so no new expression becomes foldable by being next to `x`.
- **A component access** (`v = v.x + 1`).  The field name is an `LValue` that
  is not a value, and the shape it would leave behind if the surrounding fold
  then failed (`<1,2,3>.x`) is not legal LSL -- see "Field-base substitution
  must stay an lvalue".

Float safety comes from `constEval` rather than from this function: it folds
only when the double-precision result is float32-exact, so the literal that
replaces the chain reads back through the float32 store (D46) unchanged.  The
compound path is the one that has to narrow explicitly, because it deliberately
folds the non-exact cases; this path never sees them.  Regressions:
`test-fold-bitwise-compound` (all four cases), and
`test-struct-bitwise-compound-assign`, which pins the grammar pre-expansion
this fix deliberately did NOT move.

### An elision that can empty its own parent must walk bottom-up (S11)

`ElideEmptyWarnBranches` removes an `if` whose body `CheckWarns` emptied.  Doing
so empties the `if` AROUND it, so the pass creates its own next opportunity --
and it runs once, after the elision fixpoints, so nothing else was going to
clean up after it.  With a `SelfFirst` walk `if (g) if (g) $warn("dep")` left
`if (g) { }` behind: the outer `if` was judged before the inner one had gone.

The fix is the walk order, not a loop.  `DepthFirst` visits children before
parents, and the only node a removal can newly empty is an ANCESTOR of the node
removed -- never a sibling, never one already visited -- so one bottom-up
traversal reaches the same fixpoint that re-running the pass would, in one
traversal instead of one per level of nesting.  The general form: a pass whose
effect propagates strictly UP the tree needs bottom-up order, not iteration; a
pass whose effect can propagate sideways or down needs the fixpoint (see
`ExpandStructs`).

**The rules the walk applies are shared with the optimize loop, and the
side-effect guard belongs to exactly one of them (C72).**  `cleanupIf`
(`optimize-rewrite.go`) is the single place four `if`-shape rules live -- clear
an elided else, flip a `!` condition, invert an emptied then, drop an `if` with
nothing left -- and both `Rewrite` inside the loop and `ElideEmptyWarnBranches`
after it call it.  That is a correctness property, not tidiness: the pass that
runs LAST used to know the smaller set, so what it shipped was output a SECOND
compile changed.  `if (g) X; else $warn(...)` shipped `else { }`, and
`if (g) $warn(...) else $warn(...)` shipped a dead `if (!g) { }` that a second
compile deleted -- both because the else arm returned before reaching the rule
that would have finished the job.  The contract is therefore "apply every rule
that applies", not "apply the first one".

Which rule needs the guard follows from what is left to evaluate the condition:

* **Inverting** (`if (c) ; else X` -> `if (!c) X`) needs NO guard.  The
  condition is still evaluated exactly once and only its VALUE is negated, so
  `if (f()) $warn(...) else X` still calls `f()`.
* **Dropping** (`if (c) ;` -> nothing) DOES, because there is no branch left to
  evaluate the condition for.  A condition with an effect is not deleted: it
  becomes a bare expression statement, so `if (f()) $warn(...)` is `f();` --
  which is also what `Optimize1` makes of the same shape inside the loop, and
  what a second compile made of the `if (f()) { }` this used to emit.

The complement the inversion builds is `complementCondition`'s, not a
synthesized `!` handed to `lowerNotPrefix`.  `!` is integer-only in SL, but that
restricts the SPELLING, not the concept: five of the six non-integer types have
a zero value whose comparison is the complement (`s == ""`, `L == []`,
`f == 0`, `v == <0,0,0>`, `r == ZERO_ROTATION`), and eLSL already emits exactly
those when an author writes `!s`.  `key` is the one refusal: SL's truth for a
key is "a valid non-null UUID" -- measured -- and neither `k == NULL_KEY` nor
`k == ""` expresses it, so `if (k) { } else X` keeps its empty branch.  That is
a size cost, not a correctness one.

Two bails belong to the after-the-loop caller specifically, both about printing
what the loop's own output would have printed:

* A CONSTANT condition is refused.  Complementing one just builds a second
  constant expression for the constant-if folder, and that folder is no longer
  running: `if (<1,2,3>) ; else X` became `if (<1,2,3> == <0,0,0>) X`, which the
  next compile deletes outright.
* The synthesized text is put through the loop's own normalisations --
  `fixNotPrefix` (so `!(a == b)` prints as `a != b`), `unwrapCompound` (so
  `!(f())` is not two spellings of `!f()`), and `mathFloat` (so a vector zero is
  `<0, 0, 0>` and not `<0.0, 0.0, 0.0>`).

Regressions: `test-warn-nested-branch` (the nesting and the side-effecting
condition), `test-warn-else-branch` (all three emptied-branch shapes, the
non-integer complements, and `key` as the boundary), `test-warn`,
`test-warn-elseif-branch`, `test-elide-tail-returns` (`then-return-nonint-cond`,
the in-loop caller of the same complement).

### $NaN is a global read on purpose, and the fold barrier is what keeps it one (C66)

`$NaN` cannot be a literal, because LSL has no NaN literal in any position and
`CheckGlobalInitLiterals` (E3034) refuses a global initializer that holds one --
correctly, since the text SL gets back is a syntax error at exit 0 (T26).  So
`$NaN` lowers to a read of a global elslc declares and assigns at init time
(`nonfinite.go`), where the value never exists at compile time at all.

That only works if the value stays out of the folder's hands, and the folder
would otherwise take it: `constEval` folds `(float)"nan"` to a NaN
`FloatConstant`, and a global whose initializer folds to a constant is not
hoisted -- it is emitted as a global initializer.  So

    float N = (float)"nan";
    float g = N;              // E3034 against g, before this change

is what the naive version of this feature produces.  The synthesized declaration
therefore wraps its initializer in a `NoFold`:

    float __NaN = $no_fold((float)"nan");

`NoFold` is opaque to all six constant evaluators, so `__NaN` never has a
compile-time value, `HoistNonConstGlobalInits` moves the assignment into
`state_entry`, and every read of it survives to runtime.  The cost is real and
accepted: `(string)$NaN` emits a cast rather than the constant `"NaN"`.  Correct
beats small, and here small is also uncompilable.

The `$Inf` half needs none of this and gets none: an infinity HAS a literal
spelling in a global initializer -- an overflowing decimal, re-measured live
2026-08-06 -- so `$Inf` is an ordinary float literal and `FloatConstant.String`
already picks the right spelling for the position.

The standing rule that a FOLD may not produce a non-finite value
(`nonFiniteAsFloat32`, in `optimize-fold.go`, `optimize-floatwide.go`,
`optimize-foldutil.go`) is UNCHANGED by this feature, and the rule that governs
relaxing it is stated under E1 above: each fold needs its OWN in-world
measurement, and exactly one has since been made (S21, `foldFloatBoundary`).
The guards bail to source form, and the source form is what reproduces SL's
runtime behaviour at the operations that can reach an infinity.  `1.0 / 0.0` is
the plain example -- SL throws a Math Error when a float division's divisor is
zero or its result is NaN, so folding it to `Infinity` would delete a crash the
script would really have had.  That one is not a spelling question at all and no
measurement will change it: `evalFloatWide` reports it as a fault, not a value,
so even the relaxed `foldFloatBoundary` leaves it alone.

The second invariant, ordering, is in `nonfinite.go` and is why the declaration
is PREPENDED: `orderHoistedInits` refuses to reorder past a side-effecting
initializer, so a `$NaN` read that was a forward reference would report E3014
against a name the author never wrote.  Regressions:
`test-nonfinite-constants`.

### Complementing a comparison operator needs a 0/1-valued operator pair whose truth tables are complements (C70, C97)

`negateComparison` (`optimize-rewrite.go`) answers one question for
`fixNotPrefix`: which operator makes `(A neg B)` the same as `!(A op B)`, so the
`!` can be deleted.  Its contract is the same VALUE, not merely the same truth,
for every A and B the operand types admit -- `fixNotPrefix` fires wherever a `!`
appears, and `integer d = !(a == b);` is not a condition.

**Ordered comparison with a FLOAT operand: exact, NaN included, because SL is
not IEEE.**  SL's `a >= b` is `!(a < b)` and its `a <= b` is `!(a > b)`.
Measured in SL 2026-12-13 (A-F4): with `n` a NaN, `n >= 1.0`, `n <= 1.0`,
`n >= n` and `n <= n` are all 1, and `n < 1.0` and `n > 1.0` are 0 -- where
IEEE-754 makes all six 0.  So `!(A < B)` IS `A >= B`, by SL's own definition;
`!(A <= B)` is `!!(A > B)`, which as a 0/1 value is `A > B`; and the same for
`>` and `>=`.  All four complements are exact for every float, and the rewrite
applies to them as it does to integers.

That reverses C70, which reasoned from IEEE ("every ordered comparison with a
NaN is false", so `!(n <= 1.0)` is 1 where `n > 1.0` is 0) and restricted the
four to INTEGER operands.  The reasoning was right for IEEE and the premise was
wrong for SL; elslsim and the folder compared the IEEE way too, so nothing
in-house could see it.  Now the folder (`FloatConstant.Binop`, mathBinop's
wide-comparison fold) and elslsim's `floatFloatOp` all compare through
`lslmath.FloatLE` / `FloatGE`, and the rule for any rewrite that touches an
ordered float comparison is: `<` and `>` are false with a NaN, `<=` and `>=`
are true, `==` is false and `!=` true.  The operand swaps ReorderForSpills makes
(`a <= b` -> `b >= a`) are exact under it, as under IEEE.  A rewrite that
derives `<=` or `>=` from `<`, `>` and `==` -- `a < b || a == b` -> `a <= b` --
is NOT: with a NaN the left side is 0 and the right 1.  None exists today.

**`==` on LIST operands.**  A list `==`/`!=` is not a 0/1 boolean (see that
entry in section 3): `==` is true-iff-equal-length but `!=` is the length
DIFFERENCE, so `!(a == b)` is 1 where `a != b` is 3.  Equally true in a
condition, different as a value.  `EQ -> NEQ` is therefore refused for lists.
The reverse direction is kept and is sound: `!(a != b)` is 1 exactly when the
difference is 0, which is what `a == b` returns.

`fixNotPrefix` bails to source form on a refusal -- the `!` simply stays -- and
that costs nothing measurable: the 157 compiling files of the `src.lsl` corpus
emit byte-identical output before and after.  The `!` it leaves is legal LSL
without further lowering, because a comparison's result is INTEGER.

`invertEmptyThen` (C47) reaches this through `fixNotPrefix`: an emptied `$warn`
then-branch over `n <= 1.0` becomes `if (n > 1) else-arm`, which is exact --
with `n` a NaN, `n <= 1.0` is TRUE in SL, so the emptied then-branch is the one
that runs and the else arm does not, and `n > 1` is false.  (Under C70's IEEE
reading this looked like a dropped else arm; it was the IEEE reading that was
wrong.)  C72 widened that pass to non-integer conditions without widening what
arrives here: a non-integer condition is complemented by comparing it against
its type's zero (`complementCondition`) and never becomes a `Prefix`, so
`fixNotPrefix` still sees only the INTEGER conditions it always did.
Regressions: `test-not-compare-nan` (RESULT legs on `$NaN` for all six
operators under `!` and for the emptied-`$warn` route, plus the integer case),
and A-F4's cases in `test-audit-fixes-folds`.

### A dead initializer is retried, and the retry needs every guard the first fold had (C51)

`ElideDeadInits` folds a store into the declaration it kills:

    string b;  b = "";        ->    string b = "";

It used to do that once per declaration, so two dead stores in a row converged
one store per compile -- pass one emitted `string b = "\n "; b = "";` and only
pass two emitted the `string b = "";` pass one owed.  The pass now retries the
same declaration after every successful fold.  Retrying is the right spelling
of the fix rather than "elide the initializer and leave the store" because both
are the same size and folding is what the second compile already did, so the
output is idempotent by construction (`TestSecondCompileIsIdentical`).

**What makes the transform valid.**  Three things, and the retry re-establishes
all three from scratch on the rewritten body -- nothing is carried over from the
previous round:

1. *The discarded initializer is unobservable.*  It is dropped only when
   `hasSideEffect` says no (so `integer a = foo(); a = 6;` keeps the call) and
   only when no read of the variable occurs between the declaration and the
   store.  A pure READ is genuinely unobservable in LSL -- there is no volatile
   storage, and every expression that can FAULT rather than yield a value (a
   call, a division whose divisor may be zero) is already a side effect to
   `hasSideEffect`.  The read test is `VariableStatus`, which sees a read
   wherever it hides: in a call argument, in a condition, and -- the one that is
   easy to forget -- inside the initializer of a LATER declaration, since
   `VariableDecl.variableStatus` forwards to its `Value`.
2. *The store is unconditional and is the first thing to touch the variable.*
   The scan takes the first statement whose `VariableStatus` is not `VIgnored`,
   and folds only if that is `VAssigned` on a body-level `*AStatement` holding a
   `'='` `*Binop` whose `Left` is this variable.  A store under an `if` or at the
   top of a loop body reports `VPartial` and is refused -- the initializer is
   live on the not-taken path and on the zero-trip loop -- and a store nested in
   a block is not an `*AStatement` at this level, so it is refused too.
3. *The RHS may be evaluated at the declaration's position.*  `isTransportable`:
   side-effect free, referencing only variables already in scope at the
   declaration, none of them written between the two points, and no global read
   at all once an intervening statement contained a call (`collectWriteTargets`
   is syntactic and cannot see a write made inside a callee).

The retry adds no fourth condition because it cannot: the initializer sitting
there on round N+1 is one this pass itself transported on round N, so it is
already known side-effect free, and every round deletes a statement, so the loop
is bounded by the body length.

**What would make it invalid.**

* *Running it on a body that contains a `jump`.*  A backward edge re-enters the
  declaration, and an eLSL declaration re-zeroes on every pass (measured
  in-world; it is what makes `TailRecursion` sound), so a store below a label is
  not dead with respect to the initializer the NEXT pass will see.
  `hasJump(body)` opts the whole body out, and it has to stay ahead of the retry
  and not merely ahead of the first fold.
* *Widening the shape test.*  Accepting `VPartial`, or reaching through an `if`
  or loop body to the assignment inside it, silently deletes an initializer that
  a not-taken path still reads.
* *Looking at declarations below the top level of a function or event body.*  The
  pass reasons "this statement runs exactly once, in this order" without a CFG,
  and only a top-level statement of a jump-free body earns that.
* *Unwrapping a `$no_fold` instead of deleting it.*  A dead initializer that is a
  `NoFold` goes away WITH the store, which is DELETION and legitimate -- see "The
  $no_fold barrier is enforced by absence" above.  Moving the guarded child up
  and discarding the wrapper would be a bypass, and `CheckNoFold` reports it
  (E7021).
* A parameter is excluded outright (`Source.IsParameter`): its "initializer" is
  the incoming argument, which is not ours to drop.

Regressions: `test-elide-dead-inits-chain` (the two- and three-store folds, plus
one case per guard above -- each of them goes red under a mutation that removes
exactly that guard), `test-elide-dead-inits`, `test-result-elidedead-dep-call`,
and the `two dead stores in a row` case in `TestSecondCompileIsIdentical`.

## 4. Constancy Checks on Both Sides

Every `HasBinop` implementation in `types.go` (`Vector.Binop`,
`Quaternion.Binop`, `List.Binop`, `IntConstant.Binop`, etc.) folds an
operation between two values.  The fold is **only safe when both
operands are constants** — otherwise the fold drops the non-constant
side's side effects.

For `IntConstant`, `FloatConstant`, `StringConstant` the receiver is
constant by construction, so the check `!isConstant(e)` on the argument
is sufficient.

For composite types (`Vector`, `Quaternion`, `List`) the receiver can be
a literal containing arbitrary expressions: `<fbump(), 0, 0>`,
`[bump()]`.  These need **both** checks:

```go
func (q *Quaternion) Binop(op KeyWord, e Expression) Expression {
    if !isConstant(e) || !isConstant(q) {   // BOTH must be checked
        return nil
    }
    ...
}
```

If you add a new composite literal type that can contain arbitrary
expressions, its `Binop` method needs the same dual check.

## 5. Pragma Respect

Some pragmas tell the optimizer to suppress an otherwise-safe
optimization.  Each must be checked at every relevant elision site,
not just one.

| Pragma / annotation       | What it pins         | Checked via                |
|---------------------------|----------------------|----------------------------|
| `$reference(name)`        | Variable/function declaration **and** its writes | `Source.Referenced`  |
| `$noSideEffect(name)`     | Call may be elided if return unused | `Source.SideEffect == NoSideEffect` |
| `$hasSideEffect(name)`    | Call may not be elided | `Source.SideEffect == HasSideEffect` |
| `#pragma no-elide`        | Disable dead-VARIABLE and dead-global elision.  Unreachable-code removal (`Sweep`, `WalkStates`, `ElideDeadLabels`, `ElideTailReturns`, `ElideDeadInits`) is NOT affected -- the pragma is read at five sites only, in `optimize-vars.go`, `optimize-rewrite.go`, `optimize-fold.go` (x2) and `optimize-math.go` | `s.lexer.pragmas["no-elide"]` |
| `#pragma no-optimize`     | Disable `Optimize()` entirely | `s.lexer.pragmas["no-optimize"]` in `lex.go` |

The audit found `$reference` was honored at the variable-declaration
elision site but **not** at the assignment-LHS-nullify site, so writes
to `$reference`d variables were being dropped silently.  When you add
a new elision rule, grep `Source.Referenced` and add the check to your
new site too.

## 6. Lowering vs Optimization

The pipeline has two phases:

- **`Translate()`** — runs always, even under `no-optimize`.  Lowers
  eLSL constructs that have no direct LSL equivalent (`$switch`, `$range`,
  `$struct`, slicing, `$len`, `$char`, `$inline`).  A bug here breaks
  *every* compile, not just optimized ones.

- **`Optimize()`** — gated by the `no-optimize` pragma.  Iterates
  rewrite passes until fixed point.  A bug here only breaks optimized
  output.

If you find that both `no-optimize` and optimized produce the same
wrong answer in a RESULT test, the bug is in `Translate()` (or in the
simulator).  If only the optimized run is wrong, the bug is in
`Optimize()`.

### 6a. A REQUIRED lowering must never live only in `Optimize()`

If the emitted LSL is *invalid* without a transformation, that
transformation is a lowering, not an optimization — it has to run on the
no-optimize path too.  Four have been lost this way already:

- `$init` block injection (fixed in `583b7a0`): `--noopt` silently
  dropped every `$init` body.
- eLSL's implicit string conversion, `"n=" + count` (2026-07-25): the
  `(string)` cast was materialized only by `CheckUndefined`, which runs
  from `Optimize()`.  `--noopt`, `--pp` and `--std` emitted a bare
  `"n=" + count`, which SL rejects with `Type mismatch`.  The coercion
  lives in `coerceStringConcat`, and `Translate()` reaches it on the
  no-optimize path by calling `CheckUndefined()` there — the same walk,
  run explicitly.  (`--pp` still emits it verbatim by design: it returns
  before `Translate()` and does not type-check.)
- eLSL's `!` on a non-integer operand (2026-08-04, C17/C19): SL's `!` is
  integer-only, measured, and eLSL extends it by comparing the operand
  against its type's zero value — `!s` is emitted as `s == ""`.  That
  comparison was built by `fixNotPrefix`, which runs only from `Rewrite`,
  so `--noopt` printed a bare `!s` and SL answered `Type mismatch`.  The
  required half now lives in `lowerNotPrefix` and `Translate()` calls
  `LowerNotPrefixes()` on the no-optimize path; `fixNotPrefix` keeps the
  two arms that are genuinely optimizations (`!(a < b) -> a >= b`, and
  the double-NOT normalisation for an operand that is *already* legal).

  The same change added `checkUnaryOperand`, which refuses a unary
  operand type SL will not take.  Note the coupling that creates: the
  check runs after the lowering in **both** paths, and it has to, or it
  would refuse the four types the lowering exists to accept.  A new path
  that type-checks before it lowers reintroduces the bug in the opposite
  direction — valid eLSL rejected instead of invalid LSL emitted.
- eLSL's `&&` and `||` on a non-integer operand (2026-08-04, C12): the
  same extension on the binary operators, `s && 1` emitted as
  `(s != "") && 1`, built by `fixBoolBinop` inside `Rewrite`.  This one
  did not merely emit something SL refuses — `CheckUndefined` saw the raw
  operand and refused the *source*, so `--noopt` rejected ordinary eLSL
  that compiles by default, which is the louder failure of the two and
  went unnoticed just as long.  The required half is `lowerBoolBinop`
  and `Translate()` calls `LowerBoolBinops()` on the no-optimize path,
  after `LowerNotPrefixes()` and before `CheckUndefined()`.

When you add anything to `Optimize()`, ask: *is the output still valid,
compilable LSL with this skipped?*  If not, it belongs in `Translate()`.
And note that the answer "the output is fine, it just fails to compile"
is not an exemption: three of the four above were found from the emitted
text and the fourth from a refusal, and they are the same defect.

A differential worth re-running when you touch this pipeline: compile a
corpus with and without `--noopt` and compare *exit status*, not output.
Every disagreement is either a required lowering that is missing from one
path or a diagnostic that only one path can make, and both are worth
knowing about.

Re-run 2026-08-04, after C22, over the whole case suite (2124 inputs, the
`SKIP:` ones excluded) and 415 scripts of the `src.lsl` corpus.  The
corpus diverges nowhere.  Five cases in the suite do, and each is
explained:

| case                                                | verdict | why |
|-----------------------------------------------------|---------|-----|
| `test-edge-review2` E5, a const-propagated `0/0`     | refused by default, accepted by `--noopt` | only const propagation makes the division by zero visible |
| `test-state-checks`, a state change into an undefined state inside dead code | accepted by default, refused by `--noopt` | pinned deliberately: with the optimizer on the code is elided, so it is not in the output to be wrong |
| `test-warn` `error-used-guard-composition`, `$error` | accepted by default, refused by `--noopt` | `$error` is a reachability assertion; E4006 says it cannot work with the optimizer off |
| `test-elide-empty-event`, `%state_entry() { integer x = 1; }` | refused by default, accepted by `--noopt` | the `%` marker only elides under the optimizer, so only there does `default` end up with no handlers (E3024, C18) |
| `test-grammar` `const as statement`, `integer b = -1.0;` | accepted by default, refused by `--noopt` | a fold narrows the integral float literal before the type check sees it -- **CLOSED**, C24 |

The last was the one to look at.  `integer b = 1.0;` compiled by default
and `integer b = 1.5;` did not, because the first folds to an
`IntConstant` before `CheckUndefined` runs and the second cannot: the
verdict depended on the value the author wrote, which is the C13 shape
exactly.  `--noopt` refused both, and `--noopt` was right: SL refuses
both spellings, measured in world 2026-08-04.

Two more of the same family were NOT reachable from the suite and were
found by probe, so re-running the differential alone did not show them:
a type error in a function nobody calls (`g() { integer x = "s"; }`,
C25) and the `~f;` case 6a-bis records below, both elided before
`CheckUndefined` saw them, so both were refused by `--noopt` and accepted
by default.  All three had one cause -- `CheckUndefined` is a conformance
check living inside the optimize loop -- and all three are closed by
`CheckAsWritten`, which is the move C13 made for
`CheckStandardCoercions`.

**Re-run 2026-08-04, after `CheckAsWritten`.**  Same 415 corpus scripts
and the same case suite.  The corpus still diverges nowhere and not one
corpus script changed verdict in either mode (32 fail in both modes,
before and after, and they are the same 32).  The suite is down from five
divergences to four: the `test-grammar` row above is gone, both modes
refuse that line now, and the case has been corrected to
`float b = -1.0;` because SL refuses the line it used to pin.  The four
that remain are the four explained rows, unchanged.

`CheckAsWritten` is an ADDITION to the pipeline, not a move: the loop
keeps its own full `CheckUndefined` walk, because that one also has to
see what `AutoInline` and the other synthesizing passes build, and a
Translate-only check would stop catching those -- the same defect
pointing the other way.  Running the same diagnostics twice is free:
every `Errorf` sets `lex.fatal`, `bailOnFailure` turns that into a bail,
and `lex.optimize()` returns without calling `Optimize` when `Translate`
fails, so when the early walk reports the later one never runs, and when
it does not report there is nothing to report twice.  What the two walks
do NOT share is the two rewrites `CheckUndefined` performs -- the
implicit `(string)` cast and the `_ListIndex` substitution.  Those are
lowerings and belong to the transforming half; performing either from a
conformance check would make the check one of the things it exists to run
ahead of.  The split is `checkUndefinedNode`'s `lower` parameter, and the
body is shared so the two halves cannot drift.

The price of running before the lowerings is exactly the coupling 6a
states in its `!` bullet -- *a new path that type-checks before it lowers
reintroduces the bug in the opposite direction* -- and this is such a
path, so the exemptions are load-bearing rather than defensive.  Three
eLSL extensions look ill-typed until the pass that lowers them has run,
and `CheckAsWritten` must not refuse any of them:

- an unlowered `&&` / `||` operand (`s && 1`), and
- an unlowered string concatenation (`"n=" + count`) -- in ARGUMENT
  position as well, where `Binop.GetType` is the empty `allowedOps` cell
  and the argument reads as `void`, so the message would have been
  ``llOwnerSay parameter `string msg' passed void``, and
- the inner `!` of the `!(!f)` pair, which `lowerNotPrefix` rewrites
  whole into `f != 0`.  This one is not expressible as a type, which is
  why `notPrefixLowered` cannot answer it and `innerNotOfFloat` exists.

Refusing any of the three trades a silent-wrong-output defect for a
rejects-valid-input one, which is the worse of the two.
`test-check-as-written` pins all of them in its `NOT refused` section,
and they are what the corpus run is really testing.

### 6a-bis. A CONFORMANCE check must not live in `Optimize()` either

The mirror image, and it took a separate defect (C13) to notice.  A check
that refuses an eLSL extension under `#pragma standard` can only refuse
what is still in front of it, so anything upstream that erases the
evidence silently turns the refusal off:

- **A fold.**  `if (l || 1)` folds to `1` before `fixBoolBinop` runs, so
  `--std` accepted a list operand of `||` while refusing the identical
  `if (l && 1)`, which folds to nothing.  The verdict depended on which
  constant the author happened to write.
- **Elision.**  A violation inside `if (0)`, or in a function nobody
  calls, is deleted before any part of `Rewrite` runs.  Second Life
  type-checks dead code — measured — so those are refusals SL makes and
  elslc did not.
- **The optimizer not running at all** (C22, 2026-08-04).  The bluntest
  erasure of the three and the easiest to miss, because there is nothing
  clever about it: the duplicate-handler refusal was four lines riding on
  `Optimize1`'s rewriting walk, and `#pragma no-optimize` skips that walk
  whole, so `--noopt` printed two `state_entry` handlers at exit 0 for a
  file SL will not take.  Nothing folded and nothing was elided; the
  check simply was not on the path.  It is `CheckDuplicateEvents` now,
  called from `Translate`.

  This one had *no* reason to be inside the loop — a state's handler list
  is settled by the parse — which is the tell to look for.  A check whose
  answer cannot change during optimization has nothing to gain from
  running there, and everything to lose.

Reordering *within* `Rewrite` fixes neither of the first two: by the time
the pass runs, the branch and the function are already gone.  The check has to run over
the tree as parsed, which is what `CheckStandardCoercions` does from
`Translate()`.  It costs one walk, and only in standard mode.

Both semantic standard-mode refusals were affected — `fixBoolBinop`
(E3018) and `coerceStringConcat` (E3008); of the other 40 `standard()` call
sites, 37 are in `lex.go` and `grammar.y` and fire during the read and the
parse, where nothing has transformed anything yet, so they are
structurally immune, and the last three are `CheckStandardCoercions`' own (its
mode gate and its per-node `Binop` and `Prefix` tests).  If you add a semantic one, put it in
`CheckStandardCoercions` rather than in the pass that performs the
lowering, and leave the pass's own arm as a fallback for nodes
synthesized after `Translate` (`AutoInline` clones callee bodies into the
optimize loop).

The general rule: **a diagnostic that reports on the program the author
wrote must run before the passes that rewrite it.**

One known gap was left here deliberately for a while, and is now CLOSED —
`checkUnaryOperand` ran from `CheckUndefined` inside the loop, so a dead
expression statement (`~f;` with its value discarded) was elided before
the check saw it and was refused under `--noopt` but accepted by default.

The remedy recorded at the time was "run the unary check, and therefore
the `!` lowering it depends on, from `Translate` in every mode", and that
was too small twice over.  It was too small in SCOPE — the gap is wider
than the `~f;` instance it was recorded from, because *every* check
`CheckUndefined` makes is in the same position, and a type-mismatched
initializer in a function nobody calls (C25) and `integer b = 1.0;`
folded past the check (C24) are the same defect.  And it was wrong about
the `!` lowering: running the lowering early is exactly what a
conformance check must not do, because then the check is one of the
passes that rewrites the program.  What the check needs is not the
lowering but knowledge of it — `notPrefixLowered` and `innerNotOfFloat`,
which say which operands a later pass will make legal.

`CheckAsWritten` (2026-08-04) closes all three, and takes the diagnostic
half of `CheckUndefined` with it.  See the end of 6a for what it does and
does not share with the loop's walk, and for the exemptions that are the
price of running first.

### 6a-ter. A pass must not RAISE the diagnostic it can pre-empt

6a-bis is about a check the optimizer erases.  This is the same coupling
seen from the other end: a check the optimizer *outruns*.

`foldConstSlice` type-asserts the constant it is about to slice, because
being constant does not make it the right type.  Three of its four
asserts used to report the failure themselves --

    llList2String("abc", 0)   ->   llList2String called with constant string

-- and being raised from `Rewrite`, which runs before `CheckUndefined` in
the optimize loop, that message was raised *instead of* the parameter-type
diagnostic, never as well as it.  Every `Errorf` is fatal, so whichever
pass speaks first is the only one that speaks.  The author was told about
an internal assertion in a fold rather than that
``llList2String parameter `list src' passed string "abc"`` (U16, deleted
2026-08-04; codes E3019, E3020, E3021 retired).

The rule this leaves is narrower than 6a-bis's and worth stating on its
own: **an optimizer pass may DECLINE a transform for any reason it likes,
but the reason must not be a diagnostic the front end already makes.**  A
failed precondition is `return false`; the emitted source form is always a
correct answer, and the real check gets to report in its own words, in
every mode, at the same position.

The asserts are kept rather than deleted, silent.  They guard a cast, and
declining to fold a shape the code cannot slice is the right answer even
if it becomes reachable again -- which is the other half of the reasoning:
their unreachability rests on `CheckAsWritten` and on how narrow the
`GetType() == 0` exemption in `checkUndefinedNode` stays, and neither is
this function's to promise.  A silent guard is correct under both
outcomes; a raised diagnostic was correct under neither.

### 6a-quater. A check cannot see a node that a SUBSTITUTION has replaced

The third position in the same family, and the one `CheckAsWritten` does
not reach by running early enough — because the node it needs is gone
before `Translate` is over, and what replaced it answers the question
wrongly rather than not at all.

`inlineForced` expands every `$inline` call in `Translate`, well before
`CheckAsWritten` walks.  `autoInlineOne` binds an argument by overlaying
it on the parameter's `*LValue` (`e.Expr = sub`), and `LValue.GetType`
returns the **parameter's declared type**, never the overlay's.  So:

    $inline string g(list l) { return llList2String(l, 0); }
    default { state_entry() { llOwnerSay(g("abc")); } }

`CheckAsWritten` does walk the expansion, and finds
`llList2String(<list l>, 0)` — types agree, nothing to report.  Only the
optimize loop strips the overlay (`Optimize1` in argument position,
`foldConstLValue` for a literal), so the loop's `CheckUndefined` saw
`llList2String("abc", 0)` and refused it, while `--noopt` emitted that
call and exited 0 for a script Second Life will not take (C31, 2026-08-04) —
measured, on that output as emitted:

    llOwnerSay(llList2String("abc", 0));
        (2, 41) : ERROR : Function call mismatches type or number of arguments

The tell is the asymmetry: an ORDINARY call with the same mistake was
refused in both modes all along, because its `*Call` node survives
`Translate` for `CheckAsWritten` to check.  Only the call that *stops
existing* escaped, and it escaped in the mode where nothing later
recreated the evidence.

Note what does NOT fix it.  Running the check earlier is 6a-bis's remedy
and it is already in place; the problem is not order but that the
substitution is lossy to a type query.  Nor is teaching the type checker
to look through `.Expr` the right shape — every check in
`checkUndefinedNode` would need it, each with its own exemptions, to
re-derive a fact the call site knew exactly.

So: **check a call while there still is one.**  `inlinePass` calls
`checkInlineCall` on a forced candidate immediately before
`autoInlineOne` replaces it, and that is `checkUndefinedNode` itself,
shared and unchanged, with `lower=false` for `CheckAsWritten`'s reasons —
`inlineForced` runs ahead of the lowerings too, so the same three
exemptions are the same load-bearing ones here.  The message therefore
names the call the author wrote (``g parameter `list l' passed string
"abc"``) instead of a builtin inside the expanded body, and both modes
now give it.

The general form, for the next pass that consumes a node rather than
rewriting it: **a transform that destroys the only node carrying a fact
owns the check that needs it.**

### 6b. The tree can be right and the emitted text still wrong

`Binop.String()` used to print its operands with no precedence
parentheses.  User-written parentheses survive because the *parser*
creates explicit `CompoundExpression` nodes for them — so the hazard was
confined to Binops **synthesized by a pass**, or to a node whose
operator a pass rewrites in place.

This class is invisible to every existing test: `elslsim` executes the
*tree*, which is correct, so RESULT tests pass.  Only the emitted text
is wrong, and it usually still compiles — it just computes something
else.  Both instances found on 2026-07-25 were confirmed against live
Second Life:

- `x << n -> x * 2^n` (`optimize-math.go`) rewrote the operator in place.
  `<<` binds looser than `+`, `*` binds tighter, so `a + b << 2` emitted
  `a + b * 4`: **32 became 17 in world.**
- `arr[k - 1].X` (`optimize-expand-struct.go`) emitted
  `llList2Integer(arr, 2 * k - 1)` — the wrong element, and for the
  second field an index past the end, where the *write* form makes
  `llListReplaceList` silently APPEND.

**Closed in the printer (2026-07-25).**  Relying on each pass to
remember a guard is what let both instances through, so the guard moved
to the only place that cannot be skipped: `Binop.String` routes both
operands through `operandString`, and `Prefix.String` routes its operand
through `unaryOperand` (`script/precedence.go`).  Whatever a pass
splices wherever, the emitted text now reparses to the tree that printed
it.  `unaryOperand` also parenthesizes a nested `*Prefix`, because `- -a`
would otherwise print `--a` and relex as one decrement token — and
`Space` is empty in space-stripped output, so a separating space cannot be
relied on.

`parenOperand(e, op, isRightOperand)` still exists and does the same job
at the *tree* level, for a pass that wants the parentheses to be a real
`CompoundExpression` node.  It is no longer load-bearing for
correctness.  The precedence table both share mirrors the
`%left`/`%right` block in `grammar.y`; keep the two in step.
Parentheses cost no bytecode, so err toward keeping them.

To catch this class in a test, assert on the `OUTPUT:` section (which
compares emitted text), not just `RESULT:`; better still, re-run
elslc's own output through the simulator.  See
`test_cases/test-emit-precedence` for the two live-SL cases, and
`script/precedence_test.go` for the printer itself — the parser cannot
build a tree that needs the new parentheses (source parentheses become
`CompoundExpression` nodes), so those trees are constructed directly.

### 6c. SL's return check is syntactic

Second Life's compiler rejects a value-returning function whose body can
*syntactically* fall off the end, with `Not all code paths return a
value` — and it does not know that a backward `jump` never falls
through.  `TailRecursion` produces exactly that shape, which made the
whole script **unuploadable** (not merely slower).
`TerminateFallThroughFunctions` appends an unreachable `return <zero>;`
and must run after every elision pass, or the terminator is correctly
identified as dead and swept back out.

The appended return is sound only because it IS unreachable, and that
rests on elslc's own check, `returns()` in `optimize-check.go`, having
refused every function that can really fall off its end (E3006).  So
`returns()` must never count a construct that can be skipped: a
`while` or `for` body runs zero times when the condition starts false,
so it counts only under a constant-true condition, and a loop body
(`do` included) counts only if no `$break` -- a jump to the loop's own
label -- leaves it.  Counting every loop body (G5.4) turned
`while (x) { return 1; }` into a function that silently returned 0.

## 7. Testing — How to Catch These Bugs Before Merge

### 7.1 The RESULT test pattern

The harness at `script/grammar_test.go` (`runSimTest`) runs every RESULT test
**three** times, and all three must produce the same trimmed string in the
RESULT section.  Two are AST legs -- once with `#pragma no-optimize`, once with
default optimizations -- and the third is `runEmittedLeg`, which re-parses what
the optimized run EMITTED (under `no-optimize`, so the question stays "what does
this text mean") and runs that.  The third leg is the only one that can see a
defect living in the printer; the other two hand the same tree to the simulator.

This double-run is your single best safety net.  Any optimization
that produces a different runtime trace than the unoptimized form
fails the test.  Use this:

```
NAME:   short description
INPUT:
    integer G = 0;
    integer bump() { G++; return 5; }
    default {
        state_entry() {
            // exercise the construct you're optimizing
            ...
            llOwnerSay((string)G);   // prove the call count
        }
    }
RESULT:
    expected output
    N                              // expected G value
```

### 7.2 The `bump()` tracer pattern

```go
integer G = 0;
integer bump() { G++; return /* whatever value you need */; }
```

Place `bump()` in the position you suspect the optimizer might drop or
duplicate.  Compare the final `G` value against the expected count.
Variants:

- `string Trace = ""; string mark(string s) { Trace += s; return s; }` —
  proves **order** as well as count.
- `float fbump() { G++; return 1.0; }` — for float contexts where
  integer-typed bump would be promoted away.

### 7.3 OUTPUT tests

When the runtime behaviour is hard to observe via the simulator
(`$reference` is the canonical example: external observers only),
write an OUTPUT test that pins the expected post-optimization LSL
source.  The harness compares it textually.

### 7.4 What to do when the test fails

If your new optimization causes existing RESULT tests to fail, **read
the failing test before changing the test's RESULT line**.  The
test may be exposing a real bug in your optimization, not stale
expected output.  If the test really does describe stale behaviour,
update it but explain in the commit message why.

For OUTPUT tests that broke because the optimizer's output changed
shape (not semantics), update the section by hand: nothing regenerates a case
file.  (An earlier revision of this guide named
`script/generators/genoutput/main.go -force`; no such generator exists, and none
ever did -- `script/generators/` holds `fake`, `generate` and `types`.)  The
harness prints both sides, so the work is reading them:

```
go test ./script/ -tests <case-file-name> -verbose
```

`-tests` narrows the run to one case file and `-verbose` adds the formatted
`Got`/`Want` in addition to the trimmed one-line forms (both flags are declared
in `grammar_test.go`'s `TestMain`).

### 7.5 The emitted-code guard, and what it does and does not check

A compile can feed its own output back in and check it
(`Script.verifyGenerated` and `LSLParse.verify` -> `reparse`,
`script/lslparse.go`).  This is the net under every pass in this file, so it is
worth knowing exactly what it catches -- **and when it runs at all, because it
is opt-in.**

The re-parse runs with `standard` and `no-optimize` (`--pp` is the exception to
both -- see below), and it runs **the parse
plus the whole front end**: `Translate()` and the semantic checks Translate
performs under `no-optimize` -- `CheckUndefined`, `CheckLabels`,
`CheckReturnTypes`, `CheckReturns`, `SetTypes`, `CheckStates`,
`CheckStateAfterCall` and the rest.  That is exactly `elslc --std --noopt` over
the emitted text.  Any error is reported as
`internal error: generated code failed to re-parse: ...`, attributed where
possible to the original source line, and the compile exits 1.

"Where possible" is decided by comparing diagnostics, not by counting them
(T35).  The attribution re-parse reads the emitted text with `#path`/`#line`
directives interleaved, which is not the text elslc emitted, so an error only
that text can produce -- a `#line` inside a newline-delimited `$enum` member
list, say -- is a statement about the annotation and not about the program.  The
attributed errors are used only when they REPRODUCE the un-attributed ones: same
codes, same messages, positions aside.  Otherwise the un-attributed errors stand,
with an `E7043` note saying the position they carry is a generated-text line.
The rule replaced an enumeration of the ways the annotation could hurt itself
(`E6004`/`E6003`), which T35 is the proof was never going to be complete; that
enumeration survives for the narrower thing this rule cannot see, a rejected
directive desynchronising every position after it.

#### `--pp` is checked in its own language, and forces the guard on

Every compile that translates emits standard LSL by construction, which is why
the re-parse forces `standard`.  `#pragma pretty-print` does not translate: its
output is the input, reformatted, and still eLSL.  So under pretty-print the
re-check adopts the ORIGINATING lexer's language instead (`adoptLanguage`) --
`standard` only if the input was compiled under it, plus that lexer's identifier
table -- because judging faithfully printed eLSL as standard LSL reports the
user's own `$len` back as an internal error.  Events are deliberately *not*
adopted there: `adoptEvents` exists because a `$event` declaration cannot appear
in lowered output, whereas under `--pp` it must, so adopting it would hide the
fact that the emitter drops it.

It is checked in its own OPTIMIZATION MODE for the same reason (C86).  The
`no-optimize` the re-parse forces is not a judgement about the program: it is
the rule that the guard must not re-run the optimizer on the optimizer's own
output.  `--pp` emits none -- it returns before Translate -- so the rule has
nothing to say about that text, and forcing the pragma on it re-checked the
user's program in a mode they never compiled in.  eLSL has lowerings that live
in the OPTIMIZER, so that is a difference in what compiles: a `$stencil` whose
`float` argument only becomes well-typed once the fold has run (`E2005: float &&
integer`), and `$error`, which `RejectErrorsNoOpt` refuses outright under the
pragma (`E4006`).  Two corpus scripts failed `--pp` that way while compiling
clean, emitting nothing at all, so the failure was total rather than cosmetic
for them; the `E2005` arm has no corpus witness under the manifest's include
resolution and is pinned only by
`TestReparsePrettyPrintUsesTheInputsOptimization`.
Both the plain re-parse and the attribution re-parse take the same arm --
an attribution is kept only when it REPRODUCES the plain one's diagnostics, so a
mode the plain one did not use is a mode in which it cannot.  The recursion
argument still holds: pragmas are directives and are not emitted, so no `--pp`
text can carry `pretty-print` back in, and the inner compile's own guard takes
the `no-optimize` arm and stops.

Because `--pp` skips Translate, the guard is also the first thing to check the
INPUT at all, so what it finds may be the user's fault rather than elslc's and
nothing at that point can tell which.  Under pretty-print the failure is
therefore reported as `--pp does not type-check its input, so this is a fault in
your script or in elslc; the emitted text does not compile: ...` instead of
`internal error` (T24).  Every translating compile checks the input first, so
there the internal-error wording remains the whole truth.

Pretty-print also **forces the guard on**, which is the one place the opt-in
rule below does not apply.  `--pp` is an explicit, rare, user-invoked operation
whose entire contract is "the output is the input, reformatted"; verification is
not an extra check on top of that, it is the check OF it.  Four eLSL forms used
to corrupt silently at exit 0 -- `$switch` emitted the literal text `Switch
statement was found`, a string slice emitted a comment where an expression
belongs, `$continue` emitted `jump NO_LABEL;`, and `$event` was dropped -- and
`CheckPrettyPrintable` cannot see any of them, being keyed on nodes that print
as nothing.  The false-positive class that motivated opt-in is the one
`adoptLanguage` removes.

#### It is otherwise off unless asked for, and ON in the test suite

`#pragma verify-output` (or `-P verify-output`, or `.pragma += verify-output`)
turns it on; apart from `pretty-print`, nothing else does.  The reason is false positives, not cost: the
guard judges the compiler's output against the front end's rules, and when it is
wrong -- as it was for `$event`, which extends the event namespace for one
compile and is not emitted -- it refuses a program that is perfectly good.  One
such hole was found by a test case; the population of undiscovered ones is
unknown, because the corpora exercise the eLSL features thinly.

**Consequence, stated plainly: an M4-class defect -- emitted code calling a
function that is not there, exit 0 -- ships silently to a user who has not set
the pragma.**  The guard is a debugging aid for them, not a safety net.

Where it remains a safety net is here: **the test binary forces it on for every
compile** (`forceVerify`, set from `TestMain` in `script/grammar_test.go`, flag
`-verify-output`, default true).  So `go test ./...` runs every case file and
every Go test through the guard.  Turn it off only for a timing run or to
isolate a failure -- `go test ./script -verify-output=false`.  If you gate more
work behind the pragma, check the guard still bites: remove `lex.optimize()`
from `recheck` and confirm `TestReparseSemanticChecks` fails.  A gated guard
that never runs and a working guard look identical from a green suite.

#### The asymmetry is a blind spot, and it has shipped a defect (C18)

The suite forces the guard on and the shipping CLI leaves it off.  That is two
different compilers, and for one whole class of bug the suite sees the good
outcome while the user gets the bad one: **elslc emits invalid LSL, the suite
reports `internal error: generated code failed to re-parse` and goes red only if
nothing asserts it -- and the user gets those bytes at exit 0.**

C18 is the worked example.  `default { %state_entry() { } }` printed

    default {
    }

which SL refuses with `(1, 0) : ERROR : Syntax error`.  The re-parse caught it,
so the behaviour was pinned by a test case whose `ERROR:` section read `generated
code failed to re-parse` -- a green suite, a released compiler, and silent bad
output in the field.  The fix was not to change the guard but to write the check
the guard was standing in for (`CheckEmptyStates`, `optimize-states.go`), placed
*before* `verifyGenerated` so the same diagnostic comes out in both
configurations.

The rule that follows: **a test case may not assert `generated code failed to
re-parse` unless its own INPUT contains `#pragma verify-output`.**  Without the
pragma the case is asserting the suite's configuration rather than the
compiler's, and the thing it pins is invisible to every user.
`test-expand-alias-len-andif` did it the right way -- the pragma was in the
INPUT, so `go test -verify-output=false` still exercised it.  The four T26 cases
in `test-global-init-infinity` did not, and were a live instance of the same
blind spot: `float BAD_FLOAT = 1e3000;` emitted `(float)"inf"` at exit 0.

T26 is the third worked example, and it went the same way as the alias case.
The guard was standing in for two different missing pieces, because a global
initializer has no expression grammar in SL: an infinity needed a SPELLING the
grammar admits, which it has -- an overflowing decimal literal, measured in
world -- so `FloatConstant.String` now prints `1e3000` in the global position it
already distinguishes (`emitGlobalInit`); and a NaN, which no literal denotes,
needed the CHECK the guard was standing in for, so `CheckGlobalInitLiterals`
(optimize-check.go, E3034) refuses it at the author's line in every mode.  The
four cases assert OUTPUT now, and no test case in the suite asserts `generated
code failed to re-parse` any more -- which is what the rule above was waiting
on.

C46 then extended that literal to the function-body position, and C71 is the
bill for it.  The bare literal is fine standing alone; it is not fine as the
operand of a unary minus, because `Prefix.String` prints its operator flush
against its operand and `-` `-1e3000` pastes into `--1e3000`, a decrement token.
`float n = -1.0e40; ... -n` -- plain LSL, no pragma -- shipped a script that
neither SL nor elslc's own re-parse would accept, at exit 0, for exactly the
reason this section is about: the guard that would have caught it is on in the
suite and off in the CLI.  The negative infinity therefore prints
`((float)-1e3000)` in a body, the same cast-and-parens form the printer already
mandates for every other negative float; a form that opens with `(` cannot paste
onto anything, and it is a Mono byte cheaper besides.  Global scope is unchanged
and cannot reach the hazard, since a cast is a syntax error there and the
grammar folds a `-` onto a float constant before printing.

The second half of the fix is the general rule the special case belonged to.
`Binop` routes both operand boundaries through `opSep`, which inserts a space
when the bytes would paste; `Prefix` deliberately emits no space at all, so its
only remedy is a paren, and `unaryOperand` now takes one whenever the operator's
last byte would paste onto the operand's first byte.  Its previous rule --
parenthesize a nested `*Prefix` -- was that same predicate written for one
operand shape, and the shape that broke was a different one.  Nothing in the
corpus reaches the general guard today
(`TestUnaryOperandParenthesizesAPastingOperand` in `precedence_test.go` drives
it directly), which is the point: it is there so the NEXT change to a
constant's spelling cannot reintroduce this.

The alias case has since gone the whole way, and is the second worked example of
the paragraph above.  What it pinned was `$alias V = g` renaming two parameters
of one function to the same name: the guard caught the duplicate on re-parse and
blamed the compiler for it.  C36 wrote the check the guard was standing in for
(`checkAliasCollisions`, `optimize-expand.go`), so the collision is now reported
at the `$alias` in every mode, and the case asserts that instead.  The pragma
stays in its INPUT, now pinning that the two agree rather than fight: the guard
has nothing left to complain about once the real diagnostic has fired.

#### What turning it on by default would cost, measured

Measured 2026-08-03 on this Mac, so the next person does not have to guess.

*Cost.*  It is close to a second compile, because it is: one more full front-end
run, including the built-in scope setup, which does not scale with the input.

| input | guard off | guard on |
| --- | --- | --- |
| 1-line script | 10.2 ms | 19.6 ms |
| 1123-line script (`HUD Parser v3.4.4.lsl`) | 31 ms | 52 ms |
| 2245-line script (`Magic Lightboard.lsl`) | 41 ms | 61 ms |
| `go test ./script -count=1` | 52 s | 60-70 s |

That is +50% to +90% of compile time, not the ~6% an older note in `lex.go`
claimed; the perf work that made the passes cheaper made the fixed-cost re-parse
a proportionally larger share, so re-measure before quoting a number.

*False positives -- the actual reason it is opt-in (see cd6ac43).*  419 real
scripts compiled with the guard on and off produced identical results: 302 clean
and 113 with ordinary errors in both, and **zero** re-parse failures either way.
The whole case suite passes with it forced on.  That is evidence, not proof: the
corpus is one author's, and the known false-positive class is eLSL features
judged as standard LSL, which such a corpus exercises thinly.

The cheap half of the cost looks removable -- a 1-line script pays 9.4 ms for a
re-parse of one line, which is nearly all `initScope` populating the builtin
table a second time.  Sharing that between the two runs would make "on by
default" a much easier argument.  Nobody has tried it.

#### It runs BEFORE renaming

`Optimize` calls `verifyGenerated` immediately before `ShrinkNames`, and that
placement is load-bearing rather than incidental.  `shrink-names` renames every
user identifier apart, so a pass that widens a declaration's scope over another
declaration of the same name emits two DIFFERENT names -- and a check on the
final text sees a perfectly legal program.  Right output, wrong reason: M1 was
precisely that bug, and in a script using `shrink-names` the end-of-compile
check would have passed it.  A renaming pass upstream of the guard hides exactly
the errors the guard exists to find.

Only `ShrinkNames` and `ShieldStateChanges` can CHANGE THE TEXT after that
point, which is the property the skip below depends on.  More calls than those
two follow `verifyGenerated` in `Optimize` -- `CheckStates`, `CheckDeprecated`,
`CheckStateAfterCall`, `reparent` and the final `checkTree` -- but none of them
transforms.  `verify` at
the end of `Parse` compares the final text with what `verifyGenerated` checked
and re-checks it only if it changed -- so with `shrink-names` off there is one
front-end run, and when renaming does change the text `ShrinkNames`' own output
is checked too (it has had a collision bug before; `nextLabel` and the forbidden
set above exist because of it).

A failure at the pre-rename site reports and `panic(bail)`s: the passes below it
would be transforming a program already known to be broken, and the resulting
fatal is what stops the end-of-compile check from reporting the same defect
twice.  Attribution is against the live pre-rename tree, which is the only place
the collision still exists.

It did NOT always do that.  Until T4 the re-parse ran `lex.parse()` and nothing
else, so it caught only what a GRAMMAR ACTION reports.  The two miscompiles
found on 2026-07-31 divided precisely on that line: a redeclaration comes from a
grammar action and was caught; an undefined call comes from `CheckUndefined`, a
pass, and shipped at exit 0.  If you are reading an older note that says the
guard covers something, check whether the check is a grammar action or a pass
before believing it.

What it still does NOT check, and must not be relied on for:

- **`Optimize()` does not run on the output.**  Deliberate: the guard checks the
  emitted program with the front end, it does not re-run the machinery under
  test.  A pass that is wrong in a way the front end accepts -- a fold that
  changes a value, an elision that drops a side effect -- is invisible here.
  That is what RESULT dual-run is for.
- **Semantics are not compared.**  The guard asks "is this a legal program",
  never "is it the same program".
- **The event namespace is copied across** (`yyLex.adoptEvents`): `$event`
  extends it for one compile and is not emitted, so without that the guard would
  reject valid output.  Any FUTURE eLSL declaration that adds a name without
  emitting it needs the same treatment, or it will surface as a spurious
  internal error.

### 7.6 The tree guard (`CheckYY`) -- coarse by default, `#pragma verify-tree` for the rest

`verify-output` checks what the compiler EMITS.  `CheckYY` checks the compiler's
own working tree: every node must carry a lexer and a scope.  A node with
neither has no source position (so nothing it reports can be located) and no
symbol table (so a name lookup through it silently finds nothing), and it is the
signature of a pass that built a node from a zero `yySymType`.  Several
downstream guards -- `CheckUndefined`'s `E7012` among them -- exist only because
this one can fire first.

**Where it runs, and why not everywhere.**  It used to run from
`bailOnFailure`, i.e. after every one of the forty-odd passes that defer it.
That was **41% of every whole-tree walk the compiler made** (167,111 of 406,920
over the case corpus).  It now runs from `Script.checkTree` at four coarse
points -- the end of `Translate`, the end of each of `Optimize`'s two
`for s.changed` loops, and once more at the very end of `Optimize`.  A
representative compile fell from 210 whole-tree walks to 133 and
`go test ./script` from 53.3s to 48.5s.

**What the coarse placement gives up is the DIAGNOSTIC, not the detection**, and
this is the whole trade.  A node without a lexer is usually dereferenced by the
NEXT pass along, so the compile dies in a Go nil-pointer panic before the loop's
own check is reached: the reader gets a stack trace naming a pass that had
nothing to do with it.  `TestVerifyTreeDefaultLosesTheDiagnostic` pins that
outcome deliberately, so that nobody "fixes" the panic by quietly putting the
per-pass walk back.

**`#pragma verify-tree` restores it**, and because `bailOnFailure` is deferred
BY the pass, the check can name it:

```
$test functions$:2:2 E7005: Missing lex in *script.IntConstant after (*Script).Rewrite
```

The position is the last preamble import, on every such report -- a node with no
lexer has no position of its own, and `CheckYY` reports through the Script's yy.
It is not useful and it is not new; the node type and the pass name are.

The two recover arms that re-raise a genuine panic print a line telling the user
to do exactly that (`Script.hintVerifyTree`).  A setting nobody can find is a
setting nobody uses.

**The fourth point is the tail of `Optimize`**, and it closes what was a real
gap: roughly thirty calls run after the second loop (`optimize.go`, from the
`WalkStates` that follows it to the final `reparent`), of which at least a dozen
REWRITE -- `WalkStates` twice, `resolveUsedRound`, `ElideEmptyWarnBranches`,
`ElideDeadInits`, `HoistConstants`,
`RewriteListAppends`, `RewriteListLiterals`, `Simplify` and the `JumpToReturn` /
`ElideTailReturns` / `ElideDeadLabels` run that follows it, `UnusedParams`,
`TerminateFallThroughFunctions`, `MergeVars`, `ReorderDecls`, `ShrinkNames`,
`ShieldStateChanges`.  (An
enumeration here goes stale; read the tail of `Optimize`.)  So the loop checks
verify a tree that a dozen passes then rewrite, and until 2026-08-01 the program actually EMITTED was the one part of
the compile the invariant never saw.  `ShrinkNames` is among them and has
produced a name collision before.  The check goes after `reparent`, i.e. last of
everything, and costs one walk per compile (132 -> 133).

Attribution is still what `verify-tree` is for: the fourth point says the tail
broke the tree, not which of the transforming calls listed above did it.

`TestCheckYYRunsOnTheTreeThatGetsEMITTED` pins both halves, and needs both -- the
walk COUNT (`1 + Passes1 + Passes2 + 1`) fails if the call is deleted or
duplicated, but a check placed before the tail passes gives the identical count,
so the ORDER assertion (the last `CheckYY` comes after the last `reparent`) is
what pins the placement.

**The parent half (I17).**  Under `verify-tree` `CheckYY` also checks that
every node's `Parent()` is the node that holds it, on any tree not marked
`needsReparent` (`E7045`; see "A pass that reads Parent() repairs a dirty tree
first").  It is a pointer compare on a walk the check makes anyway.  It is NOT
run at the coarse points of an ordinary compile: a stale parent is a hazard,
usually repaired by the next full reparent before anything reads it, and
refusing a user's script over one would trade a possible miss for a certain
failure.

**The suite forces `verify-tree` on** (TestMain's `-verify-tree` flag, default
true, as `-verify-output` is), since 2026-12-13.  It used not to, on the
argument that the per-pass walks bought nothing `checkTree` did not already
detect.  The parent check changed that: a stale parent is typically repaired
by the next pass's full reparent, so the coarse points never see one, and only
the per-pass check finds the pass that left it.  The cost is about 4.5% of
`go test ./script` wall time (66.7s -> 69.7s, measured 2026-12-13), not the share
of WALKS it is, because most of the suite's time is not the walks.  The cases
that measure or assert the DEFAULT -- the coarse placement, the walk census --
turn it off for themselves (`withoutVerifyTree` in `script/bail_test.go`);
the ones about the fine-grained mode still turn it on explicitly
(`withVerifyTree`), so they stay meaningful under `-verify-tree=false`.

## 8. Common Anti-Patterns

Each of these has been a real bug.  Watch for them in code review.

### 8.1 "Just return false if it doesn't fold"

```go
// BAD: hides the bug
if e := constEval(&Binop{Op: EQ, Left: a, Right: b}); e != nil {
    if ic, ok := e.(*IntConstant); ok && ic.Val == 1 {
        return r  // mark as equal
    }
}
// otherwise leave r alone, default 0
```

The `Quaternion.Binop` EQ fold did exactly this.  When `a` was
`fbump()` and `b` was `0`, `constEval` returned `nil` (not foldable),
so `r` stayed `0` — silently dropping the call.

**Rule:** before any compile-time fold, prove that the inputs you are
about to discard are pure.  Pure means constant, an LValue whose `Expr` is nil
(a bare LValue is NOT automatically pure -- see section 3, item 1), or guarded
by `hasSideEffect` (in optimize) or `structIndexNotTrivial` (in
translate).

### 8.2 "Drop the variable if it's never read"

```go
// BAD: drops side effects in initializer
if t.Value != nil && b.VariableStatus(uid) != VReferenced {
    t.Value = nil          // <-- side effects gone
}
```

`ElideUnusedAssignments` had this bug.  Fix:

```go
if t.Value != nil && b.VariableStatus(uid) != VReferenced && !hasSideEffect(t.Value) {
    t.Value = nil
}
```

Or, better, hoist `t.Value` to a standalone statement so its side
effects still run — `CheckVars` does this for the
"unused-initialized-variable" case.

### 8.3 "Check original size, mutate clone"

```go
body := f.Body.Clone().(*Block)
// ... insert temp declarations into body.Statements ...
if len(f.Body.Statements) == 0 {  // BAD: checks original, drops temps
    return
}
```

`$inline` had this exact bug.  When the body was empty *originally*
but the SE-args pass had prepended temp declarations to the clone, the
shortcut fired and dropped them.

**Rule:** after `Clone()`, never read from the original except to copy
fields that you intentionally do not mutate.

### 8.4 "Drop indices because they're not in the fold"

```go
// BAD: drops parameter[1] and parameter[2] when they have side effects
case "llGetSubString", "llList2List":
    start, _ := getIntConstant(call.Parameters[1])
    stop, _  := getIntConstant(call.Parameters[2])
    if start == 0 && stop == -1 {
        return Replace(call, call.Parameters[0])  // moves param[0]
    }
```

This particular case is safe because `getIntConstant` only succeeds on
IntConstants (pure).  But the **pattern** is dangerous: any time you
drop a parameter that might contain a Call, you have dropped a side
effect.  Always be able to point to the line that proves the dropped
parameter is pure.

### 8.5 "Vector receiver checks constancy of e but not of receiver"

```go
// BAD: this was the actual Quaternion.Binop bug
func (q *Quaternion) Binop(op KeyWord, e Expression) Expression {
    if !isConstant(e) {       // <-- missing the q check
        return nil
    }
    ...
    q.X.(NumericConstant)     // panic if q.X is not constant
}
```

If the receiver type can contain arbitrary expressions (Vector,
Quaternion, List), check **both** sides.

### 8.6 "Inline at use site is the same as evaluating at the call"

```go
// $inline integer wrap(integer x) {
//     mark(2);
//     return x + mark(3);  // <-- x substituted HERE in original
// }
// wrap(mark(1));            // <-- mark(1) supposed to run BEFORE mark(2)
```

Inlining x at the use site reorders mark(1) past mark(2).  Auto-inline
had this bug.  Fix: if the arg has any side effects, **always** create
a temp at the inline-prologue so it evaluates up front, regardless of
useCount.

## 9. The Pre-Commit Checklist

Before submitting any change to the optimizer:

- [ ] **`go test ./script/`** passes.  All RESULT tests run twice
      (optimized + no-optimize); both must match.
- [ ] If you added a `Replace(t, subtree)` or a `Clone()` call, you
      have written or quoted the invariant that justifies it (in
      comments, commit message, or both).
- [ ] If your optimization is in `Translate()` before `CheckSources`
      runs, you used a conservative whitelist — not `hasSideEffect`,
      which underreports while `Call.Source` is still nil.
- [ ] You wrote at least one RESULT test using the `bump()` tracer
      pattern that exercises the new optimization with a side-effecting
      operand.
- [ ] If you added a new `HasBinop`/fold-style method that can take a
      composite literal receiver, you checked `!isConstant(receiver)`
      as well as `!isConstant(e)`.
- [ ] If you added a new elision rule, you `grep`'d for
      `Source.Referenced` and `Source.SideEffect` and added the
      pragma-respect checks to the new site.
- [ ] If you removed an existing optimization, you removed its row
      from `README.md` too.

## 10. Where to Look When Something Breaks

| Symptom                                | First place to look                          |
|----------------------------------------|----------------------------------------------|
| Both `no-optimize` and optimized fail RESULT | `Translate()` passes or simulator       |
| Only optimized fails RESULT            | `Optimize()` main loop                       |
| `Source` field nil, panic in fold      | The pass runs before `CheckSources`          |
| Side effect ran too many times         | A `Clone()` of user expression without guard |
| Side effect did not run                | A `Replace(t, subtree)` where `subtree` does not include the SE branch |
| Float printed as int (`"1"` vs `"1.000000"`) | `mathFloat` / `floatTypeObserved` missed a context |
| Optimized identifier missing definition | `f.Inlined` makes `String()` return `""` — the AST still has the def, only the printer hides it |
| `E7044`, "optimizer loop N did not converge" | A pass sets `s.changed` without making progress, or makes only ONE step of progress per iteration — see below |

### When a fixpoint loop gives up (E7044)

`Optimize`'s two loops run their pass lists until nothing sets `s.changed`, and
stop at `optimizeLoopLimit` (50) iterations.  Hitting the limit is a compiler
defect, and `loopDidNotConverge` refuses the compile rather than emitting.

The refusal is FATAL on purpose, and the reasoning is worth keeping because the
tempting alternative looks safe.  Emitting the tree as it stands at the limit
would be sound if the loop only ever OPTIMIZED -- every pass preserves
semantics, so an under-optimized tree is still the right program.  But part of
what the loop does is REQUIRED LOWERING: `Rewrite`'s `fixNotPrefix` and
`fixBoolBinop` turn eLSL's `!`, `&&` and `||` on non-integer operands into forms
SL accepts, and the no-optimize branch calls `LowerNotPrefixes` /
`LowerBoolBinops` / `LowerCharZero` by hand for exactly that reason (C12, C17,
C19).  A pass can create work for another one -- inlining substitutes a constant
into a callee's `llChar(n)` -- so `s.changed` still being true at the limit means
a lowering may still be outstanding, and emitting then is silent wrong output.

Two shapes reach it, and they want different fixes:

- **Oscillation** -- two passes undoing each other, or a pass that sets
  `s.changed` without changing anything.  Never observed here.
- **Linear convergence** -- a pass that makes one step of progress per
  iteration, so the count scales with the input.  This one is real.  A chain of
  SCALAR globals (`integer vN = v(N-1) + 1; ... integer v0 = 1;`, a documented
  eLSL shape) used to resolve one link per iteration and was refused at 48
  links; that is C64, fixed by section 22, and it converges in 3 iterations at
  any length now.  The LIST form of the same chain, `list LN = L(N-1) + [1];`,
  cost n + 3 iterations and was refused at 48 for the same reason one layer
  down -- the resolver section 22 added had no answer for a list -- and that is
  C79, fixed by section 23, and it converges in 3 iterations at any length too.

No input is known to reach the limit any longer.  Both scripts that used to
were defects, both are fixed, and `TestOptimizeLoopDoesNotConverge` therefore
drives this arm by LOWERING the limit for one compile (`Script.loopLimit`,
`LSLParse.loopLimit`) rather than by a script that fails to converge; see
section 23 for why the coverage of a permanent arm should not depend on a defect
surviving.

Measured headroom, so a report can be judged against it: over the whole
`./script` suite (13457 compiles) the deepest script takes 8 iterations of the
first loop and 4 of the second; over the 984 files of `src.lsl`, 6 and
2.  Anything near 50 is a defect, not a big script.

## 11. When in Doubt

The conservative choice is **always** to refuse the optimization (or
emit an error asking the user to refactor).  Missed optimizations are
visible only as bytecode size; corrupted side effects produce silent
runtime bugs.  A script that runs 10 bytes longer but produces the
correct output is infinitely better than one that runs 10 bytes
shorter and silently drops a function call.

## 12. $used is an unchecked author assertion

`$used(F)` (optimize-used.go) resolves to TRUE/FALSE after the main
optimization loops converge, based on a least-fixpoint liveness where a
branch guarded by `$used(F)` conjuncts does not count as using the
functions it calls until F is live through some other path.  Passes must
treat an unresolved `Used` node as an opaque, pure, NON-constant integer
expression: never fold it, and never skip walking a branch it guards --
until resolution, the guarded code and its callees must stay alive.

The construct itself is an author assertion the compiler cannot check:
`if ($used(F) && cond)` is semantics-preserving only if cond can never be
true in a program that never calls F.  A dual-run (RESULT) test exercising
both the calling and non-calling configuration is the way to validate a
library that uses it.  Under #pragma no-optimize every `$used` resolves to
TRUE in Translate; standard mode rejects the syntax.

## 13. Divide by 0 is an error

Even though the LSL compiler does not complain when dividing by
zero, the optimizer should generate an error when dividing by zero.
The general rule is that if the optimizer detects an operation that
will always cause a runtime error it should flag it as a compile
time error.

## 14. A boolean context is where only truthiness is read

`isBoolContext` (optimize-const.go) is the licence for every rewrite that
preserves *whether* a value is true while changing *what* it is: `n != 0 ->
n`, `0 != n -> n`, `n != m -> n ^ m`, `x || 0 -> x`, and `x && c -> x` for
a non-zero integer constant `c`.  It answers yes for an
`if` / `while` / `do` / `for` condition, the operand of `!`, and either
operand of `&&` or `||`.

Two properties of that list are load-bearing:

- **`&&`/`||` operands qualify unconditionally.**  Those operators yield 0 or
  1 whatever their inputs, so an operand's exact value is never observable no
  matter what encloses the expression.  The check does not need to recurse
  outward.
- **Parentheses are nodes.**  Source parentheses become real
  `CompoundExpression` nodes, so a check that reads only the immediate parent
  reports false for `!(0 || x)` while reporting true for `if (0 || x)` -- the
  `if` parens are statement syntax, not a node.  `isBoolContext` climbs past
  them.

The rewrites are NOT valid in a value context.  `0 || 5` is `1`, not `5`, so
`integer w = x || 0;` must keep its `||`.  This is the whole reason the guard
exists, and it is why the `||` identities are listed separately from `x ^ 0`
and `x | 0`, which hold everywhere because zero really is the identity
element for those operators.

One interaction to keep in mind: `!` is a boolean context, so rewrites fire
underneath it, and `n != m -> n ^ m` firing there strands `fixNotPrefix`,
which turns `!(a != b)` into `a == b` by negating the comparison.  `^` has no
negation, leaving the larger `!(a ^ b)`.  That rewrite therefore declines
when its consumer is a `!` (`consumerIsNot`).

Because LSL's `||` and `&&` do not short-circuit, dropping a constant operand
never loses a side effect: the surviving operand was going to be evaluated
either way.

`x && c -> x` keeps a further condition: the surviving operand must already
be an integer.  A string, list, vector or rotation operand is lowered to a
comparison first, and the rule then applies to that comparison.  A key or
float operand is a type error, and turning `if (k && 1)` into `if (k)` would
turn that error into a script that compiles -- with a different meaning, since
a key's truth in SL is "is a valid UUID".

## 15. Flattening a nested block is safe only when it declares nothing

`FlattenBlocks` (optimize-flatten.go) splices a bare nested block into its
parent statement list.  LSL scopes only declarations and its labels are
function-scoped, so a block that declares nothing cannot capture anything and
the braces carry no meaning -- but a block that DOES declare must be left
alone, or merging its names into the parent scope collides with another
declaration of the same name.

The subtlety that broke the first version: `Block.Statements` holds
`*AStatement` wrappers, not the nodes, so a `st.(*VariableDecl)` test matches
nothing and every declaring block is spliced.  The declaration test has to
unwrap.  The symptom was output that failed to re-parse with "redeclaration
of ...", which is exactly the class of failure a RESULT test cannot see.

Structural braces are not candidates: the pass only considers a block whose
parent is itself a `*Block` and which appears in that parent's statement
list, so a function/event body or an if/while body is never touched.

## 16. Deleting a bare expression statement: three things that are effects

A bare expression statement -- `E;` -- computes a value nothing consumes, so
two rules delete it when `hasSideEffect(E)` is false: `optimize-const.go`'s
`*AStatement` arm inside `Optimize1`, and the statement-elision walk at the
head of `CheckVars` (`optimize-vars.go`).  Everything those rules are allowed
to do rests on that one predicate, so every arm that drops has to ASK it.  One
did not, and two things the predicate did not model were observable (C76).

**Every arm asks.**  `CheckVars` used to carry an `*LValue` arm that dropped
without consulting anything, on the reasoning that a variable read is pure.  It
is not always: inline expansion overlays the caller's ARGUMENT on the
parameter's `*LValue` (`LValue.Expr`, `optimize-autoinline.go`), `LValue.Walk`
descends into it, and `hasSideEffect` can legitimately answer yes.  The arm is
gone; the `default` arm, which asks, handles the case and additionally records
an `--elides` entry the old one never did.  Nothing in the corpus or the suite
changed, and no LSL program reaches it today -- the inliner captures every
side-effecting argument in a temp first -- so this is a safety argument, not a
bug fix.  `statement_drop_test.go` pins the mechanism directly, because a test
written in LSL cannot tell the two compilers apart.

**A runtime fault is an effect.**  `/` and `%` by zero is a MATH ERROR in SL --
for floats as well as integers; only an INFINITE *result* is fine -- and it
stops the script.  Deleting `100 / z;` turns a script that halted into one that
carries on, and everything after that point runs when it should not have.  So
`divMayFault` (`types_util.go`) reports yes for a `/` or `%` whose divisor is
not provably non-zero, `hasSideEffect` folds that in, and the `*Binop` arm in
`CheckVars` -- which otherwise rewrites `a op b;` down to whichever operand
carries an effect, discarding the operator along with the fault -- bails out on
it.  The exemptions are the cases that provably cannot throw: a constant
non-zero divisor, and a `vector` or `rotation` divisor (`v % v` is the cross
product, `v / r` the quaternion quotient).

**Keeping a fault is caution, not a contract (maintainer, 2026-12-18).**  A
script that raises a Math Error has failed: LSL cannot trap one, so nothing the
script does after it can be relied on.  The compiler's promise -- the optimized
script behaves as the unoptimized one -- covers scripts that do not raise one.
So a pass MAY move a possible fault earlier or later, past other effects, or
delete an unused division along with its fault, and a probe showing that is not
a bug to file.  README "A Math Error Is Not Preserved" tells users so.  The
passes here that do keep the fault point are not wrong and need not be
loosened, but a new pass need not copy them.  Two things still hold: a fault
the compiler can PROVE (a constant zero divisor) is a compile error rather than
emitted code (E5), and non-termination, below, is unaffected -- a loop that
never ends is not a Math Error, and a script that hangs may already have done
things the user sees.

Nor is `divMayFault` exact: SL also raises a Math Error when a float division's
RESULT is NaN (D24, measured in world), so `x / 3.0` faults when `x` is NaN even
though its divisor is a non-zero constant.  Under the rule above that does not
matter, and the function is left as it is.

**Provable non-termination is an effect.**  A void function whose body is
`while (TRUE) { }` was pure by every measure the predicate had, so the call was
deleted and the script ran past a point it could never have reached.  A loop
whose condition is a constant true -- or, for `for`, absent -- now answers yes.

So does a loop whose condition is not constant at all but calls nothing
(`loopMaySpin`, CodeReview G2.2.1 / G6.1.2).  `spin(integer x) { while (x) { } }`
was classed pure and `spin(n);` deleted, yet with `x` non-zero it never
returns.  The argument is the same as for a constant true: any loop body
containing an assignment, a declaration, a `break`, `return`, `jump` or a
state change already makes `hasSideEffect` answer yes on that node alone, so
a loop that reaches this test has a body that writes nothing.  A condition
that calls nothing reads only variables, which that body cannot change, so it
is either false on entry (the loop does nothing) or true forever.  A constant
false condition is still effect-free.

The rule stays narrow on purpose.  A condition that CALLS something may see a
new value on its next test, so it is not provably infinite and is left to the
paragraph below.  Widening it to "any loop" would make every pure function
that happens to contain one impure, for nothing.

**What is deliberately NOT modelled, and why.**  A busy-wait --
`spin() { while (llGetTime() < 5.0) { } }` -- is still deleted.  It does
terminate, so it is not the case above; what deleting it removes is a
five-second delay.  eLSL does not treat elapsed time as observable anywhere (a
bare `llGetTime();` is dead too, and `CSENullaryBuiltins` shares clock reads
across a body), and deciding termination in general is not something a
peephole predicate can do.  Recording the decision is the point: this is a
choice, not an oversight, and the boundary is pinned as a case in
`test_cases/test-statement-drop-effects` so it is not re-reported as the defect
above.  If it is ever revisited, the argument to beat is that a delay loop is
a real LSL idiom and SL's event ordering can observe it.

**Blast radius.**  `hasSideEffect` is consulted by CSE, function-purity
classification, write-chain folding and the inliner, so widening it costs
optimization everywhere, not just at the drop sites.  Both widenings above were
measured against all 348 files under the corpus: zero files changed, zero byte
delta.  That is the check to repeat before widening it again.

The audit memo in the project's private memory directory (when present)
tracks audited passes, remaining suspects, and probe techniques.  Reading it
before starting new optimizer work will save you rediscovery.

## 17. Re-entering a declaration re-zeroes it -- measured, not assumed

`TailRecursion` (optimize-tailrec.go) replaces a self-tail-call with parameter
reassignment plus a `jump` to a label at the TOP of the function body.  Every
local declared in that body is therefore re-entered on each pass, and the
rewrite computes what the recursion computed only if an uninitialized local --
`integer acc;` -- is set to its zero value AT ITS DECLARATION each time control
crosses it.  If the slot instead kept what the previous pass left there, a
converted function would differ from the one it replaced, silently, in every
tail-recursive function in the corpus.

Neither elslsim nor elslc can settle that: they share the model, so they agree
with each other whether or not the model is right.  It was measured in the live
world (V14, 2026-08-11).

**SL re-zeroes.**  A hand-written probe with a backward `jump` over
`integer acc;` -- in an event body and in a function body, in the exact shape
the pass emits -- saw `acc == 0` on every pass, and a `string t;` saw `""`.  A
declaration WITH an initializer (`integer acc = 0;`) re-runs its initializer
too, which is the same observable.  The differential confirmed it end to end:

    integer f(integer n) { integer acc; acc = acc * 10 + n;
                           if (n <= 1) return acc; return f(n - 1); }

is 1 if the declaration re-zeroes and 321 if the slot persists.  Compiled with
the rewrite (`@L; ... --n; jump L;`) and with `--noopt` (real recursion), both
emitted scripts returned `f(3) = 1` in world.  elslsim agrees.

So the invariant holds, and it is an invariant of the LANGUAGE, not of this
pass: a declaration is an executable statement whose effect is the store, and
re-entering it re-executes it.  `optimize-continue.go` and any future pass that
jumps backward over a declaration rest on the same fact.  What would invalidate
the rewrite is not the re-zeroing going away, but a pass that HOISTS a
declaration out of the re-entered region -- moving `integer acc;` above the
label would make the slot persist across passes and reintroduce exactly the bug
this measurement rules out.

### A skipped declaration reads the slot

The other half of that fact is what a declaration does when control does NOT
cross it.  A local is a slot of the call.  SL zeroes the slots when a function
or an event handler starts, and a `jump` past `integer q = ...;` leaves `q` as
it was -- zero (NULL for a string, key or list) the first time through, and the
value of the PASS BEFORE in a loop.  Measured (`sl_bench/simdiff`,
`null.probe`, `jump2.probe`, `inline-skip.lsl`):

    integer f(integer n) { if (n & 1) jump skip;
                           integer q = llAbs(n) + 10; @skip; return q; }

called for 0, 1, 2, 3 returns 10, 0, 12, 0, and its body written out in the
loop gives 10, 10, 12, 12.  So a rewrite that makes a body run more than once in
one call changes the answer when the body can skip a declaration and then read
the variable.  Two do that, and both got it wrong:

- **TailRecursion** makes the next call the next pass of a loop.
- **Inlining** at a call site in a loop, or between a label and a later jump
  back to it, does the same to the callee's body.

Both now ask `skippedLocalRead` (optimize-skipped.go) and leave the call a call;
a forced `$inline` is refused with E7004.  Inlining where the call runs once per
call of the enclosing body stays allowed: the slot there is as fresh as the
callee's was.  That answer holds only for the enclosing body as it is, so it is
asked again when THAT body, now holding the skipped declaration, is itself
inlined or tail-converted.

The question is the narrow one -- a label after the declaration in its block,
jumped to from outside those statements, with a read of the variable reachable
from the label, forwards or round a loop or a backward jump -- because the wide
one, "is there a jump past a declaration", is true of every body with an early
return once it has been inlined.  It errs towards yes: names are matched, not
sources, and a store between the label and the read is not looked for.

What would invalidate it: a new pass that turns straight-line code into a loop,
or moves a call into one, without asking.  Moving a declaration INTO the skipped
region, or one variable into another's slot, is the same hazard from the other
side; MergeVars and ReorderDecls decline any body with a jump.  Regression:
`test-inline-skipped-local`; `progfuzz.py --again` makes such programs at random.

## 18. What TailRecursion promises about argument evaluation order

SL evaluates call arguments **left to right** (measured; binary OPERANDS go
right to left, which is a different question).  `TailRecursion` replaces a
self-tail-call with one assignment per parameter, and the order of those
assignments is the order the arguments are evaluated in -- so the pass owes the
script a statement about it.

**The promise.**  Every argument is evaluated exactly once, and in source order
UNLESS every argument of that call is *movable*, in which case the assignments
may be emitted in any order consistent with "no parameter is overwritten while
a later argument still needs it".  Movable is the whitelist in `tailArgMovable`
(optimize-tailrec.go): constants, variable reads, casts, vector/quaternion/list
literals, unary `+ - ! ~`, and non-assigning binary operators whose `/` or `%`
divisor is provably non-zero.  A call of ANY kind, an assignment, a `++`/`--`,
a slice, or a divisor that might be zero disqualifies the whole call, which
then falls back to a temporary per parameter -- evaluated left to right, as
before.  So does a genuine cycle, `f(b, a)`, which has no sequential order at
all.

**Why the whitelist, and not `!hasSideEffect(arg)`.**  Three reasons, and only
the first is the obvious one:

1. *Side-effect-free is not cannot-throw.*  `f(x / y, y / x)` faults in one
   argument or the other depending purely on which runs first, and division by
   zero is a runtime error in SL (section 13).  This particular hole is closed
   today -- C76 taught `hasSideEffect` about `divMayFault`, so it answers YES
   for `x / y` -- but it was closed for dead-statement elimination, by a change
   that had no idea this pass existed, and an ordering guard should not rest on
   that staying true.

2. *`NoSideEffect` is not "the same value whenever you evaluate it".*  `llFrand`,
   `llGetTime` and `llGetPos` are all `NoSideEffect` and all depend on WHEN they
   run; `optimize-cse.go` refuses them for the same reason, in as many words.
   Two of them whose relative order swaps can return each other's values, and
   `llFrand` advances a sequence, which is a write the table does not model.

3. `TailRecursion` is the first pass of iteration 1, before `CheckSideEfects`,
   so section 2 forbids it from calling `hasSideEffect` at all and prescribes
   a conservative whitelist -- which is what this is.

**Why the whitelist is enough.**  Under it an argument reads memory and
computes: it cannot write, cannot call, and cannot fault.  The only writes left
in the emitted sequence are the parameter assignments, and which of those may
precede which is exactly what the topological order decides.  So there is no
observable event left for a reordering to reorder.  That is the whole argument;
it is not "these are probably interchangeable".

**Measured, because the looser rule sounds right and is wrong.**  "At most one
argument with an effect, since one effect cannot be out of order with itself"
would permit reordering a faulting argument past a side-effecting one.  In world
(2026-08-11):

    g(1 / z, bump())   ->  START faultfirst,  then Math Error.  NO "BUMP".
    g(bump(), 1 / z)   ->  START faultsecond, "BUMP", then Math Error.

A fault in an earlier argument stops the script before a later argument runs, so
that swap is observable and the loose rule is refuted.  (Two faulting arguments
are NOT distinguishable from each other -- `g(11 / z, 22 / z)` and
`g(22 / z, 11 / z)` both print exactly `Math Error` -- but that rescues nothing,
because the case above does not involve two faults.)

**What would invalidate this.**  Adding a node type to `tailArgMovable` that can
write, call, fault, or read a clock; or letting the ordering emit anything but a
topological order of the read graph.  The tie-break matters too: Kahn's
algorithm always takes the lowest index still available, which returns SOURCE
ORDER whenever source order is legal -- that is what keeps every call that
needed no reorder byte-identical, and the four-parameter case in
`test-tailrec-shapes` is what stops it degenerating into a reversal.

## 19. Negating a container: the sign of zero is a VALUE, not a spelling

`negateContainer` (types_util.go) folds `-<1,2,3>` and `-<1,2,3,4>` by negating
each component.  It is reached from `constEval`, from `globalEval`, and from
`Rewrite`'s `*Prefix` arm, which is the only position no evaluator is consulted
at -- a negated container nested in a larger, non-constant expression.

**Why it is valid.**  Componentwise is what SL does, measured in world
2026-08-11 with raw LSL (no elslc in the path):

    vector a = -<0.0, 1.0, 2.0>;    (string)a -> <-0.00000, -1.00000, -2.00000>
    vector b = <-0.0, -1.0, -2.0>;  (string)b -> <-0.00000, -1.00000, -2.00000>
    rotation p = -<0.0,1.0,2.0,3.0>;
    (string)p -> <-0.00000, -1.00000, -2.00000, -3.00000>

IEEE negation flips the sign bit and does nothing else, so it introduces no
rounding: a float32-exact component stays float32-exact, and there is no store
to narrow at, because the operand's components already hold the values their
slots hold.  That is why the fold does NOT call `f32Store` -- a store where SL
has none would be the bug, not the safety.

**What would invalidate it.**  Normalising a folded `-0.0` to `0.0`.  Section 3
already says a negative zero must not be narrowed to an integer; this is the
stronger statement that it must not be produced as a positive zero either,
because the sign is observable in two independent ways:

    (string)         signs a component iff it is GENUINELY zero, so -0.0 gives
                     "-0.00000" and -1e-7 gives "0.00000" -- these are two
                     different values and the fold must not conflate them
    llAtan2          the VALUE route, and not a formatting effect: measured in
                     world, llAtan2(-0.0, -1) is -3.141593 where
                     llAtan2(0.0, -1) is 3.141593, so the sign flows into
                     arithmetic and comparison downstream
    llList2CSV       glibc %f, signs every negative -- usable, but a minus here
                     does not prove a genuine negative zero (D6)
    llDumpList2String  ALWAYS strips the sign.  Useless as a probe.
    == , llListFindList  BLIND.  `-0.0 == 0.0` is 1 and
                     `llListFindList([0.0, -0.0], [-0.0])` is 0, so a test that
                     reports through a comparison proves nothing about this.

The practical consequence for the implementation: negate the FLOAT, never the
integer spelling.  `<0,1,2>` holds integer constants, and `-0` as an integer is
`0`, which widens to `+0.0` and loses the sign.  `toFloat` runs first for
exactly that reason, and it is the mutation the tests are written to catch.

**And the guard that has to stay.**  A container with one component that does
not reduce to a number folds to nothing at all.  A PARTLY negated container is
a wrong value, not a missed optimization, and `negateContainer` evaluates its
own components rather than trusting a caller to have pre-filtered -- a version
that trusted the caller had an unreachable, and therefore untestable, guard.

## 20. Negating an INTEGER constant: same node, cheaper spelling (C69)

`Rewrite`'s `*Prefix` arm folds `-<IntConstant>` into one `IntConstant` holding
the negated value.  It sits directly below the `negateContainer` call of section
19 and is deliberately a separate, narrower arm: the container fold is about a
VALUE (the sign of a component zero), this one is about a SPELLING.

**Why it is needed at all.**  `grammar.y`'s `unaryexpression` already performs
this fold on a literal written under the minus, so nothing downstream ever had
to.  It cannot see the shape this arm exists for: a minus over a NAME that
constant propagation replaces with a literal LATER, long after parsing.

    integer remoteChannel = 12345;
    default { state_entry() { llListen(-remoteChannel, "", llGetOwner(), ""); } }

    before:  llListen(-12345, ...)        and a second compile emitted
             llListen(4294954951, ...)    -- a non-idempotence, and the first
                                             compile shipped the DEARER form

**Why it is valid.**  Two claims, both measured, neither assumed:

1.  The two spellings are the same 32-bit integer to SL.  A decimal literal in
    [0, 0xFFFFFFFF] wraps two's-complement in SL's own compiler -- `integer M =
    4294954951;` compiles at GLOBAL scope and prints `-12345` (C50, in world),
    re-confirmed 2026-07-27 -- and `elslc`'s lexer does the same wrap, so the
    emitted text reads back as the value the fold computed.  ("Global overflow
    is a compile error" applies ABOVE 0xFFFFFFFF, which this never emits.)

    The global half was re-measured on review, 2026-08-12, because this fold
    puts the unsigned spelling into a global INITIALIZER, which is a separately
    checked path in SL: `integer d = 4294954951; integer e = 4294967295;
    integer f = 2147483648;` at file scope compile and read back as -12345, -1
    and INT_MIN.  The unsigned components section 19 already emitted in a vector
    literal were measured with them -- `<4294967295, 4294967294, 4294967293>`
    is `<-1, -2, -3>` at global and local scope alike.
2.  The unsigned spelling is one Mono byte CHEAPER, not merely equal.
    `sl_bench/Raw Results.md`, Operators table, 512 copies each, live SL:
    `g = g + 1;` is 5 bytes and `g = g + -1;` is 6.  A positive literal's cost
    does not depend on its magnitude (`bench-gap-huge-const`), so the saving is
    unconditional.  SL's compiler does NOT fold a unary minus over a literal;
    it emits the negation.  That is the same measured byte the neighbouring
    FLOAT rule spends `((float)-x)` to avoid.

INT_MIN is not a special case and must not be given one.  `-INT_MIN` is INT_MIN
in wrapped int32, which is what Mono's unchecked integer arithmetic gives LSL
and what the lexer's own fold gives elslc; `2147483648` is already what elslc
emits for a hand-written `-2147483648`, so the fold introduces no spelling that
was not already shipping.  A guard skipping INT_MIN would only re-open the
non-idempotence for that one value.

**What would invalidate it.**

*   Extending the arm to `FloatConstant`.  The float rule is the OPPOSITE one --
    a negative float is emitted as `((float)-x)` for the same byte -- and
    section 19 explains why the sign of a folded zero is a value there.  An
    integer 0 has no sign to lose; a float 0 does.  This arm must stay
    `*IntConstant`-only.  P1/U1 tried a `FloatConstant` arm here and it moved
    four goldens; section 24 has the measurement and why the scalar fold runs
    before propagation instead.
*   Looking through `$no_fold`.  The arm tests `unwrapExpr(t.Right)`, and
    `unwrapExpr` strips only `CompoundExpression`, so a `*NoFold` operand is not
    an `*IntConstant` and the arm declines.  Reaching past the wrapper -- or
    rebuilding the operand from its child -- would bypass the barrier of section
    3's `$no_fold` entry.
*   A future change to `IntConstant.String()`.  The saving lives entirely in
    that printer emitting `uint32(Val)`.  If it were ever made to print signed,
    this fold would still be value-correct but would buy nothing, and C50 -- the
    refuted proposal to print every negative integer signed -- is the record of
    why it should not be.

## 21. A pass that deletes on another pass's counters (C58)

`Source.Read` / `Source.Write` are maintained by `CheckVars`/`CountVars`, which
run from inside `Optimize`'s two loops.  Any pass that reads them is trusting a
number computed elsewhere, at an unstated time, over a tree that has since been
rewritten.  `UnusedParams` used to be such a pass, and it is the case worth
writing down because its failure is SILENT and produces valid-looking LSL.

**The failure.**  The old test was `param.Source.Read == 1 && param.Source.Write
== 0` -- "only the declaration node itself was ever counted".  The zero value of
a counter satisfies it too, so a parameter nobody has counted is
indistinguishable from a parameter nobody reads, and the two mean opposite
things.  With `CheckVars` gated off, the pass deleted EVERY parameter in every
file and rewrote the call sites to match, which is exactly what makes it silent:
the output has consistent arity and re-parses cleanly, so neither the re-parse
guard nor `verifyGenerated` has anything to object to; only the body still
mentions a name that is no longer declared.  Measured over the 341-entry corpus:
2,651 parameters deleted across 258 scripts (55 across 51 in a correct build),
reported as a size win of 348,877 bytes.

**The fix, and why this remedy and not the other one.**  The obvious alternative
is a `countsValid` flag -- set by `CheckVars`, cleared by anything that rewrites
the tree -- and it fails for the same reason the counters do: it is a global
invariant that every future pass has to remember to maintain, so it moves the
silent-staleness problem up one level rather than removing it.  Instead
`UnusedParams` now derives its own liveness, in `collectBodyUses`, over the one
function body it is about to edit.  That is sound because a parameter's scope IS
that body: there is no other place in the program where a reference to it can
be, so a single walk of the body is not an approximation of the whole-program
answer, it is the whole-program answer.  It is cheap for the same reason -- one
walk per function, in an opt-in pass -- and it is self-contained: no other pass
has to do anything for it to stay correct, and no ordering constraint is added
to `Optimize`.

**What makes the derived answer sound.**

*   It keys on TWO things, the `*Source` a reference was bound to and the
    spelling of the name, and drops a parameter only when neither says the body
    mentions it.  The `Source` pointer is the exact answer, but it is also set
    upstream (`CheckSources`, in `Translate`), so keying on it alone would trade
    one silent dependency for another.  A name match can only ever over-report a
    use, which costs an optimization and never a correct program.
*   A body that only WRITES the parameter counts as a use.  Removing it would
    leave the write with no declaration behind it -- `b = a + 1` where nothing
    declares `b`.
*   A local that shadows the parameter counts as a use, via the name half.  SL
    binds the initializer of `string msg = f(msg)` to the ENCLOSING parameter,
    not to the not-yet-live local, so the body really does read the parameter
    while resolution attributes the read to the local; dropping it would rebind
    the initializer to the uninitialized local.  This is the rule the old
    `paramShadowedByLocal` guard existed for, and the name key subsumes it.
*   A parameter with no `Source` at all is kept.  Name resolution did not reach
    it and this pass is in no position to reason about the binding.
*   It reads no counter and follows no parent pointer, so its answer is a
    property of the tree in front of it rather than of the pass schedule.

The call-site rule is unchanged and is a separate condition: a candidate index
is still abandoned if any call site passes a side-effecting argument there,
because deleting the argument would delete the effect.

**Cost of the change: none, measured.**  Byte-identical output over all 341
corpus entries (12 files differ only in an embedded `__TIME__`), and the same 55
parameters are removed across the same 51 scripts.

**What would invalidate it.**

*   A construct that can reference a parameter from outside its function body.
    LSL has none today; a future one (a closure, a default-argument expression,
    a `$stencil` that splices a body elsewhere) would make the body walk an
    under-approximation, which is the direction that miscompiles.
*   Narrowing the two keys to one.  Either alone is a dependency on a pass that
    ran earlier; the pair is what makes the answer local.
*   Collecting names from more node kinds than the variable-shaped ones
    (`*LValue`, `*Variable`, `*VariableDecl`).  A `*Call` or `*Label` of the same
    name is a different namespace, and folding it in would keep parameters alive
    for no reason -- harmless but pointless.  Collecting from FEWER is the
    dangerous direction.

**The general rule.**  Before a pass reads `Source.Read`, `Source.Write`,
`Source.Refs` or any other cross-pass cache, ask what the ZERO value of that
field would make the pass do.  If the answer is "delete something", the pass
must derive the fact itself or refuse to act; a comment saying `CheckVars` runs
first is not a mechanism.  `test-pragma-gated-passes` and
`script/unusedparams_test.go` pin this one: the tests reach the uncounted state
through `#pragma no-optimize` -- which runs `Translate` and skips `Optimize`,
and so leaves a fully resolved tree on which nothing has counted -- rather than
through a build-time gate, and they assert that precondition before asserting
anything else.

## 22. Resolving a global constant chain in dependency order (C64)

eLSL lets a global initializer name a global declared later in the file
(`README.md`, "Declaration Order"), and when every link of such a chain is a
compile-time constant the chain folds away entirely: 10 links of
`integer vN = v(N-1) + 1;` compile to `llOwnerSay("11")`.

**The defect.**  It folded one LINK per iteration of `Optimize`'s first fixpoint
loop, because the job was split between two passes that alternate.  `CheckVars`'
constant-propagation walk inlines a write-once variable's value at its read
sites, but only once that value is already a literal; `Rewrite` is what turns
the `1 + 1` a previous inline left behind into that literal.  So each trip round
the loop moved the front of the chain by exactly one declaration, the count was
n + 3 for n links, and at 48 links `optimizeLoopLimit` was reached and the
compile REFUSED with E7044 -- for legal, documented input.

**Two facts the filed entry had wrong, and they decided the fix.**  The entry
said the FORWARD-ordered chain converges in 3 iterations regardless of length,
and concluded the ordering was the variable.  Measured, the forward chain costs
n + 3 as well, and an 80-link forward chain was refused too.  Sorting the
globals so a dependency precedes its dependant -- the suggestion on the entry --
therefore would not have fixed anything: a sorted chain IS the forward chain.
It also would have been the more dangerous of the two candidate fixes, because
reordering globals is user-visible: it changes the order initializers run in at
script start, which is sound only if no initializer can observe another's
effects, and it has to be kept from fighting `orderHoistedInits`.

**The fix (`optimize-globalconst.go`).**  Nothing is reordered and no evaluation
order changes.  `globalConstResolver` answers "what constant does this global's
initializer denote", following references to other globals recursively and
memoizing, and `CheckVars`' propagation walk consults it for a global whose
initializer is not yet a literal.  Every link then gets its final value on the
walk's first visit, whatever order the declarations are in, and the loop
converges in 3 iterations for a chain of any length in any order.

**What makes it safe.**

*   It answers only for a global that passes the two guards the propagation
    walk already applies to anything it inlines: `Source.Write == 1`, so the
    initializer is the only store and the variable really does hold that value
    for the whole run, and not `$reference`'d, so nothing outside the script
    observes it.  A global assigned in an event handler fails the first and is
    not a link in any chain (`test-global-const-chain`, "a global written
    elsewhere").
*   The arithmetic is `constEval` -- the same evaluator, on the same tree shape,
    reaching the same answer the old fixpoint reached one iteration later.  This
    is a scheduling change, not a new fold.
*   The substitution happens on a CLONE that is discarded.  A substitution that
    does not reduce cannot leave a form SL would refuse in the emitted tree: the
    `<1,2,3>.x` that substituting a vector global into a component access
    creates -- not valid LSL, a component base must be an addressable variable
    -- either folds inside the copy or is thrown away with it, and the resolver
    answers nil.
*   A FLOAT initializer is narrowed through `foldFloatBoundary`, not left to
    `constEval` alone.  A float variable is a float32 SLOT, so the value the
    runtime holds there is the narrowed one (D46), and `Rewrite`'s
    `*VariableDecl` arm does exactly this to the initializer in the tree.
    Skipping it would propagate an un-narrowed double to the read sites -- a
    value SL never computes and no LSL literal spells.
*   Cycles terminate.  A global is marked busy while it is being evaluated and a
    reference that reaches a busy one answers nil instead of recursing, so
    `integer a = b; integer b = a;` resolves to nothing here and is left to
    `orderHoistedInits` to report as E3015, exactly as before.  `integer a = a +
    1;` is the same mechanism and is not a cycle at all -- it reads the type
    default before the store -- and is hoisted unchanged.
*   Every global is resolved BEFORE the propagation walk starts, not lazily
    during it.  The walk rewrites the initializers it has not reached yet, which
    is the point of it, and an initializer already rewritten from `v0 + 1` to
    `1 + 1` no longer mentions a global at all -- a resolver asked afterwards
    would take its "nothing to resolve" exit and hand back nil.  That is the
    original one-link-per-iteration defect reappearing inside the fix; priming
    up front is what prevents it, and it also makes the answers independent of
    Go map iteration order.

**What would invalidate it.**

*   Relaxing either guard.  A global that is written anywhere else, or one a
    `$reference` pins, does not denote its initializer.
*   Making the resolver substitute into the LIVE tree instead of a copy.  The
    copy is what makes a failed reduction free.
*   Teaching `constEval` to materialize a folded LIST so that list chains
    resolve here too.  That would change the emitted form of ordinary constant
    list expressions, which are currently emitted as `(list)1 + 1 + ...` chains.
    The list chain was fixed WITHOUT touching `constEval`, by asking
    `constListChain` from the resolver's own `LIST` arm; see section 23.
*   Caching the resolver across passes.  It describes one state of a tree that
    the passes around it rewrite; it is built fresh in each `CheckVars` call,
    from the `Read`/`Write` counts `CountVars` has just refreshed (section 21).

**Cost of the change: none, measured.**  Byte-identical stdout, stderr and exit
status over all 440 `MANIFEST.tsv` corpus entries (328 of which compile),
`TestSecondCompileIsIdentical` still passes, and the whole `./script` suite is
green.  `test-global-const-chain` covers the three declaration orders at 50
links each with a `RESULT` dual-run, plus the float, vector-component, mutable
and cycle cases; `TestGlobalConstChainConverges` pins the iteration COUNT, which
a test case cannot see.

## 23. The LIST form of that chain, and the give-up arm's test seam (C79)

Section 22 left the LIST spelling of the same shape unfixed:
`list LN = L(N-1) + [1]; ... list L0 = [1];` still cost one iteration of the
first fixpoint loop per link and a 48-link chain was still REFUSED with E7044 --
again for legal, documented input.  A 6-link one compiled to `llOwnerSay("7")`,
so the machinery reached the right answer; only the schedule was linear.

Measured with the pre-change binary, the cost is n + 3, not the n + 2 both C64
and C79 recorded, so the cliff is at 48 links and not 49: 6 links took 9
iterations, 40 took 43, 47 took exactly 50, and 48 was refused.  Same defect,
one link earlier than filed.

**The filed diagnosis was half right, and the wrong half chose the wrong fix.**
The entry said `constEval` never materializes a folded list -- its `*Binop` arm
keeps an `Int`, `Float`, `String`, `Vector` or `Rotation` and drops everything
else -- so the resolver had nothing to hand the propagation walk.  That is true,
and it is why the chain advanced one link per iteration.  What does NOT follow is
the entry's conclusion that fixing it means teaching `constEval` to fold lists,
and therefore changing what an ordinary constant list expression PRINTS as.  The
resolver is free to use a different evaluator for the one type `constEval` cannot
answer for, and there already is one.

**The fix (`globalConstResolver.eval`, the `LIST` arm).**  For a `LIST`-typed
initializer whose substituted copy is not already a literal, the resolver asks
`constListChain` -- the evaluator that recognizes `(list)a + b + ...` and returns
the `[a, b, ...]` literal it denotes, and the same one `HoistNonConstGlobalInits`
already trusts to decide whether a list-valued global initializer is a
compile-time constant (`optimize-init.go`).  Nothing new is called constant, and
`constEval` is untouched.  Three iterations at 6, 40, 48, 60 and 200 links, all
answering `llOwnerSay("<n+1>")`.

**Why the answer must be a `*List` LITERAL, not the substituted expression.**
This is the load-bearing detail and the reason "just hand the walk the fully
substituted expression" would have been a bug.  `CheckVars` guards against
duplicating a list at many read sites with

    if cList, isList := value.(*List); isList && t.Source.Read != 1 {

so the guard is keyed on the propagated value's TYPE being a list literal.  Hand
back the `[1] + [2] + [3]` Binop chain instead and the guard does not match: the
walk would inline a 50-element list at every one of N read sites, which is a
large size regression and exactly what that guard exists to prevent.  A chain
folds today only because each link is read once; the multi-read case must keep
behaving as a hand-written literal does, and it does because the resolver answers
with the same kind of node.  `test-global-list-chain` pins both halves -- a chain
read once folds to its one site, a chain read three times stays a global.

**Why no emitted form changes.**  `RewriteListLiterals` lowers EVERY list
literal to the `(list)a + b + ...` spelling on the way out, because Mono encodes
that more compactly.  A literal the resolver produced is lowered by the same
pass as a literal the author wrote, so `llList2CSV([1] + [2] + [3])` still emits
`llList2CSV((list)1 + 2 + 3)` and a chain resolved to a 3-element list still
prints as `(list)1 + 2.5 + "x"`.  The question the entry feared -- what a folded
list should PRINT as -- is never asked, because the fold does not reach the
printer by a new route.

**What makes it safe.**  Everything in section 22 applies unchanged: the two
propagation guards (`Write == 1`, not `$reference`'d), substitution on a
discarded clone, busy-marking so a cycle answers nil.  Additionally:

*   `constListChain` answers nil for anything it cannot see through -- an opaque
    operand, a non-constant element, or an element that is itself a list (which
    has no LSL spelling).  A chain that includes, say, a `(key)` cast therefore
    does not resolve, and the pre-C79 path runs for it: unchanged output, and the
    initializer is hoisted as before.  Verified by hand on a mixed
    integer/float/string/key/vector chain -- byte-identical to the pre-change
    binary.
*   Element TYPES survive.  The literal carries the element nodes themselves, so
    `list c = b + ["x"]` over `[1]` and `[2.5]` reaches its read site as
    `[1, 2.5, "x"]` -- checked with a `RESULT` dual-run through the simulator,
    optimized against unoptimized, including `llList2Float` on a wide element.
*   Cycles are type-blind: the busy mark is on the `*Source`, not on the value,
    so `list a = b + [1]; list b = a + [1];` still resolves to nothing and is
    still reported as E3015 by `orderHoistedInits`, and `list a = a + [1];` is
    still hoisted unchanged.  Both are test cases.

**What would invalidate it.**

*   Returning the substituted expression rather than the literal, per above.
*   Loosening `constListChain` to accept a non-constant element, or to flatten a
    nested list.  A list element that is a list has no LSL representation; a
    non-constant element would be a value the resolver has no right to claim.
*   Making `constListChain` normalize the two list spellings in general.  It is
    safe HERE because every element is a constant, so the left-to-right literal
    and the right-to-left `+` chain evaluate to the same list with no side
    effects to reorder.

**The give-up arm's test seam, and why it exists now.**
`TestOptimizeLoopDoesNotConverge` drives `loopDidNotConverge` -- the E7044
refusal -- and it needs a compile that does not converge.  It has now outlived
two of them: the scalar chain (C64) and this list chain (C79).  Both were real
defects, both were fixed, and each fix left the arm covered by nothing until
somebody noticed.  Coverage of a permanent arm should not depend on a defect
staying unfixed, so the limit is now a per-compile value, `Script.loopLimit()`,
which returns `optimizeLoopLimit` unless `LSLParse.loopLimit` was lowered.  The
loop, the script, the diagnostic and the `recover` are all unchanged; only the
budget moves, so the test drives the shipped code path with an ordinary script.

Three things keep that seam honest:

*   The field is UNEXPORTED, so it is a seam for `package script`'s own tests and
    not a knob the CLI or another consumer can reach.  A user cannot lower it,
    and lowering it buys nothing but a refused compile.  It is per-parse rather
    than a package variable so it obeys the same concurrency rule as every other
    `LSLParse` field.
*   The test compiles the SAME script at the shipped limit first and requires it
    to succeed.  Without that control, a change that made every long chain refuse
    would still satisfy the assertions about the diagnostic.
*   `TestOptimizeLoopLimitDefaults` pins the fallback -- a parse with no override,
    and a `Script` with no lexer at all, both allow `optimizeLoopLimit` -- so a
    stray override cannot quietly change how much headroom a real compile gets.
    The reported message is also asserted to quote the limit that was APPLIED,
    not the constant.

**Cost of the change: none, measured.**  Byte-identical stdout, stderr and exit
status over the corpus: all 341 `MANIFEST.tsv` entries that are meant to compile
standalone (the 61 `header` and 38 `include` rows excluded), each with the flags
and working directory its `mode` column names, 330 of which compile.  The one
exception is `HUD/V3.10rc1/Watcher.lsl`, which embeds `__DATE__` and so differs
from ITSELF between two runs of the same binary, one second apart.  The whole
`./script` suite is green.  `test-global-list-chain` covers both declaration
orders at 50 links with `RESULT` dual-runs, plus the emitted-spelling,
multi-read, mutable-global, cycle and self-reference cases;
`TestGlobalConstChainConverges` now pins the iteration count for the list shape
as well as the two scalar ones.

## 24. Moving the parser's unary-minus fold out of the parser (P1/U1)

`grammar.y` used to fold `-` onto an `*IntConstant` / `*FloatConstant` as it
parsed -- in `unaryexpression : '-' expression` and in both
`'(' typename ')' '-' <CONSTANT>` typecast productions -- ungated by
`no-optimize`, so `--noopt` could not show the author `-3`, only the
`4294967293` that `IntConstant.String` gives a negative value.  The parser now
builds the `Prefix` and **`FoldNegatedLiterals`** (optimize-negate.go) folds it,
at the very top of `Translate`, skipped under `no-optimize`.

**Why a once-only pass in `Translate` and not an arm in `Rewrite`.**  This is
the whole design of the unit, and the obvious home is the wrong one.  `Rewrite`
runs inside the optimize loops, which is after constant propagation, and there
two different source shapes have become the same node:

    written literal    `height < -2.5`   the parser folded it    -> ((float)-2.5)
    propagated name    `0.0 + -scale`    the parser never saw it -> -0.5

Both are `Prefix{'-', FloatConstant}` by then, and the settled spelling for them
differs: the first pays a Mono byte for the cast form, the second is a live
negation the printer is entitled to leave alone (C71, whose own test comment
says the printer rather than the folder is where that rule belongs).  Measured
in both directions: an arm in `Rewrite` that folds every float keeps the corpus
byte-identical but moves four `./script` goldens, two of them DEARER; no arm at
all keeps the goldens but changes 76 lines across 29 corpus files.  A pass that
runs where the parser ran sees only the first shape, because the second does not
exist yet -- so both hold, with no golden edited.

`Rewrite` keeps its INTEGER arm (section 20) for the propagated shape, where the
two spellings agree and the unsigned one is a measured byte cheaper.  It must
still stay `*IntConstant`-only.

**Why the top of `Translate` specifically.**  That is where the parser's fold
had already happened, so every later pass and check sees the tree it has always
seen.  It matters concretely: the int->float coercion for a vector component
needs an `IntConstant` to promote, so `<0, 0, -1>` keeps emitting
`((float)-1.0)` rather than leaving an integer component behind.

**Why the relocation is valid at all.**  `constEval` (types_util.go) has always
folded `Prefix{'-', IntConstant|FloatConstant}` recursively, so every consumer
that wants a VALUE rather than a tree kept working unchanged the moment the
parser stopped: `$const`, `$enum`, a stencil formal, a global initializer, and
`HoistNonConstGlobalInits`.  Nothing was written to make that happen; it was
already the path the container fold (section 19) depended on.

**The global initializer needed a second site.**  SL's grammar for a global
initializer admits a literal and a leading minus and nothing else -- no
parenthesis, no arithmetic (measured in live SL, one form per script; `integer g
= -12345;` at file scope reads back as -12345).  A `*Prefix` is not
`isConstant`, so under `no-optimize` the initializer took
`HoistNonConstGlobalInits`' `constEval` arm, came back as `IntConstant{-3}`, and
printed unsigned again -- the symptom removed by the parser and restored one
pass later.  `negatedGlobalLiteral` (optimize-init.go) now lets a leading minus
over a SCALAR literal through unfolded.  Scalars only: a minus over a vector or
a rotation, and a minus on an element of a global list, are separate rows of
that grammar and have not been measured the same way, so they keep folding.
Fixing this in `IntConstant.String()` instead would have reversed C69's measured
byte and is a separate task.

**What it must NOT change, and the bug it uncovered.**  `mathFloat` narrows a
`FloatConstant` to an `IntConstant` when nothing observes the float type, and a
vector or rotation component does not.  It has always refused a NEGATIVE zero
(section 19), but not a POSITIVE zero whose sign is in the PARENT: it narrowed
the operand, and C69's integer arm then folded `-0` to integer 0 with no arm
left to notice.  That is a bug that PREDATES P1/U1 and reproduces on main via a
propagated name (`float z = 0.0; ... <0, 0, -z>`), found by this unit's corpus
byte-identity gate.  `mathFloat` now also refuses a zero sitting directly under
a unary minus, and lets the `*Prefix` arm fold the pair first.

This is the general shape of the hazard the whole of P1 creates, and the one to
look for in every remaining unit: **a pass that pattern-matches a literal now
meets a `Prefix` over one, and a guard keyed on the FOLDED value is not keyed on
the value the author wrote.**

**What would invalidate the relocation.**

*   Moving `FoldNegatedLiterals` later in `Translate`, or into a loop.  Its
    correctness argument is entirely "it runs before anything else has
    rewritten the tree, and before propagation exists".  Run it twice and it is
    still idempotent; run it after propagation and it becomes the `Rewrite` arm
    this section exists to reject.
*   Making it look through `*CompoundExpression`.  It switches on the bare
    `t.Right`, because the parser switched on the bare `$2`; `-(5)` folded only
    because the paren production used to strip parentheses around a numeric
    literal first.  Looking through the wrapper would DISCARD it.  **U2 has now
    decided this, and the answer is to leave it alone**: with the paren preserved
    (section 25), `-(5)` reaches this pass as a minus over a wrapper, declines to
    fold, and `unwrapCompound` plus `Rewrite`'s integer arm produce the same
    bytes one loop later.  Measured: the optimized corpus is byte-identical
    without the unwrap, so the pass has no reason to acquire it.
*   Making it look through `$no_fold`.  A `*NoFold` is not a constant, so the
    barrier holds by construction, exactly as it held against the parser.
*   Widening `negatedGlobalLiteral` past a scalar literal without measuring the
    global-initializer grammar for the shape being added.  `#pragma
    verify-output` CANNOT catch this class: elslc's own front end accepts
    `integer a = (5);` where SL refuses it, so `lslcomp` and a live upload are
    the only oracles.

**Cost of the change, measured.**  Optimized corpus output byte-identical over
all 341 `MANIFEST.tsv` standalone entries, with the 4.3 exit-code profile
unchanged (339/2 optimized, 328/13 unoptimized); the only files that differ are
the twelve that embed a build timestamp and differ from THEMSELVES between two
runs of the same binary.  The `--noopt` output changes on 241 files / 4104 lines,
which is the unit's deliverable: 4943 of the 7092 `42949xxxxx` literals become
signed.

## 25. Keeping the parentheses the author wrote (P1/U2)

`grammar.y`'s `'(' expression ')'` production used to return `$2` unwrapped when
`isNumeric($2)` was non-zero, so `(5)` and `(1.5)` never existed as nodes: the
parenthesis was gone before the AST did, and no printer could recover it.  The
production now always builds a `*CompoundExpression`.

The strip was not a tidy-up, it was scaffolding for the folds above it.
`-(1.5)` and `(integer)((5))` reached the unary-minus and typecast productions
holding a bare literal only because the parens had already been thrown away,
which is why U2 could not land before U1.

**Why the relocation is valid.**  Two destinations already existed and neither
needed a line written:

*   `unwrapCompound` (optimize-rewrite.go), reached from `Rewrite` and therefore
    inside the fixpoint loop, removes a wrapper around any `isConstant` -- and
    around a nested wrapper, an `*LValue` and a `*Call`.  That is strictly MORE
    general than the parser's rule, which only ever stripped around a numeric
    literal.
*   `constEval` recurses through a `*CompoundExpression`, so every consumer that
    wants a VALUE rather than a tree -- `$const`, `$enum`, a stencil formal, a
    global initializer, `HoistNonConstGlobalInits` -- is indifferent to the
    wrapper.  This is the same property that made U1 safe.

**The global initializer is the sharp edge.**  SL's grammar for a global
initializer admits literals, names, aggregates of those and a leading minus, and
NOTHING else -- **not one parenthesis, anywhere in it** (measured in live SL and
re-screened against `lslcomp`, eleven forms, one form per script, because a
file-scope syntax error kills the whole compile and a script holding six probes
tells you only that one of them failed).  So a faithful tree is not free to print
itself at file scope.  What saves it is that a `*CompoundExpression` is not
`isConstant`, so a parenthesised initializer takes
`HoistNonConstGlobalInits`' `constEval` arm and the parens come off there --
which is the arm `negatedGlobalLiteral` (section 24) now sits just ahead of.

`#pragma verify-output`, the re-parse guard the whole test suite runs under,
**cannot catch this class**: elslc's own front end is more permissive than SL and
accepts `integer a = (5);`.  `lslcomp` and a live upload are the only oracles.

**The hazard U1 named, checked for U2.**  A pass that short-circuits on
`isConstant` now meets a `*CompoundExpression`, which fails it.  Two were
flagged; neither breaks.

*   `wrapExpr` (types_util.go) returns `e` unchanged for an `isConstant` and also
    for an `e` that already IS a `*CompoundExpression`, so it cannot double-wrap.
    What changes is only that it now leaves a wrapper standing where it used to
    hand back a bare literal -- one paren, not two.
*   `HoistNonConstGlobalInits` is the destination above, not a casualty.

**One `--noopt` spelling moved at global scope, and the tempting fix is wrong.**
`integer a = -(5);` at file scope now emits `4294967291` where between U1 and U2
it emitted `-5`: `negatedGlobalLiteral` is a shape test on the bare operand, so a
wrapped literal fails it, the initializer takes the `constEval` arm and comes
back as `IntConstant{-5}`, which prints unsigned (section 20).  Both spellings
are legal and mean -5, and no corpus file has the shape.  Do NOT fix it by
widening `negatedGlobalLiteral` to look through the wrapper: that leaves
`Prefix{'-', CompoundExpression{...}}` in the initializer and prints `-(5)`,
which is a syntax error at upload.  The only correct form of that fix is to
STRIP the wrapper and keep the `Prefix`, and it needs the eleven probes re-run.

**What would invalidate the relocation.**

*   Any path that lets a parenthesis reach an emitted global initializer.  This
    is the one rule in P1 that the compiler's own guards cannot check.
*   A new pattern match that assumes an operand is a bare literal because the
    source spelled it as one.  `unwrapExpr` is the tool; the reason
    `FoldNegatedLiterals` deliberately does NOT use it is given in section 24.
*   Removing `unwrapCompound` from `Rewrite`, or moving it out of the fixpoint
    loop: `((5))` needs one iteration per layer.
*   Reintroducing the strip in the parser "for the printer's benefit".  Removing
    a redundant parenthesis is an optimization -- it saves two bytes -- and
    belongs where the optimizations are.

**Cost of the change, measured.**  Optimized corpus output byte-identical over
all 341 `MANIFEST.tsv` standalone entries, with the 4.3 exit-code profile
unchanged (339/2 optimized, 328/13 unoptimized); the only files that differ are
the twelve that embed a build timestamp and differ from THEMSELVES between two
runs of the same binary.  The `--noopt` diff is 3 files / 5 lines, every one of
them a parenthesis around a numeric literal that the author wrote -- `(0.33) /
(float)(n-2)` in two `ExampleHUD` scripts, and `v.y / (panelWidth)` in
`Stage2/hud.elsl` where the `$const` has been substituted but the parens the
author put round its name have not.  Total `(` count across the emitted corpus:
128348 -> 128353 unoptimized, 70547 -> 70547 optimized.  Of the 1689
global-initializer lines emitted under `--noopt`, 11 contain a `(` and all 11 are
inside a string literal, before and after.

---

## 26. A `$const` reference keeps its name (P1/U3)

`grammar.y`'s `lvalue : identifier` production used to call `lookupConst`, which
replaced a `$const` reference with `cloneExpr` of the const's VALUE as it parsed.
The name the author wrote never entered the AST at all, so no printer could
recover it -- which is what hard-blocked P2 (round-trip printing).  The
production now builds an `*LValue` whose `Source` is the `*Const`, via `constRef`
(scope.go), and `lookupConst` is gone.

**The emitted text does not change, in either mode, and that is the point.**  A
`$const` is eLSL: `integer x = A;` with no declaration of `A` is not a program SL
will accept, so substitution is the LOWERING of `$const` and has to happen in
every mode.  `ExpandConst` (optimize-const.go) does it, from `Translate`, which
`--noopt` runs -- so `--noopt` still prints `integer x = 5;`, exactly as before.
What the relocation buys is that the name is in the TREE: `--pp` returns before
`Translate` (lex.go), so the pretty-printer now sees `A` and P2's remaining work
at this node is the DECLARATION only (`Const.String()` still returns "", so
`--pp` is still refused with E4065, unchanged).

**Why the relocation is valid.**  The destination pass already did the whole job,
on every compile, for every mode: `ExpandConst` walks every `*LValue` whose
`Source.Node` is a `*Const` and replaces it with `cloneExpr(v.Value)`.  The
parser's substitution was redundant with it.  Two properties make the switch
safe:

*   **The checks that refuse writing to a constant run AFTER it.**  E3009
    ("cannot assign to a constant") and E3010/E3011 ("cannot increment a
    constant") are keyed on `isLiteralConstant(t.Left)` in `BasicChecks`, which
    runs at optimize.go's `s.BasicChecks()` -- after `s.ExpandConst()` -- so the
    literal is in place by then and the refusals fire on the same inputs.
    Verified: `A = 3;`, `A += 1;` and `A++;` still report E3009/E3010.
*   **The type is carried on the reference.**  `constRef` types the `*LValue`
    from `c.Value.GetType()`, so every parse-time type rule that used to see the
    substituted literal -- `doBinop`'s result type, `checkList`, a typecast, the
    vector productions -- still sees the same type.

**The clone MOVED; it did not become unnecessary.**  `lookupConst` cloned because
handing out the `*Const`'s own `Value` node put one node in several places: it
then had two parents, a `Node` carries one `.parent`, and `reparent()` left stale
pointers that made `Replace()` fail (bbcef29, on a `FloatConstant` ->
`IntConstant` fold inside `<0.0, 0.0, 0.0>`).  Its equivalent was already at the
destination -- `ExpandConst`'s `cloneExpr`, whose own closing comment records the
same bug from the other end -- and `constRef` hands out no piece of the `*Const`
at all, only a reference to it, so there is nothing left here to share.  Do NOT
weaken `cloneExpr`.

Measured rather than argued: `SharedNodes()` (empty for every test case in the
suite already) is asserted empty on the PARSE tree over bbcef29's own shape in
`constnamekept_test.go`, together with a whole-tree count that every node appears
exactly once; and `SharedNodes()` was temporarily wired into `checkTree` and the
entire 341-file corpus compiled in both modes -- 6 checkpoints per optimized
compile, 1 per `--noopt` compile, about 2400 walks -- with zero reports.

**Three consumers run before `ExpandConst` and had to learn to evaluate a
reference.**  This is U1.7's hazard in its largest form: everything that used to
be handed a literal by the parser is now handed a name.  What runs ahead of
`ExpandConst` is `AddNaNGlobal`, `CheckNaNGlobal` (both match by NAME, not by
value), `FoldNegatedLiterals`, `ExpandStencils`, `ExpandAlias`, `ExpandPragmas`
and `ExpandForSimple` -- plus, and this is the larger half, every parse-time
grammar action, because the substitution used to happen AT PARSE TIME.

*   `constEval` (types_util.go) gained an `*LValue` arm that follows
    `Source.Node.(*Const)`.  This is load-bearing: `$const B = A + 1;` and
    `$const C = <A, B, 0>;` work only through it, and so do an `$enum` start
    value (`constEval($7)`), a `$switch` case value, `getIntConstant`,
    `getConstString` and `checkCharZero`, all of which go through `constEval`.
    Without it a chained `$const` is E0008 "consts must be constants".
    **The result is cloned**, for the reason above: `constEval` returns its
    argument unchanged when it is already constant, and callers store what it
    returns in the tree.
*   `isConstExpr` gained the matching arm, following the const and asking about
    its VALUE rather than answering yes on the source kind alone.  Needed for the
    case where `constEval` legitimately declines: `$const E = D;` where `D =
    512.0 / 303.0` has no float32 literal (D46) and the EXPRESSION is what gets
    stored (C52).  Without it, that is E0008 too.
*   `stencilSlotFold` (optimize-stencil.go) derefs a const reference through
    `constDeref`.  `constEval` cannot do this job: it declines exactly the values
    the slot fold exists for -- a component with no float32 literal -- so a
    `$const` bound to a container formal was refused outright.  Three
    `test-stencil-stamping` cases caught this, all in the `--noopt` leg.
*   Two REFUSALS worked by accident and now have to be asked explicitly, because
    both were shape tests that a substituted literal failed and a name passes:
    `plainTarget` (a `$range`/`$egnar`/`$find` target, E3030 -- nothing covered
    it before U3) and the `:=` declaration guard (E3029, covered by
    `test-plain-name-target`, whose header comment said outright that "a name
    that resolves to a CONSTANT yields the constant node").

**`ExpandConst` now iterates.**  A const's stored value may itself hold a const
reference (`$const D = 512.0/303.0; $const E = D + 1.0;`), and a node `Replace`d
into a slot the walk has already dispatched from is never visited -- so one pass
left the inner name standing and the emitted text named a `$const`.  The loop
runs while it substituted anything, capped by `loopLimit`; a `$const` can only
name one declared earlier, so the chain is finite and acyclic.

**`lookupConstComponent` STAYS.**  It is not the same thing: the base of a `.`
must be an lvalue in LSL, so an unfolded `<1,2,3>.x` is a syntax error at upload
(`reference_field_base_substitution`).  A component of a `$const` vector has to
be folded where both the name and the value are in hand, or refused.  Its
"falls through to the ordinary path and its not-a-variable message" arm still
works, because `newLValue`'s `*Const` arm is deliberately UNTOUCHED: E1052 is the
right answer for the callers that resolve an lvalue in a position a `$const`
cannot occupy, and `constRef` is used only in the READ position, which is the one
position where a const name is not a mistake.

**What would invalidate the relocation.**

*   Moving `ExpandConst` later than `CheckCharZero`, `ExpandLen`,
    `ResolveFieldRefs`, `CollectInits` or `BasicChecks`, all of which are written
    on the assumption that a const use is already a literal.  Its place in
    `Translate` is load-bearing in both directions.
*   Gating `ExpandConst` on the optimizer.  It is a LOWERING; under `--noopt` the
    name would reach the output and SL would reject the upload.
*   A new consumer that runs before it and pattern-matches a literal without
    going through `constEval`/`isConstExpr`/`constDeref`.  That is the whole bug
    class of this migration.
*   Returning the `*Const`'s own `Value` node from `constEval`'s or
    `constDeref`'s const arm, or from `ExpandConst`, instead of a clone.
*   Making `isConstant` true for a const reference.  It is the predicate that
    means "is a writable literal", and a reference is not one; E3009 and
    `isLiteralConstant` depend on the distinction.

**Cost of the change, measured.**  Optimized corpus output byte-identical over
all 341 `MANIFEST.tsv` standalone entries, and `--noopt` output byte-identical
too, with the 4.3 exit-code profile unchanged (339/2 optimized, 328/13
unoptimized) and every `.err` file identical in both modes.  The only files that
differ are the twelve that embed a build timestamp and differ from THEMSELVES
between two runs of the same binary -- 24 diff lines in each mode, exactly what a
before-vs-before control run produces.  A `--noopt` diff of zero is the CORRECT
outcome for this unit and not a sign that it did nothing: `ExpandConst` runs in
that mode.  The evidence the unit worked is the tree, in
`constnamekept_test.go`, which fails on all eight of its `$const` rows against
the pre-U3 grammar while its two control rows (a bare literal, an ordinary
variable) pass in both worlds.

One shape not in the corpus DOES change under `--noopt`: an integer `$const` in a
float slot, `$const N = 5; vector d = <N, 2, 3>;`, now emits `<5, 2.0, 3.0>`
where it emitted `<5.0, 2.0, 3.0>`.  The vector production's `toFloat` promoted
the substituted literal at parse time and now meets a name; nothing under
`--noopt` promotes what `ExpandConst` puts back.  It is legal (`lslcomp` accepts
both `<1,2,3>` and `<i,2,3>` for an integer `i`) and the value is identical,
since the component is a float32 slot either way; optimized output is unaffected,
because the promotion the optimizer does is a later pass.  Left as it is rather
than "fixed" in `ExpandConst`, which would put a coercion into a substitution.

## 27. A `$const` and a `$enum` keep the EXPRESSION (P1/U4)

`grammar.y`'s two `assignment` productions (`identifier '=' expression` and
`identifier '?' '=' expression`) ran `constEval` as they parsed and stored only
the VALUE it returned, so the expression the author wrote was gone before the
tree existed: `$const A = 1 + 2;` held an `*IntConstant` 3, `$const N = -3;` held
-3 (printed `4294967293`), `$const T = (integer)"7";` held 7 and
`$const C = llChar(65);` held a one-character string literal.  They now store the
expression, and the `$enum` start-value production stores the start expression it
was given.

The machinery was already there.  `886f4d3` (C52) added the keep-the-expression
FALLBACK, for a constant with no writable literal -- `512.0 / 303.0` has no
float32 literal (D46) and `(key)"abc"` would lose its type as one.  U4 inverts
which is the rule and which the exception.

**The order the two questions are asked in is the whole safety argument.**

    v := $3
    if !isConstExpr(v) {
        if e := constEval(v); e != nil { v = e } else { E0008 }
    }

`isConstExpr` first, and `constEval` only for what it does not RECOGNISE but can
still EVALUATE.  E0008/E0009 therefore fire on exactly the condition they fired
on before -- `!isConstExpr && constEval == nil`, the same conjunction, evaluated
in the other order -- so nothing that used to be stored as a value is newly
refused and nothing that used to be refused is newly admitted.  The discrepancy
set between the two predicates (a `'.'` component `*Binop`, a `*VariableDecl`
overlay, a `*Prefix '!'`) keeps its old behaviour by construction rather than by
inspection.  `newConst`'s own `isConstExpr` guard (E3022) is unaffected for the
same reason: what it is handed either satisfies `isConstExpr` or is a `constEval`
result, and every `constEval` result satisfies it.

**`$enum` keeps only the START expression, and that is not a shortfall.**  The
derived names have no expression to keep -- the author wrote a bare name, and
`start + i` is a synthesis, not a transcription -- so they stay synthesized
`*IntConstant`s.  The start is still EVALUATED, because the others are derived
from it and because E0010 ("enums must be constant integers") is a real
requirement: an enum's value has to be a number by the time anything uses it.  On
the E0010 path the synthesized literal STANDS and the expression is not stored,
which is deliberate: storing a float or a variable reference as the first value
would mistype the const and draw E3022 on top of an initializer already refused.

**`constShape` is the evaluate-on-demand half, and it is not optional.**  A
consumer whose answer is a KIND rather than a value cannot read `c.Value`
directly any more:

*   `newLValue`'s `*Const` arm (scope.go) admits a const list or string as a
    slice base by switching on the node type;
*   the slice-type resolution (types_util.go) sets `kind = LIST`/`STRING` the
    same way;
*   `lookupConstComponent` (scope.go) reads `.x`/`.y`/`.z`/`.s` out of a `*Vector`
    or `*Quaternion` value.

All three used to be handed a literal by the parser's `constEval`.  Measured, not
assumed: with the three call sites reading `c.Value` again,
`$const L1 = L0; ... L1[1]`, `$const T = "ab" + "cd"; ... T[0]` and
`$const V1 = V0; ... V1.y` all become **E1052 "not a variable"** for consts that
are perfectly usable -- in the DEFAULT mode as well as under `--noopt`.  Nothing
in the 341-file corpus exercises those three shapes, so the corpus run would not
have caught it; the enumeration did.  `test-noopt-faithful` now covers all three.

One shape `constShape` does NOT rescue, and this is pre-existing rather than U4's:
`constEval`'s `*Binop` arm accepts only `*IntConstant`, `*FloatConstant`,
`*StringConstant`, `*Vector` and `*Quaternion` as a folded result -- there is no
`*List` arm -- so a list-valued constant `*Binop` has no value in any mode, and
`$const L = [1, 2] + [3]; ... L[1]` is `E7039`/`E1052` under `--noopt` both before
and after this unit.  Verified identical, byte for byte, against the pre-U4
binary.  It wants its own task if anyone cares; it is not a P1 regression.

`constShape` falls back to the stored expression when `constEval` declines, which
is what keeps the D46 case usable: `$const B = <210.0/255.0, 1.0, 1.0>;` has a
component with no float32 literal, `constEval` refuses the whole vector, and
`lookupConstComponent` evaluates the component itself through `evalFloatWide`.
`constShape` does NOT clone, because every caller inspects and none stores; a
caller that stores must clone, which is what `cloneExpr` in `ExpandConst` and
`constDeref` do.

**Why the relocation is valid.**  Same destination as U3: `ExpandConst`
substitutes and `constEval` evaluates for whoever wants a value.  Three
properties carry it:

*   **The substitution is unchanged.**  `ExpandConst` already replaced a const
    reference with `cloneExpr(v.Value)` and did not care what `Value` was; the
    C52 fallback had been putting expressions there since 2026-08-05.  Its
    fixpoint (U3) is what makes a chain of stored expressions terminate, and it
    stops being edge-case insurance here: `$const B = A + 1;` is the ordinary
    shape now.
*   **The type is still carried.**  `Const.GetType()` is `c.Value.GetType()` and
    `constRef` types every reference from it.  `Binop.GetType` (through
    `allowedOps`), `Prefix.GetType`, `CompoundExpression.GetType`,
    `Typecast.GetType` and `Call.GetType` all answer for the stored expression,
    so no reference is retyped.
*   **Optimized output is unchanged because `doBinop` still folds.**  In the
    default mode a binary operator is folded as the tree is built (P1 item 2, unit
    U7), so `1 + 2` reaches the `$const` production already folded and U4 cannot
    unfold it.  What U4 does change in BOTH modes -- a `*Prefix`, a
    `*CompoundExpression`, a `*Typecast`, a container component, a const
    reference, a foldable `llChar`/`llOrd` call -- is folded again by the
    optimizer, at the same place and to the same bytes.

**What would invalidate it.**

*   Reversing the isConstExpr-then-constEval order, or asking only one of them.
    Either changes which initializers are refused.
*   Storing the `$enum` start expression when `constEval` did not yield an
    `*IntConstant`.  The diagnostic is right; the storage must not launder it.
*   A new consumer that switches on the KIND of a `*Const`'s value without going
    through `constShape` -- or one that stores what `constShape` returns without
    cloning it.
*   Adding a coercion inside `ExpandConst` to tidy the `<5, 2.0, 3.0>` spelling
    (see 26): the place for an int->float slot promotion is a pass, not a
    substitution.
*   Gating any of this on the optimizer.  `ExpandConst` is the lowering of
    `$const` and runs in every mode; `constShape` answers a parse-time question
    and has no mode.

**Cost of the change, measured.**  Optimized corpus output byte-identical over all
341 `MANIFEST.tsv` standalone entries: the same twelve files differ as a
before-vs-before control run of one binary produces, 24 lines, every one of them
an embedded build timestamp.  Exit-code profile unchanged in both modes (339/2
optimized, 328/13 unoptimized) and every `.err` file identical.

`--noopt` output changes on **211 files, 2195 hunks, 5158 lines** -- and every
hunk is a `c`, with no insertion, no deletion and not one file's line count
changed, so nothing was hoisted, dropped or added.  562 distinct changed line
pairs, all of them one const's initializer arriving as itself:

    llMessageLinked(4294967292, ...)  ->  llMessageLinked(-4, ...)
    if (... > 86400)                  ->  if (... > 60 * 60 * 24)
    currentState | 512                ->  currentState | 1 << 9
    llLinksetDataWrite("MBDaccess",   ->  llLinksetDataWrite("" + "MBD" + "access",
    return <((float)-200.0), ...>     ->  return <-200.0, ...>
    v == <((float)-1.0), ...>         ->  v == <-1, -1, -1>
    return "<0x01>";                  ->  return llChar(1);

Two rows there are worth naming.  The last is `const noMatch = llChar(1);`
(`src.elsl/Magic/Include/lib.h`): before U4 the parser folded the call and the
printer emitted a string literal holding a RAW 0x01 byte -- which elslc's own
W9205 lint exists to complain about -- and the faithful form does not.  The
`<-1, -1, -1>` row is section 26's `<5, 2.0, 3.0>` spelling again, an integer
const component in a float32 slot; `lslcomp` accepts it at global and local scope
and the value is identical.

Semantic equivalence was checked rather than argued: each of the 211 changed
`--noopt` outputs was re-compiled through the optimizer from both the before and
the after text, and the results are byte-identical except for the timestamps and
for W9205's count of raw control bytes (which is lower in the after text, being
the improvement above).  The whole `--noopt` corpus was also run with
`#pragma verify-output` -- the re-parse guard -- in both directions: 328/13 either
way, no new diagnostic, which is what proves the printer parenthesises a
substituted expression correctly (`(string)(512.0 / 303.0)`, `("a" + "b") + x`).

Only TWO global initializers in the corpus changed, `integer DataBasePrim = -1;`
and `integer displayPrim = -4;`, both from `4294967xxx`.  Section 1.3's eleven
probes were re-run through `lslcomp` and reproduce exactly, and the two new shapes
plus `<5, 2.0, 3.0>` and `<-1, -1, -1>` at global scope are accepted; U1 measured
the bare-minus global in live SL.  No global initializer anywhere in the corpus
acquired a parenthesis or an operator.

The evidence the unit worked is the TREE, in `constexprkept_test.go`, which
parses each fixture in BOTH modes so that doBinop's fold and U4's are told apart.
Against the pre-U4 grammar 15 of its assertions fail -- `N`, `P`, `T`, `R`, `F`
and `C`'s component in each mode, `A` and `V`'s component under `--noopt`, and the
`$enum` start value under `--noopt` -- while every control row passes in both
worlds: `A` and the `$enum` start in the DEFAULT mode (doBinop's fold, U7's job),
`K` and `D` (kept since 886f4d3), the derived enum names, every `constShape`
value, and `SharedNodes()` empty.

**One golden moved**, in `test-noopt-faithful`'s U3 case: a chained
`$const B = A + 1;` emits `(5 + 1)` under `--noopt` where U3 pinned `6`.  Same
value, legal LSL, and it is U4's whole point.

## 28. `__LINE__` keeps its spelling until a pass lowers it (P1/U5)

`__LINE__` was a second production of `grammar.y`'s `integer_constant`, and its
action was `&IntConstant{Val: int32(yyDollar[1].line)}`.  So the one construct in
the language whose entire meaning is WHERE it was written lost that fact at the
moment the tree was built: `integer l = __LINE__;` held the number, `--pp`
printed the number, and no printer could recover the spelling.  It now builds a
`*LineConstant` carrying the line, and `ExpandLen` lowers it.

Item 8 of the P1 enumeration covered `$char` as well, and `$char` was ALREADY
faithful -- `CHAR '(' INTEGER_CONSTANT ')'` builds `&Call{Name: "$char"}` and
`ExpandLen` lowers it, which is why `--pp` round-trips `$char(65)`.  That half is
the worked precedent for this one, and it is why U5 is the smallest unit in the
plan.

**Where the lowering goes, and why there.**  `ExpandLen` (optimize-expand.go),
beside `$char`, called from `Translate` before `BasicChecks` and before the whole
optimizer.  The ordering IS the safety argument: the node exists only between the
parse and that pass, so no later pass and no printer except `--pp`'s ever meets
one.  Ten passes run ahead of it -- `AddNaNGlobal`, `CheckNaNGlobal`,
`FoldNegatedLiterals`, `ExpandStencils`, `ExpandAlias`, `ExpandPragmas`,
`ExpandForSimple`, `ExpandConst`, `ExpandRange`, `CheckCharZero` -- and they are
the exposure, enumerated below.  Being in `Translate` rather than in `Optimize` is
what makes `--noopt` and `--std` emit the number, which they must: lowering a
compile-time builtin is translation, not optimization.

**The value is carried in the node, not read from its position.**  This is the
one design decision the unit makes.  `Val` is captured from `yyDollar[1].line` at
parse time; `ExpandLen` reads `t.Val` and never `t.yy.line`.  The reason is that
three of the passes ahead of it CLONE the tree -- `ExpandStencils` stamps a
stencil body per instance, `ExpandAlias` rewrites, `ExpandConst` inserts
`cloneExpr` copies -- so by the time the lowering runs a node's position is no
longer a promise about where the author wrote it.  `$char` solves the same problem
the same way: it carries its code point as an `*IntConstant` argument built from
the literal token rather than re-deriving it.  Measured: a `__LINE__` in a
`$stencil` body reports the line in the DECLARATION for every instance, which is
where the author wrote it, and both instances agree
(`test-noopt-faithful`, "a `__LINE__` in a stencil is stamped from the stencil's
own line").

**Which predicates answer for it, and which must not.**

*   `constEval` DOES, returning a fresh `*IntConstant`.  Not optional: the
    `$enum` start-value production asserts `constEval($7).(*IntConstant)` and
    reports E0010 otherwise, `stencilConstValue` asks `constEval` first, and
    `getIntConstant` -- which `checkCharZero` and `constEvalCall` use -- is a
    wrapper around it.  Without the arm, `$enum (E1 = __LINE__ ...)` becomes
    E0010 and a `__LINE__` stencil argument becomes E4058.
*   `isConstExpr` DOES, returning true.  Without it `$const L = __LINE__;` is
    E0008, because U4 asks `isConstExpr` first and only falls back to `constEval`.
*   `isConstant` does NOT, deliberately.  It means "a literal the emitter can
    write", and a `__LINE__` is not one until it is lowered.  Nothing needs it:
    every consumer that wants the value asks `constEval`, whose own first line is
    `if isConstant(e) { return e }` and which therefore reaches the new arm.
*   `isTrue`, `isFalse`, `keyOrStringConst` and `globalEval` do not, and are not
    reached: the first three are optimizer predicates, and `globalEval` has no
    production caller at all (only `nofold_test.go`).
*   The node is NOT a `NumericConstant`: no `Int()`, `Float()` or `Binop()`
    method.  Those three are what every fold treats as a value it may compute
    with, and a `__LINE__` is lowered rather than computed with.  The absence
    keeps the single lowering point single.

Adding two arms to the "six constant evaluators" that section 20's `NoFold`
paragraph names does not weaken `$no_fold`: the barrier there is the absence of a
`case *NoFold:`, and `*LineConstant` is a different node.  `nofold_test.go` still
pins all six.

**Why a `*Call{Name: "__LINE__"}` was rejected**, which the plan offered as the
alternative.  It saves nothing and costs three things: `Call.String()` prints
`Name(args)`, so `--pp` would emit `__LINE__()` and the forced verify-output
re-parse would fail on it; `isConstExpr`'s `*Call` arm is
`constEvalCall(t) != nil`, so the arms above would still have to be written; and
a `*Call` that is not a call is visible to everything keyed on a call NAME -- the
undefined-function check, the side-effect table, the cost model, the inliner --
where only pass ORDER would keep it out.  `Used` (`$used`) is the precedent that
fits: an opaque INTEGER-typed expression node resolved by a named later pass.

**What would make this invalid.**

*   Lowering later than `ExpandLen`.  `BasicChecks`, `SetTypes` and every
    optimizer pass expect a literal where a literal used to be; the node must be
    gone before the first of them.
*   Reading the position at lowering time instead of `Val` (see above).
*   Giving `LineConstant` an `isConstant` arm, a `Binop` method or the
    `NumericConstant` interface, any of which lets a fold act on it before the
    lowering and re-creates the parse-time fold one layer down.
*   Teaching the vector/rotation productions' `toFloat` to recognise it.  That
    would restore the parse-time promotion (see the cost below) by throwing the
    spelling away at the point the unit exists to preserve it.

**Cost of the change, measured.**  Optimized corpus output byte-identical over
all 341 `MANIFEST.tsv` standalone entries: the same twelve files differ as a
before-vs-before control run of one binary produces, 24 lines, every one an
embedded build timestamp.  `--noopt` output is byte-identical by the same measure.
Exit-code profile unchanged in both modes (339/2 optimized, 328/13 unoptimized)
and every `.err` file identical.

An empty `--noopt` corpus diff would normally mean a unit did no work; here it
means the unit is faithful in the tree and unchanged in the text, which is the
same relationship U3 had.  And it is not for want of coverage: **17 standalone
corpus files use `__LINE__`, 72 occurrences across 18 files** including a header,
all of the form `get(__LINE__, key)` -- a call argument -- and every one emits the
same number as before.

The only output change found anywhere is a `__LINE__` in a VECTOR or ROTATION
component under `--noopt`:

    vector G6 = <__LINE__, 2, 3>;    <7.0, 2.0, 3.0>  ->  <7, 2.0, 3.0>

`toFloat` (types_util.go), which the two initializer productions apply to each
component, promotes a numeric LITERAL to the float32 slot the component is; a
`*LineConstant` is not one, so the promotion no longer happens at parse time and
the lowered `*IntConstant` stands.  This is section 26's `<5, 2.0, 3.0>` spelling
reached by a second route -- an integer constant in a float slot -- and it is the
same answer: `lslcomp` accepts it at global and local scope, in a vector and in a
rotation, U3 measured it in live SL, and the value is identical because the slot
narrows it either way.  Zero corpus occurrences.  Equivalence was measured rather
than argued: the changed `--noopt` text re-compiled through the optimizer is
byte-identical to the before text re-compiled the same way, with both binaries,
and `lslcomp` accepts the emitted program.  If it is ever to be preserved the
place is a pass-side int-to-float slot promotion, exactly as section 26 says --
NOT a context-sensitive lowering inside `ExpandLen`.

**The U1.7 hazard, enumerated rather than sampled.**  The window is the parse
plus the ten pre-`ExpandLen` passes, and `ExpandAlias`, `ExpandPragmas`,
`ExpandForSimple`, `ExpandRange` and `nonfinite.go` match no numeric literal at
all.  What is left, and what it does:

*   `FoldNegatedLiterals` switches on the bare operand, so `-__LINE__` is not
    folded there; `ExpandLen` then leaves `Prefix{'-', IntConstant}`, which
    Rewrite's integer arm folds (C69) and which `negatedGlobalLiteral` passes
    through unhoisted at global scope.  `integer h = -__LINE__;` emits `-2` under
    `--noopt` and `4294967294` optimized, both unchanged.
*   `stencilConstValue` -> `constEval` -> the new arm, so a `__LINE__` argument
    materializes as the number before `stencilCoerce` type-switches on it.  A
    float formal still gets `12.0` from `__LINE__` on line 12.
*   `cloneExpr`'s type switch has no arm, so a `$const` holding a `__LINE__`
    takes the generated deep `Clone`, which copies `Val`.
*   `checkCharZero` asks `getIntConstant`, which goes through `constEval`, so
    `llChar(__LINE__)` is unchanged -- and a line number is never 0 either way.
*   `stdGlobalInit` (`--std`) matches `*IntConstant` and would refuse a
    `*LineConstant`, and cannot be reached: `__LINE__` is not a keyword in
    standard mode, where it is E1005 "undefined" before and after.
*   `_addIdentifier`'s duplicate-`$const` check (scope.go) compares the two
    values with `constEval(&Binop{EQ, ...})`, which still evaluates, so E1040
    still fires on exactly the same input.  Its MESSAGE now reads `const D
    changed value from __LINE__ to __LINE__`, because the sentence prints the
    stored expressions: the same class as U4's improved E0008 text, degenerate
    here because both spellings are the same.  Left alone -- the diagnostic and
    its position are unchanged, and the two lines are named by the position and by
    "previously declared at".
*   `userKind`'s switch has no arm and falls to its generic "an integer
    expression" arm; no reachable diagnostic names a `*LineConstant`, because
    every consumer that could refuse one (`$const`, `$enum`, a stencil argument)
    accepts it.

A 25-position probe -- global and local initializer, under `-`, `~`, `!`, `#`, in
a binop, a typecast, a vector, a rotation, a list, a call argument, a `$const`
(plain, chained, container, `llChar`, list), an `$enum` start, a `$stencil`
argument and body, a `#define` body, an `$inline` body, an `if`, a `while`, a
`for`, a `$switch` case label, a string slice index, a bare expression statement,
an `#include`d file and `--std` -- is byte-identical in both modes except the two
component lines above.  `$char(__LINE__)` is a syntax error before and after
(`$char` takes an `INTEGER_CONSTANT` token), and a `#define`d `__LINE__` reports
line 1 before and after (a token from a macro expansion carries no source line).

**The evidence the unit worked is the TREE**, in `linekept_test.go`, plus the one
text pin the printer does not normalise: `--pp` prints `__LINE__` back, which is
free once the node exists.  Against the pre-U5 grammar all four tests fail, on the
`__LINE__` rows only -- five initializer shapes, the three-occurrence position
test, the ExpandLen lowering and the `$const` -- while the control rows pass in
both worlds: bare literals whose values are nearby line numbers (`integer e = 4;`
on line 8, `integer f = 8;` on line 9) still arrive as their own values.  The
`--noopt` OUTPUT case and the `RESULT` case also pass in both worlds, deliberately:
`--noopt` still emits the number, and the RESULT's job is to say the meaning did
not change.

## 29. An evaluator that rewrote its operand: `StringConstant.Binop` (P1/U6)

`StringConstant.Binop` (types.go) is one of the six `HasBinop` methods `binop`
consults to fold a binary operator over two constants.  Two of its three arms did
that: `'+'` returned a fresh `*StringConstant` and `EQ` a fresh `*IntConstant`.
The third did not evaluate at all -- it REWROTE THE TREE, and in the worst
available way:

    es, ok := e.(*StringConstant)
    if !ok {
        // turn "a" + ("b" + expr) into "ab" + expr
        if op != '+' { return nil }
        bo, ok := e.(*Binop)
        if !ok || bo.Op != '+' { return nil }
        ce := constEval(bo.Left)
        if ce == nil { return nil }
        es, ok := ce.(*StringConstant)
        if !ok { return nil }
        es.Val = s.Val + es.Val     // write THROUGH a node constEval handed back
        bo.Left = es                // re-parent by field assignment, no Replace
        return bo                   // and return the OPERAND as the result
    }

Three separate problems in six lines, and the middle one is the one that matters.
`constEval`'s first line is `if isConstant(e) { return e }`, so for an operand
that is already a literal it returns THE TREE'S OWN NODE.  `es.Val = ...` is
therefore a write into a node the caller does not own -- and since P1/U3 and
P1/U4 a `$const` stores the expression the author wrote, so that node can be a
`$const`'s stored value, shared by every use of the const.  That is the "one node,
one parent" class this document keeps returning to (see section 3 and `dupForSlot`
in types_util.go): a `$const S = "a" + "b";` used twice, with one use under a
`"z" + (...)`, would have had its stored literal rewritten to `"za"` under the
other use.

`bo.Left = es` is a bare field assignment where the tree has `Replace`, and
returning `bo` makes the fold's result an operand of the node being folded, so
the caller splices a node that is already in the tree into a second position.

**It was deleted, not ported, because it was unreachable.**  The plan (section
3.8) argued this and a later unit's notes argued the opposite; it was settled by
measurement, not by reading.

*   *Instrumented.*  A probe at each of the four gates -- entering the
    non-`*StringConstant` arm, passing `op == '+'`, the right operand being a
    `*Binop{'+'}`, and the rewrite committing -- over `go test ./script/...` and
    all 341 standalone `MANIFEST.tsv` corpus files in both modes.  Optimized:
    5686 calls reached the `op == '+'` gate, ZERO reached the `*Binop` gate.
    Test suite: 538 and zero.  `--noopt`: zero at every gate, because `doBinop`
    does not fold there at all.  The probe was proved LIVE first, by handing the
    method the shape from Go and watching gates C and D record and the panic fire
    -- U3's lesson about not trusting a silent pass.
*   *Structural.*  `StringConstant.Binop` has exactly one caller, `binop`
    (types_util.go), and only when asked to fold.  Three sites ask, and none can
    present a bare `*Binop`:
    *   `doBinop`, from the 19 `a OP b` productions in `grammar.y`.  One of them
        passes `'+'`.  `'+'` is `%left`, and of the 21 places in `grammar.y` that
        hand-build a `*Binop` NONE uses Op `'+'` -- they are `'='`, the ten
        compound assignments, and five `'.'` field accesses.  So the right
        operand of a source-level `+` is another `+` only if the author
        parenthesised it, and the paren production wraps it in a
        `*CompoundExpression`.  P1/U2 widened that wrapping (it used to strip a
        bare numeric literal); it never narrowed it.
    *   `constEval`'s `*Binop` arm and `mathBinop`, which both gate on
        `isConstant` of the right operand, and `isConstant` has no `*Binop` arm.
    *   `globalEval`, which has no production caller at all (only
        `nofold_test.go`) -- see section 28.

    U4's route was real about the DAMAGE and wrong about the REACH: a `$const`
    reference parses to an `*LValue` (U3), and `ExpandConst`'s substitution of the
    stored expression happens in a pass, long after any `doBinop`.  A stored
    `*Binop` reaches `constEval` and `scope.go`'s duplicate-const comparison, both
    of which gate on `isConstant` before folding.

**No optimization was lost, because it never performed one.**  `"a" + ("b" + x)`
with a runtime `x` emits unchanged with the optimizer on, before and after the
deletion.  What DOES fire is `mathBinop`'s mirror rule, `(x + "a") + "b"` ->
`x + "ab"`, which is reached by the ordinary left-associative shape and is
untouched; the `A + (B + C)` left-rotations in `mathBinop` and `tightenListChains`
are both LIST-only and have no STRING counterpart.  `binop`'s deferred fallback
builds the unfolded `*Binop` whenever `Binop()` returns nil, which is what makes
removing an arm behaviour-preserving by construction.

If the string rotation is ever wanted, it belongs in `mathBinop` -- inside the
fixpoint loop, beside the mirror rule -- as a `Replace` with fresh nodes, and it
is a NEW optimization with its own bytes to measure, not a relocation.

**What would make this invalid** -- equivalently, what would make the arm
reachable again, so that a future reader who re-adds it in this shape has a
miscompile:

*   Giving `isConstant` a `*Binop` arm.  It would open the `constEval` and
    `mathBinop` fold sites to a `*Binop` right operand directly.  (It would also
    change what "a literal the emitter can write" means, which section 28 relies
    on.)
*   Making `'+'` right-associative, or adding a production that hand-builds a
    `*Binop` with Op `'+'` and can appear as the right operand of a source `+`.
*   Narrowing the paren production so a parenthesised `+` stops arriving as a
    `*CompoundExpression` -- the inverse of P1/U2.
*   Handing a `$const`'s stored expression to `doBinop` from the grammar, which
    is what P1/U3 stopped doing.
*   **Giving `globalEval` a production caller.**  This is the one route that
    would genuinely have presented the shape, and it is worth naming because it
    is not obvious: `globalEval`'s `*VariableDecl` arm is `return t.Value` --
    the stored initializer, UNEVALUATED -- and its `*LValue` arm resolves a name
    straight into it.  So `globalEval` of `"z" + G`, where `G` is a global
    `string G = "a" + "b";` whose initializer is still a `*Binop` (which it is
    under no-optimize, and which it will be for every mode after P1/U7), hands
    `foldBinop` a bare `*Binop` on the right -- and the deleted arm would then
    have rewritten a GLOBAL'S INITIALIZER in place.  It is dead only because
    `globalEval` has no production caller at all (section 28).  Anything that
    gives it one must first check that all six `HasBinop` methods tolerate a
    non-constant operand; today they all decline, which is correct.
*   And, for any replacement: mutating an operand.  `constEval` returns the
    tree's own node for an already-constant expression, so ANY fold that writes
    into its result writes into the tree.  A fold builds; only a pass rewrites,
    and only through `Replace`.

`binopnomutate_test.go` is the standing guard on all five: the first two rows by
asserting the method declines and mutates nothing, the last three by walking the
PARSE tree of every way to write a string `+` containing another `+` and asserting
no bare `*Binop` ever lands on the right of one.

**Cost of the change, measured.**  Optimized corpus output byte-identical over
all 341 standalone `MANIFEST.tsv` entries: the same twelve files differ, 24 lines,
as a before-vs-before control run of one binary produces, every one an embedded
`$timestamp`.  `--noopt` byte-identical by the same measure.  Exit-code profile
unchanged in both modes (339/2 optimized, 328/13 unoptimized).  An empty `--noopt`
diff would normally mean a unit did no work; for a deletion of dead code it is the
only correct outcome, as it was for U3 and U5.

**The U1.7 hazard, enumerated rather than sampled.**  U1.7 asks which passes
pattern-match a literal and now meet a wrapper over one.  U6 adds no node type and
no wrapper, and removes a branch nothing reached, so it moves nothing into anyone's
way; the enumeration is instead of everything that could reach the deleted code or
the arms next to it.

*   The `HasBinop` implementations are exactly six -- `FloatConstant`,
    `IntConstant`, `List`, `Quaternion`, `StringConstant`, `Vector` -- and only
    `StringConstant` had a mutating arm.  `IntConstant.Binop` delegates to
    `Float().Binop`, `Quaternion.Binop` calls `Float().Binop` per component, and
    both build fresh nodes.
*   `binop`'s two entry points are `doBinop` (19 productions, one with `'+'`) and
    `foldBinop` (three callers, listed above).  There is no other caller in the
    package.
*   `constEval` reaches `StringConstant` values through five arms -- `*Binop`,
    `*Typecast`, `*Slice`, `*LValue` (U3) and `*Const` -- and every one of the
    four that can return the tree's own node is now safe only because no consumer
    writes through the result.  The deletion removes the single consumer that did.
*   The `EQ` arm's `decodeLSLString` comparison is untouched, including that `\t`
    is FOUR SPACES to SL and a raw tab is one byte, so those two spellings are
    NOT equal (`reference_lsl_tab_is_four_spaces`); pinned in
    `binopnomutate_test.go`.
*   `SharedNodes()` is asserted empty for every test case (`grammar_test.go`) and
    `checkTree` runs inside both optimize loops, so the suite is already the
    instrument for the class; it stays green.

**The evidence the unit worked is the absence of a rewrite**, so it is asserted in
Go rather than in text.  Against the pre-U6 method
`TestStringConstantBinopDoesNotMutateItsOperand` fails on two of its four
assertions -- `Binop` returns `"ab" + x` rather than nil, and the operand's
literal is rewritten to `"ab"` -- while the three control tests pass in both
worlds, which is the point: the emitted text is identical either way, so a text
test could not tell the two worlds apart.  The `rhs.Left` assertion passes even
against the old code, and that is the finding rather than a weak check:
`bo.Left = es` was a SELF-assignment, because `constEval` had handed back the
node that was already there.  The damage was never the re-parent; it was always
the write through a node somebody else owns.

**U6 before U7 is now moot.**  Section 5 sequenced U6 ahead of U7 so that U7
would not lose an optimization; there is none to lose, and after U7 `doBinop`
stops folding entirely, which removes the only unguarded route to any
`HasBinop.Binop` and leaves `constEval` and `mathBinop`, both `isConstant`-gated.
The two units are independent in either order.  U7 should still expect
`"a" + ("b" + x)` to emit unchanged: `mathBinop`'s string rule needs a
`*StringConstant` on the RIGHT, which this shape does not have.

## 30. The parser stops folding binary operators (P1/U7)

`doBinop` is the constructor every `a OP b` production in `grammar.y` builds its
node through, and it folded constant operands as the tree was built:

    doBinop -> binop(yy, op, v1, v2, fold: !yy.noFold())

So `"hello " + "world"` never existed as a `*Binop` in the DEFAULT mode -- the
`*StringConstant` "hello world" was in the tree before the statement finished
parsing, and no printer could recover the operator.  Only `#pragma no-optimize`
suppressed it.  P1/U7 removes the gate by removing the fold: `doBinop` passes
`fold: false` in every mode, `foldBinop` keeps folding for the constant
evaluators that want a value, and the emitted program is unchanged because the
optimizer folds what the parser used to.

### Why this is safe -- the identical-code argument

The destination is not merely established, it is the same function.  `mathBinop`
(`optimize-math.go`) begins:

    if isConstant(t.Right) && isConstant(t.Left) {
        if e := foldBinop(t.yy, t.Op, t.Left, t.Right); isConstant(e) {
            Replace(t, e); return true
        }
    }

`foldBinop` is `binop(..., fold: true)` -- the same call `doBinop` used to make,
reaching the same six `HasBinop.Binop` methods.  Nothing about the arithmetic,
the float32-exactness rule, the shift masking, the `c / 0` refusal or the
`(key)"..."` tagging changes; only WHEN it runs.

The gate difference is nil, and this is worth stating because it is the one place
an asymmetry could hide.  `mathBinop` requires `isConstant` on both operands
before asking; `doBinop` asked unconditionally and let each method decide.  But
`List.Binop`, `Vector.Binop` and `Quaternion.Binop` each open with
`if !isConstant(e) || !isConstant(receiver) { return nil }`, and
`IntConstant.Binop` / `FloatConstant.Binop` / `StringConstant.Binop` open with
`isConstant(e)` (their receiver is a literal by construction).  So the two gates
admit exactly the same pairs.

### Why the fixpoint depth does not grow -- measured, and the plan was wrong

The plan expected `"a" + "b" + "c" + "d"` to need one loop iteration per nesting
level, because `isConstant` has no `*Binop` arm and so cannot see through a
nested constant `*Binop`.  It does not, and the reason is the walk order:
**`Rewrite` walks `DepthFirst`, which in this tree means POST-ORDER** -- a node's
callback runs after its children's.  So the innermost `*Binop` folds first,
`Replace` writes the literal into the parent's `Left` slot, and the parent's own
callback then reads the literal.  A whole chain folds bottom-up in ONE walk,
exactly as bottom-up parsing did.

Measured with `--info` on synthetic chains: a 2-, 4-, 8-, 16-, 32-, 64- and
128-term string chain all take 2 iterations of loop 1 before and after; a 64-term
integer chain, a 64-deep right-nested `"a" + ("b" + ...)`, and the C79/C64 global
constant chains at 6, 40, 47 and 60 links all take the same count before and
after.  `$const` chains at 60 links likewise.

What DOES cost one extra iteration is narrower and bounded: a fold whose RESULT
node has its own `Rewrite` arm.  `llSetTimerEvent(60.0 * 60.0)` folds to
`FloatConstant{3600.0}` in pass 1, and `mathFloat` -- which would narrow that to
integer `3600` -- is the `*FloatConstant` arm of the same walk, already past the
slot `Replace` wrote into.  A node inserted by `Replace` is not revisited in the
walk that inserted it, so the narrowing happens in pass 2.  ONE corpus file
(`src.lsl/Magic/Display/Child.elsl`) moves from 2 iterations to 3; the corpus
total goes from 995 to 996 loop-1 iterations over 339 files, loop 2 is unchanged
at 345, the corpus maximum stays 6, and `optimizeLoopLimit` is 50.  The cost is
+1, once, and independent of chain length -- not +1 per level.

### What must not change, and what checks each

  - **Optimized bytes.**  Byte-identical over all 341 standalone `MANIFEST.tsv`
    entries: the same twelve files differ, 24 lines, as a before-vs-before control
    run of one binary, every one an embedded `$timestamp`.  Exit-code profile
    unchanged (339/2).
  - **`--noopt` bytes.**  Also byte-identical to the noise floor, and here that is
    the expected answer rather than a shortfall: `no-optimize` already suppressed
    the fold, so U7 has nothing to change in that mode.  Exit codes 328/13.
  - **The float32-exactness fallback (D46).**  `FloatConstant.Binop` returns nil
    when the double result has no float32 literal, and `binop`'s deferred
    fallback rebuilds the unfolded `*Binop`.  `512.0 / 303.0` is a `*Binop` at
    parse time in BOTH modes before and after -- pinned in `binopkept_test.go` as
    a control, precisely because it is a fold that was ALREADY declined and must
    stay declined.
  - **The vector/rotation nil-component rule.**  `Vector.Binop` and
    `Quaternion.Binop` decline a scalar combination LSL does not have, so
    `BasicChecks` still reports it rather than the folder computing a
    component-wise result SL would refuse; `foldedVector`'s nil-component rule is
    unreached by any new path.
  - **`(key)"..."` stays unfolded** while `==` / `!=` compare the text
    (`constEval`'s `keyOrStringConst` case).  After U7 the comparison is a
    `*Binop` at parse time; the casts under it are still `*Typecast`s, asserted in
    `TestKeyCastIsNotFoldedUnderAComparison` in both modes.
  - **Global initializers stay literals.**  SL's grammar admits literals, names,
    aggregates of those and a leading minus, and nothing else -- `integer a = 1 +
    2;` is a syntax error at upload (measured in live SL 2026-08-12).  After U7
    every computed global initializer reaches the pipeline as a `*Binop`, so the
    literal in the emitted text is entirely `Rewrite`'s work with
    `HoistNonConstGlobalInits` as the backstop.  Re-verified with `lslcomp`: all
    eleven probes of the reference table reproduce, and elslc's own emitted output
    for a file of fifteen computed/parenthesised/negated global initializers is
    accepted in both modes and is byte-identical to the pre-U7 binary's.
  - **`"a" + ("b" + x)` emits unchanged.**  `mathBinop`'s string rule needs a
    `*StringConstant` on the RIGHT, which that shape does not have (U6).

### C84: a list-valued constant expression had no value

`constEval`'s `*Binop` arm switches on what `foldBinop` returned and keeps
`*IntConstant`, `*FloatConstant`, `*StringConstant`, `*Vector` and `*Quaternion`
-- dropping the `*List` `foldBinop` has just built.  That is deliberate, not an
oversight: `mathBinop` and `ExpandConst` STORE what `constEval` returns into the
tree, so materialising a list there routes a folded list to the printer by a new
path and changes what an ordinary constant list expression emits as.  That is the
question C79 declined to answer -- `llList2CSV((list)1 + 2 + 3)` is what ships,
and `RewriteListLiterals`, S19 and C62 all have opinions on it.

The consequence surfaced from the other side.  Three consumers switch on a
`$const`'s value KIND -- `newLValue`'s `*Const` arm, `checkSlice`'s and
`lookupConstComponent` -- and a `*Binop` is neither a `*List` nor a
`*StringConstant` however constant it is, so

    $const L = [1, 2] + [3];
    ... L[1]

was `E7039: No type for L` / `E1052: L: not a variable list`.  Before U7 only
`--noopt` reached it, because `doBinop` folded the expression at parse time in the
default mode; U7 makes the default mode reach it too, which would have shipped
the regression.

The fix is `constListValue` (`types_util.go`), reached ONLY from `constShape`.
`constShape`'s documented contract is that every caller INSPECTS -- a type
switch, a component read, a `GetType` -- and none stores the result in the tree.
So the materialisation has exactly one consumer, no consumer prints it,
`constEval` is untouched, and C79's emission question is never reached.  What
would make it unsafe is a `constShape` caller that starts storing its result:
such a caller must clone, as `cloneExpr` in `ExpandConst` and `constDeref` do,
and if it stores a list it reopens C79.

`constListValue` delegates the concatenation to `foldBinop`, so the
"a list cannot hold a list" refusal and the element rules are the ones every other
caller gets.  It answers nil for a bare `*List` literal, because `constEval`'s
`foldContainer` already owns that shape and two evaluators for one shape is how
they drift apart.  It sees through the two wrappers a stored expression can carry
that `flattenListChain` answers nil for -- the parenthesis of `([1,2] + [3])` and
the name of `$const L2 = L1;` -- and falls back to `constListChain` for the
`(list)a + b` spelling elslc itself emits.  It follows only a `*Const`: a mutable
global is not constant however constant its initializer looks, which
`TestConstListValueRefusesWhatItMust` pins.

It also fixes `--noopt`, where this shape has always been refused.  No corpus file
has it, so the corpus is unmoved in both modes.

### The defect U7 found: a constant-false `for` condition

The `for` production in `grammar.y` does its own dead-code elision as it parses:

    if isFalse($5) { $7.Exprs = nil; $9 = &EmptyStatement{...} }

`isFalse` has arms for `*IntConstant`, `*FloatConstant`, `*StringConstant`,
`*Typecast`, `*List`, `*CompoundExpression` and the two boolean `*Binop`
operators -- but none for arithmetic.  So once `doBinop` stopped folding, a
written `for (; 0 * 5; )` reached that arm as a `*Binop`, `isFalse` said no, and
the body survived.

**Nothing downstream recovered it**, and the two reasons are each worth recording:

  - `Optimize1` had an `isFalse` arm for `*If` and for `*While` and NO `*For` arm
    at all.  The `*If` and `*While` cases self-heal after U7 because those arms
    REPLACE the whole statement, so once `Rewrite` folds the condition in pass 1
    the next iteration's `Optimize1` removes the statement and the later
    `WalkStates` finds the callee unreached.  A `for` has no such arm.
  - `WalkStates`' `sweep` has a `case *For:` that walks the body only
    `if !isFalse(t.Expr2)` -- and that guard cannot help, because the GENERATED
    `For.Walk` descends into `Expr1`, `Expr2`, `Expr3` and `Body`
    unconditionally in `DepthFirst` mode and only then calls the callback on the
    `*For` itself.  By the time the arm runs, the body, the `*Call` in it and the
    callee's own body have all been marked reached.  Measured with an
    instrumented `sweep`: for a literal `for (; 0; )` the sweep never sees the
    call (the parser had already emptied the body), and for `for (; 0 * 5; )` it
    logs `sweep call f` BEFORE `sweep for isFalse=false`.  So the selective walks
    in that arm are an optimization of the traversal, not a reachability
    decision, and no reader should rely on them as one.

The fix is a `*For` arm in `Optimize1`, beside the `*While` arm.  It is NOT the
same rewrite: `Expr1` runs once before the condition is first tested, so the
`for` shell and `Expr1` stay and only `Expr3` and `Body` are cleared -- which is
exactly what the parser does, so the emitted bytes are identical either way, and
a side-effecting condition keeps being evaluated because `Expr2` stays too.  Two
guards keep it out of the fixpoint loop: with a literal `0` the parser has
already emptied both slots, and re-`Replace`ing an `*EmptyStatement` with a fresh
one would set `s.changed` on every iteration for ever.

`Expr3` has to be answered in both spellings, because `Optimize1`'s own
`*ExprList` arm collapses a one-element list into the element.

No corpus file has the shape, so the corpus was byte-identical before this fix
as well; it is a size regression against the pre-U7 binary on a plausible input,
found by enumeration rather than by the gate.  The test case is
`test_cases/test-noopt-faithful`, "a constant-false for condition still elides
its body"; without the arm it emits the whole body and keeps the callee.

### The U1.7 enumeration, and why it is short

U1.7 asks which passes pattern-match a literal and can now meet something else
over one.  For U7 the answer is bounded by a structural fact rather than by a
survey: **after U7 the tree the parser hands over is MODE-INDEPENDENT for binary
operators.**  Everything in `Translate` runs in both modes, so every Translate
pass and every grammar action had already been exercised on unfolded constant
`*Binop`s -- by `--noopt` over 328 corpus files and every `no-optimize` test case
-- before this unit landed.

That leaves the DEFAULT-mode-only code that runs BEFORE the first `Rewrite`, and
it is a short list:

  - `FoldNegatedLiterals` (U1's pass, skipped under `no-optimize`, at the top of
    `Translate`).  It switches on `Prefix{'-', *IntConstant|*FloatConstant}` and
    now meets `Prefix{'-', *Binop}` for `-1 * 2`, which parses as `-(1 * 2)`
    because there is no `%prec UMINUS` (plan 9.2).  It declines; `Rewrite` folds
    the `*Binop` and then C69's integer arm folds the minus, and the printed
    bytes are unchanged -- probed at global and local scope for `-1 * 2`,
    `-(1 * 2)`, `-1.5 * 2.0`, `-1e3000 * 1.0`, `- -3`, `-1 - 2`, `-0.0 * 1.0`,
    `-2 / 1`, `~(1+1)` and `!(1-1)`.
  - `CheckReturnTypes` -- no literal matching.
  - `WalkStates` / `sweep` -- the four `isFalse`/`isTrue` guards, all four now
    reachable with a `*Binop`, all four established above to be traversal
    optimizations rather than reachability decisions.
  - `TailRecursion` -- `tailArgMovable` already has a `*Binop` arm that recurses
    and rejects assignments and `divMayFault`; probed with constant integer,
    string and `6 / 2` arguments in a self-tail-call, byte-identical.
  - `Optimize1` (and `Sweep`) -- the `*If`/`*While` arms (self-healing, probed),
    the missing `*For` arm (fixed above), the `llLinksetDataWrite(k, "")`
    `*StringConstant` test (self-healing, probed with `"" + ""`), the
    `*StringConstant` bare-statement arm (subsumed by the `!hasSideEffect` arm
    above it), and `getConstInt`/`getIndex`, which are only reached from `Rewrite`
    and therefore see folded indices.
  - `FlattenBlocks`, `JumpToReturn`, `ElideTailReturns`, `ElideDeadLabels` -- no
    literal matching at all.

Everything after the first `Rewrite` sees the folded tree.  The one class that
does not is a constant `*Binop` `Rewrite` DECLINES to fold -- and that set is
unchanged by U7, because the decline comes from the same `HasBinop` method the
parser called, on the same operands.

### A behaviour change outside the gate: `--std` closes a documented leak

`stdGlobalInit` (`grammar.y`) implements SL's global-initializer grammar for
`--std` / `#pragma standard`, and its own comment recorded the leak:

> An initializer built only from literals (`integer X = 3 + 4;`, `list X = [1 +
> 1];`) has already been folded to a single constant by the time this runs, so it
> is indistinguishable from a hand-written literal and slips through.  SL rejects
> it; elslc emits the folded constant, which SL accepts.

After U7 nothing has folded when it runs, so `E5002: computed global initializer
not allowed in standard mode` now fires on exactly those inputs.  SL rejects
them -- `integer a = 1 + 2;` at file scope is a syntax error, measured live and
re-confirmed with `lslcomp` -- so `--std` is now stricter in the correct
direction, and the comment has been updated rather than the check weakened.

Measured form by form against `lslcomp`, which is the movement claimed and no
more: four forms move from wrongly-accepted to correctly-refused
(`integer a = -1 * 2;`, `float c = -1.5 * 2.0;`, `integer x = 3 + 4;`,
`list L = [1 + 1];`) and NOTHING SL accepts becomes refused
(`integer q = -3;`, `integer w = 5;`, `vector v = <1.0, 2.0, 3.0>;`,
`list M = [-1, -2.5];` all still pass).  The remaining leak is the unary-minus
exemption above, unchanged: `integer e = - -3;` is accepted here and refused by
SL, which is the deliberate laxness the first bullet describes.

No corpus file compiles with `--std`, so the gate does not see any of this; it is
recorded here because a `--std` user's exit status changes.

## 31. The AST records that the author wrote no braces (P1/U8)

`blockBody` (`scope.go`) normalizes a compound-statement body -- an `if` arm, or
a `while`, `for` or `do` body -- to a `*Block`.  When the author wrote braces the
body already is one; when the author wrote none, `blockBody` synthesizes one.
That synthesis was SILENT, so the tree could not say which of the two it was
looking at, and the one fact a round-trip printer needs about a compound
statement was gone before the tree existed.

U8 adds an unexported `Block.braceless bool`, set by `blockBody` on the
synthesizing path only.

### The wrap STAYS.  Recording it is the whole change

The other way to make the tree faithful is to drop the wrap and let the body slot
hold the bare statement.  That is a revert of **`e5db0da` (2026-07-25, "parse:
normalize compound-statement bodies to blocks")**, which was added on purpose:

  - passes that reason about block structure need a real `*Block`;
    `sliceEnclosingStmt` was synthesizing one on the spot for want of it;
  - it let `atBodyTail` see through the `*AStatement` wrapper, which ENABLED
    tail-recursion elimination in `test-if`;
  - it changed five goldens, including OPTIMIZED output.

So a revert would move optimized bytes, which P1's constraint 1.1 forbids.  The
`*Block` therefore stays exactly where `e5db0da` put it and merely stops being
silent.  Anyone reading item 6 of `LOCAL/open/P1.md` as "stop wrapping" should
read this section first.

### Why this is safe: it is not a shape change, and nothing reads it

`braceless` is an unexported scalar on `*Block`.  It is written in exactly one
place (`blockBody`) and read in exactly one place (`bracelesskept_test.go`).  No
pass, no check and no printer branches on it, so every pass sees the tree
`e5db0da` gave it, node for node.  That is the entire safety argument, and it is
what makes both corpora byte-identical in both modes -- the gate P1 judges a unit
by, here reduced to a formality on purpose.

**Every other `*Block` in the compiler leaves it false, and that is enumerated
rather than sampled.**  There are 33 `&Block{...}` composite literals (32 in
package `script` plus one in a test) and one constructor, `newBlock`; all of them
are keyed literals, so the field is zero unless someone assigns it, and only
`blockBody` does.  Because the field is unexported, no other package can set it
at all.  A pass that synthesizes a block -- `FixContinues`, `HoistSliceAssignIndices`, `Range.Expand`, `TailRecursion`'s
wrap, the struct-array lowerings, `ExpandConst`'s if-wrappers -- is not reporting
anything about the author's source, so false is the correct answer for all of
them.

### What the code generator does with it, and the one consequence

`cd script && make` is the whole plumbing, as `Block.returns` (the precedent)
predicts, but the four generated methods do four different things and only two of
them are no-ops:

  - **`Clone` copies it.**  Required, not incidental: three passes ahead of the
    printer clone whole subtrees (`ExpandStencils` per instance, `ExpandAlias`,
    `ExpandConst`'s `cloneExpr`), and a stamped copy of a braceless body is still
    a braceless body.
  - **`Walk` is untouched.**  It descends `Node` fields only; a scalar is not a
    child.  (And per U7: `Walk` in `DepthFirst` mode descends into everything
    before calling the callback, so an `isFalse` guard in a walk callback is a
    traversal optimization and never a reachability decision.  Nothing in U8
    depends on one either way.)
  - **`PrintTree` ignores it**, exactly as it ignores `returns`: the generator
    prints `Node` fields only.  So `-P print-tree-pre` does NOT show the flag.
    That is a gap for P2 rather than for U8, whose evidence is a Go test.
  - **`Compare` compares it.**  This is the one behaviour change, and it needed
    checking rather than assuming: two `*Block`s that differ only in `braceless`
    now compare UNEQUAL.

On that last point: nothing in the compiler proper calls `Compare` -- it has
three callers, all tests -- and nothing dedupes, CSEs or hash-conses a `*Block`,
so there is no place that needs two blocks differing only in their braces to
compare equal.  The three callers are safe today for three different reasons:
`walkcensus_test.go` compares a `Script` against its own `Clone`, which copies
the field; `grammar_test.go`'s compare is diagnostic-only on a path that has
already failed on text; and `emit_layout_test.go` compares a tree against a
re-parse of its own emitted text, which WOULD report a spurious diff for a
braceless body -- its three fixtures have none.  **That is the shape to watch:
the emitted text always has braces, so a re-parse of it always reads
`braceless=false`.  A tree-versus-re-parse comparison over a braceless body must
filter this field, the way `walkCountDiffs` already filters `WalkCount`.**

### What would make it invalid

  - **A pass branching on it.**  The flag describes the SOURCE, not the tree's
    current contents; a pass that has inserted a statement into a braceless block
    has not made the source braced.  Anything keyed on it would be keyed on
    something the tree no longer describes.
  - **The printer reading it without both guards.**  `Block.String()` deliberately
    does not, and P2 is where that decision belongs, but the two conditions are
    known now.  (1) `len(Statements) == 1`: `Translate` runs under `--noopt` too
    and `HoistSliceAssignIndices`, `FixContinues`, `FixBreaks`, `CheckInit` and
    forced inlining all insert into the block `blockBody` synthesized, so a body
    the author wrote as one statement is often two by the time it is printed --
    printing THAT bracelessly puts the second statement outside the construct and
    is a miscompile, not a formatting change.  `test-noopt-faithful` carries both
    passes as cases for exactly this reason.  And note which block to ask:
    `Block.String()` prints `getBlock(b)`'s statements, which may be an INNER
    block it unwrapped to, while the flag is on the outer one that occupies the
    body slot -- the same distinction its `outer` variable already draws for the
    `} else` spacing.  (2) a mode gate: braces cost bytes,
    so dropping them with the optimizer on would be an optimization introduced by
    a faithfulness plan, and a constraint-1.1 violation.  `bracedBody`'s own
    comment (`types.go`) adds a third hazard the flag cannot see -- the classic
    dangling `else`.
  - **Setting it on either pass-through arm of `blockBody`.**  The plan (U8.3)
    says both arms mean "the author DID write braces".  That is true of the
    `*AStatement{*Block}` arm -- `startscope block` is the only production that
    builds one, so a braced body always arrives wrapped -- and FALSE of the bare
    `*Block` arm.  Instrumenting `blockBody` over the whole suite and both corpus
    modes counted 14040 `*AStatement` hits, 2881 synthesized, and 10 bare
    `*Block`s, all ten of them a `$switch` used as a braceless body and none in
    the corpus at all.  That block is the switch production's own synthesis
    (`grammar.y:1677-1698`, plan section 9.3), so it is neither the author's braces nor in
    P1's scope, and it stays false: claiming it would make the flag mean "some
    parser synthesized this", and P2 would then print bracelessly a body whose
    braces the author never wrote.  Making the switch's block faithful is its own
    decision.

### What P2 inherits, measured

2881 bodies across the 341-file corpus are written without braces and printed
with them -- 5762 brace tokens the author did not write, in both modes (the count
is identical, and it includes a shared header once per including file).  The plan
cites 16300 token insertions from an earlier and differently-taken measurement;
5762 is what the wrap itself accounts for, counted at the site that does it.

---

## 32. The literal keeps its source spelling until Translate drops it (P1 phase L)

The lexer used to discard the exact text of every literal.  `0x8392015f`, `.5`
and `1e3` were reparsed and reprinted as normalized decimal; `` `text` `` became
`"text"`; an escape was expanded.  That is right for compiled output and wrong
for `--pp`, whose entire promise is to reformat its input without changing it.

The token now carries the source excerpt it was scanned from (`token.text`,
`yyLex.setSourceText`), seven grammar actions copy it onto the node it belongs to,
and `IntConstant`, `FloatConstant` and `StringConstant` gained an exported
`Text string` that their `String()` returns when it is non-empty.

### Why this is safe: `Translate` clears it, first, and `--pp` returns before

`Script.ClearSourceText` (`sourcetext.go`) is the FIRST action of `Translate` --
ahead of `FoldNegatedLiterals`, whose comment calls itself "before everything
else".  `--pp` returns from `optimize()` before `Translate` is called
(`lex.go`, the `pragmas["pretty-print"]` block).  So:

> **After `Translate` has begun, no node carries a source spelling.**

Both the default pipeline and `--noopt` run `Translate`, so both see exactly the
tree they saw before this feature existed, and both corpora are byte-identical in
both modes.  `--pp` keeps every spelling.  There is no third path, and no mode
flag anywhere: the guarantee is an ordering, not a discipline.

Two consequences follow without anyone having to remember them:

  - **No pass can observe a spelling**, so none can branch on one.
  - **No fold can leave a stale spelling behind.**  If `Text` survived into
    `Optimize`, `a * 2` folding to `4` on a node that still spelled itself `0x2`
    would emit the wrong number, and every pass that builds a fresh constant
    would have to remember not to copy the field.  Cleared before any of them
    run, the field is empty everywhere a fold can reach: there is nothing to
    copy and nothing to invalidate.

The clear is a WALK, not a set of assignments at the sites that set `Text`,
because a spelling reaches nodes the parser did not build -- `Prefix{'-',
IntConstant}` is one node's spelling under another's, and a future production may
clone a literal.  A walk answers for the tree that exists.

### What would make it invalid

  - **Reading `Text` from a borrowed `yySymType`.**  goyacc's default action is
    `yyVAL = $1`, so a non-terminal inherits its first symbol's whole
    `yySymType`, and roughly fourteen actions in `grammar.y` build a constant out
    of an UNRELATED symbol's `yySymType` purely for its position -- a synthesized
    `Stop: -1` from the `[` would inherit the spelling `"["`.  `Text` is
    therefore set EXPLICITLY, and only at the seven productions where `$N` is the
    literal token itself: `fp_constant`, `integer_constant`, `string_constant`
    both bare and sliced, `CHAR '(' INTEGER_CONSTANT ')'`, and the two
    `'(' typename ')' '-' <literal>` casts.  `string_constant` merges three
    alternatives and only one is a literal, so its `PATH` and `DATE` arms clear
    `yyVAL.text` -- without that, a `__PATH__` prints as `__PATH__` for a value
    that is the file name.  `TestSourceTextIsNotBorrowed` pins it.
  - **A walk-based invariant check.**  `Stencil`, `StencilFormal` and
    `StencilInstantiation` are `EmptyWalk` nodes whose generated `Walk` visits
    NOTHING, not even the node itself, so the first `ClearSourceText` -- a plain
    `Script.Walk` -- could not see a `$stencil` declaration.  `ExpandStencils`
    then cloned the untouched body into the program and a stencil that wrote
    `llFrand(0x7000000)` emitted the hex into the OPTIMIZED build.
    `ClearSourceText` now reaches into those three explicitly, and
    `TestSourceTextClearedByTranslate` searches the tree by REFLECTION so the
    next `EmptyWalk` node is covered the day it is added.  A walk-based check
    would have agreed with the bug.
  - **An indenter that cannot see a string literal (C85, FIXED).**  This bullet
    used to say the opposite, and the reversal is the point.  The emitter indents
    a nested body by rendering it and then prefixing every line of the resulting
    TEXT, and that prefixing was `pborman/indent`, which splits on `'\n'` and
    nothing else.  It was blind to string literals, so a raw newline inside one
    came back with the block's indentation inserted after it: `"p<LF>q"` in a
    `state_entry` printed as `"p<LF>        q"`, an eight-character change to the
    string's VALUE.  `#pragma verify-output` does NOT catch that -- the result is
    valid LSL that re-parses cleanly, just a different program -- so `--pp`
    forcing verify-output on bought nothing, and it was the one class the guard
    let through.  The lexer answered by refusing any excerpt containing a `'\n'`
    (`token.setSourceTextTo`), which put a one-line rule in the lexer to protect
    a defect in the emitter.
    `layout.indentCode` replaced the library: it is byte-for-byte
    `pborman/indent` outside literals -- prefix at offset 0 and after every `'\n'`
    that is not the input's last byte, blank lines prefixed, no dangling prefix
    after a trailing newline -- and inside a `"..."` or a `` `...` `` it adds
    nothing.  A backslash escapes the next byte in the first form and nothing at
    all in the second, matching `getString` and `getStringLit`.  The refusal is
    gone with the defect it guarded and a raw newline round-trips through `--pp`
    exactly as a raw tab already did.
    What would make it invalid now: a scan that leaves literal state too EARLY,
    which is the direction that writes indentation into a value.  Leaving it too
    LATE merely loses an indent.  That asymmetry is why `indentCode` tracks only
    the two quote characters the emitter actually writes and has no comment state
    -- a comment state would have to be right about a `//` inside a literal, and
    being wrong there fails the dangerous way.  Idempotence is a requirement, not
    a nicety: `indented` runs once per nesting level and the inner level renders
    first, so the scan re-reads its own output at every enclosing level.
  - **Slicing the excerpt across an input frame.**  `settle()` runs inside
    `_get`, so a token whose last character is the last character of an
    `#include`d buffer can leave the cursor indexing the PARENT file, where the
    captured start index names an unrelated byte.  `setSourceText` compares the
    buffers and gives up the spelling rather than emit someone else's text.
  - **Stamping a SYNTHESIZED token.**  A formatted string (`%"..."`) and a
    tab/CR escape under `#pragma escapes` are lowered into pushed tokens, and the
    frame that pops one is not the frame that scanned it -- the outer frame's
    defer would otherwise stamp the first pushed token with the whole `%"..."`
    literal that produced it.  `token.synth`, set where the token is handed out
    of `pushedTokens`, is what stops it.  It is still what stops it: the `--pp`
    path below does not push at all, precisely so that the stamp applies.

### The lexer stops LOWERING under `--pp` too (2026-08-13)

The section above closed every row of the plan's item 10 except one, recorded
there as unfixable: the two literals the LEXER turns into expressions.  A
`%"a%{x}b"` is expanded by `getFormatted`/`addParts` into the token stream
`( "a" + (string)( x ) + "b" )`, and under `#pragma escapes` a literal holding a
tab or CR escape is split around an `llChar(9)` call (`llCharPart`).  Neither
has a single node to carry a spelling, so `--pp` printed the expansion.

It only becomes an expression because the lexer lowers it, and **under `--pp`
the compiler is not lowering, so the lexer must not lower either.**
`yyLex.ppWholeLiteral` returns one ordinary `STRING_CONSTANT` token spanning the
literal, and the two scanners return it in place of pushing an expansion.  The
guarantee is unchanged and for the same reason: the node's `Text` is dropped by
`ClearSourceText` at `Translate`'s entry, which `--pp` returns before, so no
other mode can see one of these tokens at all.

Four things make it safe rather than merely faithful:

  - **The lowering SCAN still runs**; only its result is discarded.  That scan is
    what finds the literal's true end -- a `%{...}` interpolation is parsed with
    recursive `nextToken1` calls that match braces, so an interpolation holding
    `"}"` or a nested literal ends where the author ended it and not at the first
    quote.  A second end-finder written for `--pp` would be a second thing to get
    wrong.  `x.inFormat` still guards nesting, and every diagnostic
    (`format strings do not nest`, `unterminated string 1`) is issued from the
    same place with the same text.
  - **The token is NOT pushed.**  Returning it through `nextToken1`'s normal
    return is what lets the existing `setSourceText` defer stamp it; a token
    handed out of `pushedTokens` is marked `synth` exactly to suppress that.
  - **`Val` is the SOURCE EXCERPT, not a reconstruction.**  Nothing under `--pp`
    reads it (nothing type-checks, nothing folds, `StringConstant.String` returns
    `Text`), so the only thing the choice decides is what happens if such a node
    ever escaped into a real compile.  A value spelling itself `%"a%{x}b"` prints
    that and fails the verify-output re-parse LOUDLY; a plausible reconstruction
    would ship a quietly wrong string.
  - **The excerpt is refused rather than guessed.**  `ppWholeLiteral` shares
    `sourceExcerpt` with `setSourceText`, so a changed input frame gives up the
    whole idea and the scanner lowers as it always did.

What would make it invalid:

  - **An indenter that cannot see a FORMATTED string.**  C85 again, one level
    down, and it was live: in `%"a%{"p<LF>q"}c"` the quotes around the
    interpolated literal flip a quote-counting scan, so the newline inside it was
    classified as code and the block's indentation went into that string's VALUE
    -- valid LSL, invisible to verify-output, and reachable only now that such a
    token is emitted.  `layout.indentCode` is a STACK now: it tracks `%"` and
    `` %` ``, their `%{...}` interpolations, and the literals inside those, and
    adds nothing anywhere inside one.  Losing an indent inside an interpolation
    is the harmless direction and is what happens.
  - **Reading the pragma too late.**  `x.pragmas["pretty-print"]` is read when
    the literal is SCANNED.  `--pp` sets it before the parse, so the flag is
    always in force; a `#pragma pretty-print` written inside the file only
    affects literals after it, exactly as `#pragma escapes` does.  A format
    string ahead of the pragma lowers, and the pretty-print is then of the
    expansion -- the pragma must precede the first one.
  - **Letting the parser fold one.**  A `StringConstant` carrying a `Text` is
    only faithful while nothing rewrites it.  `doBinop` no longer folds (P1/U7),
    which is what makes `%"a%{x}b" + "c"` safe; a parse-time fold reintroduced
    over string operands would concatenate the VALUES and emit the two source
    excerpts glued together.

### What this reverses, deliberately

`script/plans/p1-faithful-ast.md` section 8 and `LOCAL/open/P2.md` record "raw
TAB -> `\t` in a string literal" as an ACCEPTED permanent loss (maintainer,
2026-08-01), on the settled ground that SL reads a raw tab and `\t` identically.
Preserving the exact excerpt un-accepts that, **in `--pp` only**: the value is
the same either way, and a formatter that rewrites the author's whitespace is not
reformatting its input.  Every other mode still prints `\t`, because `Text` is
gone by then.

The raw-NEWLINE half of that row is un-accepted on the same terms, since C85 fixed
the indenter: `--pp` now emits a raw LF, a raw CRLF and a backslash-continuation
inside a literal as the bytes the author wrote.  The continuation is the case that
gains most, because the escaped spelling every other mode writes for it --
`"p\<LF>q"` printed as `"p\\nq"` -- does not even round-trip: `\\n` re-lexes to a
backslash and the letter `n`, four characters where the source held three.  That
is a PRE-EXISTING defect of the escaped spelling, older than this feature and
untouched by it outside `--pp`.

---

## 33. The eLSL declarations print their own source form (P2)

Fourteen declaration nodes had `String() string { return "" }` -- `Struct`,
`Alias`, `Stencil`, `Consts`, `Init`, the `$noSideEffect` family -- and
`Function.String()` returned `""` for an `$inline`.  That is correct for
POST-`Translate` trees, where the declaration has already been lowered away, and
wrong for `--pp`, which returns before `Translate` and therefore meets every one
of them still standing.  Printing such a tree DROPS the declaration and keeps its
uses; `CheckPrettyPrintable` refused the whole script instead (E4065), which was
honest but left `--pp` unusable on 188 of the 341-script corpus.

Each of those nodes now prints the declaration it stands for.  So do the
statement forms that are lowered rather than declared and printed a MARKER rather
than nothing -- `Switch` ("Switch statement was found"), `Slice` (`/* s[1:3] */`),
`Break`/`Continue` (`jump NO_LABEL;`), `IReturn` (`return;`), `Range` ("range
statement was found") -- and three shapes that printed the wrong thing quietly:
a struct-backed `VariableDecl` (printed `list it;`, losing the struct type), the
type-inferring `name := expr` declaration (printed `void name = expr;`), and an
`Event` with the `%` elide-if-empty prefix (printed without it).

### Why this is safe: it is gated, and the gate is not a habit

Every source form is behind `ppSourceForm(n)` (`layout.go`), which asks two
questions:

  - **Is this compile pretty-printing?**  `prettyPrinting(n)` reads
    `pragmas["pretty-print"]` from the node's own lexer, found the way `layoutOf`
    finds the layout, so the answer is a property of the SCRIPT being printed and
    not of the process.
  - **Is this node the author's text?**  Internal `"$"`-named pseudo-files are
    injected into every compile: `"$side effects$"` is some 700
    `$noSideEffect(llAbs);` annotations and `"$internal constants$"` a wall of
    `$const VISUAL_HEIGHT = 33;`, and they reach `Script.Globals` like any other
    declaration.  You can watch them arrive today -- `-v` prints
    `/* const VISUAL_HEIGHT = 33 */` into the output of a script that touches
    one.  Without this half, every `--pp` run would begin with the compiler's own
    declarations.  It is the same exemption `CheckPrettyPrintable`'s `report()`
    makes, deliberately spelled the same way.

**The mode flag is the honest mechanism here, and section 32 is the contrast that
proves it.**  A literal's source spelling needs no flag because `ClearSourceText`
drops it at the top of `Translate`, so after `Translate` there is nothing for a
pass to observe.  These declarations are the opposite case: they SURVIVE
`Translate`.  A `$const` still prints `/* const x = 1 */` under `-v` after
`ExpandConst` substituted it away; an `$inline` function is still in the tree
after `inlineForced()` replaced its call sites.  An ungated source form would
appear in ORDINARY output beside the lowering that replaced it -- a duplicate
declaration, or a redeclaration error.  Do not "simplify" the flag away.

Both corpora are byte-identical in the optimized, `--noopt` AND `-v` modes; `-v`
is in that list precisely because `Const` and `Enum` already print there.

### The one bit of SPELLING that is recorded, and the two of SHAPE

`$const A ?= 1;` declares `A` only if the name is free.  Re-printed as `=` it is a
redeclaration error where the original was a silent no-op, so the form is
recorded (`Const.defaulted`) and printed back.  Block-vs-single grouping is NOT
recorded: `$const ( A = 1 <nl> B = 2 )` prints as two `$const NAME = VALUE;`
declarations, because the grouping says nothing the compiler acts on.

Two shapes are recorded on the same grounds, both because the VALUE cannot tell
you which spelling built it:

  - `VariableDecl.StructArrayInit` -- `= { {F:V}, ... }` and `= expr` both leave a
    `*List` of struct literals, and only the braced spelling re-parses as one.
  - `Case.isDefault` -- `$case:` with no expressions parses too (`expressionlist`
    admits the empty list), so an empty `Exprs` cannot stand in for `$default:`.
    `CheckSwitchesAndSlices` later refuses the empty `$case` (E3040), but `--pp`
    never reaches it.

### The `?=` no-op was a silent drop, and is fixed under `--pp` only

The `identifier '?' '=' expression` production returns a `*NoStatement` when the
name is already defined.  That is right for a compile that will emit CODE -- the
declaration does nothing -- and wrong for one that will emit the SOURCE: a
`*NoStatement` prints as nothing, so the line vanished from `--pp` output at exit
0.  It is exactly the failure E4065 exists to prevent, arriving through the one
door E4065 cannot watch, since `NoStatement` is a legitimate print-as-nothing node
that `unprintable` deliberately does not name.

Under `--pp` the production now builds a `*Const` that PRINTS but does not
REGISTER: it does not go through `newConst`, so it adds no identifier and shadows
nothing, and the name still resolves to whatever already owned it.  Its value is
stored unchecked, because this arm has never checked one and asking now would
invent diagnostics `--pp` does not have.

### `$enum` had to come with `$const`, or a refusal became a drop

`$enum` was never named by `unprintable`.  It did not need to be: an `$enum`'s
members are `*Const` nodes reached by the walk, so the `$const` arm refused every
`$enum` in the corpus by accident.  Removing that arm without giving `Enum` a
source form would have converted a refusal into a silent drop of the whole
declaration.  `Enum.String()` covers it, printing whichever of the two grammar
forms the values say was written -- a bare list of names, or a first member
carrying a value with the rest derived.

`$no_inline` is the same hazard seen from the other side: it was never refused at
all, because `Function.String()` prints a `$no_inline` function -- just without
the keyword.  A check keyed on printing NOTHING is structurally blind to that.

### The `--pp` respelling of a dotted name is OFF

`emitName` respells a stencil member's `Magic.Chan` as `Magic__Chan` because LSL
cannot spell a dot.  Under `--pp` nothing is expanded, so a dotted name is either
a `$stencil` formal being printed as source or a marked reference inside its
body, and the dot is what re-parses.  `emitNameIn` (five call sites: `Call`,
`Function`, `LValue`, and both `VariableDecl` arms) is `emitName` outside `--pp`
and the identity inside it.

### What would make it invalid

  - **Printing a source form outside the gate.**  Every `String()` here must ask
    `ppSourceForm`, not `prettyPrinting`, or the compiler's own injected
    declarations are emitted as if the author had written them.
  - **Dropping the `defaulted` / `StructArrayInit` / `isDefault` bit in a
    `Clone`.**  The generated `Clone` copies unexported fields, which is what
    keeps this true today; a hand-written clone of any of these three nodes would
    have to as well.
  - **Reaching into a `$stencil` with a WALK.**  `Stencil`, `StencilFormal` and
    `StencilInstantiation` are `EmptyWalk` nodes whose generated `Walk` visits
    nothing, not even the node itself.  `Stencil.String()` nests by RENDERING --
    it prints its body, which prints itself -- and never by walking.  A pass that
    tried to reach in with a walk would see an empty stencil, which is what bit
    `ClearSourceText`.
  - **Believing the re-parse is a stronger check than it is.**  `--pp` forces
    `verify-output` on, but `adoptLanguage` hands the re-check only `standard`
    and the identifier table, so the re-parse is an ORDINARY compile of the
    emitted text.  It answers "is this valid eLSL", never "does it mean what the
    input meant".  What answers the second question is the corpus round-trip:
    compile the `--pp` output in ordinary mode and require the same bytes as an
    ordinary compile of the source.  175 corpus files that `--pp` refused before
    this change now pass `--pp`, and 172 of them round-trip byte-identically.
    The three that do not lose a `#pragma`, which no printer can write back.

### What is still refused, and what still cannot round-trip

`unprintable` keeps two arms.  `*LValue` for `$NaN` is live: the `__NaN` global is
declared by `Translate`, so the read has nothing declaring it.  `*EventDecl` is
belt and braces and cannot fire -- an `$event` declaration is consumed at parse
time into the lexer's event table and is in neither `Globals` nor any `Walk` --
so `$event` is still DROPPED, and what catches it is the forced `verify-output`.

The PREPROCESSOR is untouched and out of scope.  `#ifndef` / `#define` / `#endif`
are consumed in the lexer and macros are substituted before the parser runs, so a
pretty-printed header comes out with its include guard gone and its macros
expanded, and a `#pragma` cannot be written back at all.  One measured
inconsistency is worth recording: a `#define` macro is NOT substituted inside a
`%"..."` interpolation under `--pp` (the formatted string is kept whole since
2026-08-13) while the same macro in ordinary code IS, so a script that uses one
in both places does not re-compile from its `--pp` output.

## A pass must not be correct only because of where it is called (T3, 2026-08-13)

Three sites were audited for the same shape: a transformation that is right
today because of the ORDER the pipeline runs it in, rather than because of what
it does.  Two were latent, one was already closed, and none was a live
miscompile.  What the entries below record is the reasoning, so the next audit
does not have to redo it.

### `ExpandForSimple` now carries the loop's labels

`ExpandForSimple` rebuilds the eLSL one-clause `for (cond)` as `while (cond)`.
A loop node carries two fields besides its parts: `.Label`, the synthesized
`$break` target, and `.ContinueLabel`, the synthesized `$continue` target.  The
rebuild did not copy them.

That was safe, and only by ordering: the pass has one call site in `Translate`,
forty-five lines ahead of `FixBreaks` and `FixContinues`, which are the only
passes that ever write those fields; nothing else builds a `*For` carrying one
(`Range.Expand` builds three-clause loops, which this pass does not touch, and
does so two lines later besides); and a re-parse of emitted text starts from a
label-free tree, because `Simplify` has by then lowered the field into a real
`@label` statement.  Measured as well as argued: a build that panicked when
`ExpandForSimple` met a non-empty field saw none over the whole `./script` suite
or over the optimized and `--noopt` compiles of all 341 compiling corpus files.

Both fields are now copied.  **What would make it invalid:** nothing -- but what
would make DROPPING them invalid is a pass reordering or a second call site.
The jumps `FixBreaks` plants in the body name the label by string; a `*While`
that arrives without it emits a `jump` to a label that is nowhere in the tree,
and SL refuses to load such a script.  There is no diagnostic between here and
the upload that would catch it, which is why the fix is a copy and not a check.
`TestExpandForSimpleKeepsLoopLabels` builds the tree by hand, since no source
can put the compiler in the state it pins.

### `SetTypes` refuses every arity mismatch, not two thirds of them

`SetTypes` tested `> declared || == 0`, so `f(1, 2)` for a three-parameter `f`
passed the compiler's FIRST arity gate.  The reason recorded for narrowing it
(a239d18) was "so the simulator zero-fill branch is reachable", which is not a
reason a compiler may accept a call SL rejects.

There was no user-visible bug: `CheckAsWritten` (`E2002`) refuses the same shape
at the end of `Translate` and bails before `Optimize`, in every mode.  The cost
was the window between them -- ten passes, each of which had to defend itself
against a call whose argument list is shorter than the parameter list.  Two
already did: `inlineForced` via `checkInlineCall`, because an `$inline` body
binds parameters positionally, and `TailRecursion` via its own length test, for
the same reason.  Both guards stay; both are now belt and braces.

**What would make it invalid:** a construct whose arguments are still being
assembled when `SetTypes` runs, which would then be refused for an arity it has
not reached yet.  There is none today -- the argument-list rewrites
(`ExpandStructs`, `Range.Expand`, `$find`) all run earlier -- and the corpus is
the check: 341 files, optimized and `--noopt`, byte-identical across the change.
`E2002` keeps its arity arm, which is no longer reachable from source but still
answers for a call the compiler RENAMES afterwards (`llListReplaceList` ->
`llDeleteSubList` and the rest), where the substituted builtin's arity comes out
of the definitions file and is data.

### The one unguarded `encodeLSLString` call site stays unguarded

The `llGetSubString` constant fold is the only `encodeLSLString` call site with
no `stringLiteralSafe` in front of it, and it is deliberate.  A raw TAB cannot
reach it: `getString` rewrites one to the `\t` escape, which decodes to four
spaces, which is what SL's compiler makes of either spelling.  A raw CR can
reach it, since C56, and `encodeLSLString` writes it back RAW -- the only
spelling that survives, because LSL's `\r` decodes to the letter `r`.  Adding
the guard would not fix anything; it would decline a correct fold on a literal
the author wrote with a CR in it.  Pinned by
`test-getsubstring-literal-safety` and by
`TestCRInLiteralFoldsThroughEncodeLSLString`, which carries the raw byte a case
file cannot.

## 34. A liveness pass must not read a `VariableStatus` summary (C92, 2026-08-15)

`VariableStatus` answers one question: **does the code ahead overwrite this
variable before reading it.**  `Block.variableStatus` stops at the first
statement that touches the variable and reports that statement's status, which
is exactly right for that question and useless for the other one a dead-store
pass asks -- **is this variable read anywhere in here.**

`ElideUnusedAssignments` was asking both with the same call, and deleted live
stores in three shapes.  A user script lost the `id = llList2Key(agents, n);`
out of a range loop, so every read of `id` in that loop saw what the NEXT loop
had left there.

### The masked read

An assignment at the top of a nested block hides every read below it: the
summary stops AT the assignment and says `VAssigned`.  The walk from the store
up to the declaring block took that to mean nothing inside wanted the value.

    for (i = 0; i < 3; ++i) { id = llGetOwner(); say(id); }
    id = llGetKey();                 // dropped `id = llGetOwner()`

    if (c) { i = 2; say(i); } else { i = 4; say(i); }
    i = 3;                           // dropped `i = 2`

The if/else arm is the one that shows this is not about loops.  `If` combines
two branch statuses that are each `VAssigned`, so it reports `VAssigned` --
correct for the overwrite question, silent about the two `say`s.

The fix is to stop summarizing: `referencesVar(p, uid, skip)` walks `p`'s
subtree and answers whether the variable appears in it at all, excluding the
assignment under consideration (its RHS goes away with it).

### The loop that may not run

`For` and `While` reported their body's status verbatim, so a loop read as an
unconditional assignment:

    id = llGetOwner();
    for (i = 0; i < llGetListLength(l); ++i) { id = llList2Key(l, i); }
    say(id);                         // dropped `id = llGetOwner()`

With an empty list the loop never runs and `say` saw `NULL_KEY`.  Both now
degrade anything only the body or the increment touches to `VReferenced` -- the
answer `If`-without-else has always given for the same reason.  `Expr1` and the
condition still report exactly, so an induction variable set in the initializer
is still `VAssigned`.  `Do` is unchanged: its body does run, and the masked-read
half is `referencesVar`'s job for every construct alike.

### Why this is safe

Both changes are strictly more conservative -- they can only decline an
elision, never invite one.  The corpus is the check: 341 files compiled with
`elide-assignments` forced on, byte-identical across the change apart from
embedded build timestamps.

### What it cost

`test-for-elide-trivial-exprs` used to pin the first of two `for (i = 0; ...)`
loops losing its initializer, because the second loop reassigns `i`.  The first
loop's own condition and increment read it, so that was never a liveness
argument; the output was right only because a fresh local already holds 0.
Recovering the byte needs a redundant-store rule -- "this stores what the
variable provably already holds" -- which is a different analysis, and which has
to account for a store inside a loop being 0 only on the first pass.  It does
not belong in a liveness pass.

## 35. "Nothing ahead reads it" is a reason to drop a store (C93, 2026-08-16)

`elideAssignments` decides from the statements FOLLOWING a store, and handled
two of the three answers:

    VAssigned   -> something ahead overwrites it first, drop the store
    VReferenced -> something ahead reads it, keep
    VIgnored    -> fell through the switch, and kept it

`VIgnored` means nothing ahead touches the variable at all.  The block being
walked is the one it was DECLARED in -- a local dies at the closing brace, a
parameter with the call -- so there is no later reader anywhere.  That is a
stronger reason to drop the store than VAssigned's, not a weaker one, and a
trailing `id = llGetKey();` survived to the end of an event because of it.  The
arm now does `Replace(t, t.Right)` like its neighbour, which leaves a
side-effecting right-hand side standing as a statement and lets a pure one go.

### What the guard has to cover, and what already covered it

The value is still live if control can go BACK over the store to a read above
it.  There are two shapes, and only one of them needed code.

**A jump in the statements ahead** was already handled, by something easy to
miss: `Jump.variableStatus` answers `VReferenced` for every variable, on the
grounds that it has no idea where the jump goes.  So a jump after the store
makes `fakeBlock` VReferenced and this arm never runs.  The first version of
this change added a `containsLabel` guard for that case; a debug print on the
switch showed the status arriving as `VReferenced`, never `VIgnored`, which is
how the redundancy came to light.  Worth the print: the guard was not only
unnecessary, it was coarser than the mechanism already there, and would have
declined the elision in every function that contains a label at all.

**A jump inside a construct the store is nested in** was NOT handled:

    @top;
    say(id);
    if (n++ < 2) { id = llGetKey(); jump top; }

The statements after the `if` are innocent, so the jump never appears in
`fakeBlock`.  `enclosingJump` collects `containsJump(p)` along the walk from the
store up to the declaring block -- the same walk `referencesVar` already runs --
and only this arm consults it, so the VAssigned arm keeps its existing reach.

Escaping the block entirely is not a third shape.  Re-entering it re-runs the
declaration, which re-zeroes (measured, V14), so the stored value is not
observable; and a parameter's block is only re-entered by a call, which rebinds
it.

### Why this is safe

`containsJump` is deliberately coarse -- it does not ask where the jump goes or
whether it precedes the store -- because a wrong answer is a miscompile and a
conservative one costs a single elision.  The corpus is the check: with
`elide-assignments` forced on, 28 of 340 scripts change and every change is a
removal, 936 bytes in total; with default flags all 340 are byte-identical,
which is the pass being opt-in and nothing outside it having moved.

One removal cascades, and is worth reading as a reminder that these passes
compose: `Funky Boots/Config` loses a trailing `n = llStringLength(config);`,
which makes `n` write-once with a constant, which lets propagation fold 64 and
63 into the loop below it and take the declaration with it.

## 36. Vector and rotation component writes mutate the base variable (G5.26, G6.3, G7.2)

In LSL, a vector or rotation component expression (`v.x`) is an assignable
lvalue: `v.x = e`, `v.x += e`, `v.x++`, and `++v.x` all mutate the base
variable `v`. Any pass that tracks variable writes -- `collectWriteTargets`
(used by `ElideDeadInits` and `SubstituteSingleUseTemps`) and
`foldStmtWritesUID` (used by `FoldWriteChains`, `FoldGlobalWriteChains`, and
`tryFoldNonConstList`) -- must record `v`'s UID for both direct `*LValue`
targets and `Binop('.', *LValue, _)` targets across assignments, prefix
`++`/`--`, and postfix `++`/`--`.

Both helpers now share `writeTargetUID` so they cannot drift. Missing any of
those shapes either moves a read of `v.x` across a mutation (silent wrong
value) or elides `v`'s declaration while `v.x++` remains (invalid LSL).

## 37. NoSideEffect calls still observe world and global state (G6.4, G7.3)

`SideEffect == NoSideEffect` means a call does not *mutate* observable state;
it does not mean the call is referentially transparent. Builtins such as
`llLinksetDataRead`, `llGetPos`, and `llGetTime` have `NoSideEffect` yet read
mutable simulator/world state that any intervening side-effecting statement
(`llLinksetDataWrite`, `llSetPos`, etc.) can change.

Therefore:
- `ElideDeadInits` refuses to hoist an assignment RHS containing a call
  (`containsCall(rhs)`) across any intervening statement with an observable
  effect (`stmtHasObservableEffect`).
- `tryFoldNonConstList` refuses to sink an initializer containing a call across
  any intervening statement with an observable effect, or into a read statement
  that has a side effect in a non-ancestor subtree of the read site (which LSL
  right-to-left evaluation could execute before the substituted call).
- `tryFoldNonConstList` also checks `foldStmtWritesUID(readAStmt, depUID)` for
  every dependency read by the initializer, because LSL evaluates operands right
  to left (`(string)L + "," + (string)(x = 99)` writes `x` before reading `L`).

## 38. Float slot narrowing and key element typing in constant propagation (G6.2)

- A `float` global is a float32 slot. `globalConstResolver.eval` must apply
  `floatSlotConst` whenever a `FLOAT` global's resolved initializer is an
  `*IntConstant` (whether direct `float b = 16777217;` or chained `float b = a;`
  or folded `float b = a + 1;`). Returning the un-narrowed `*IntConstant` lets
  downstream global expressions compute at wider integer/double precision than
  SL's float32 store preserves.
- A `key` variable initialized from a string literal or string global carries
  `LLKEY` type at runtime. When constant propagation (`replaceKeyAware`, called
  from `CheckVars`, `FoldWriteChains`, `FoldGlobalWriteChains`, and
  `globalConstResolver.substitute`) substitutes a `*StringConstant` for an
  `LLKEY` `*LValue`, it must wrap the literal in `(key)` not only in boolean
  contexts (where `NULL_KEY` is falsy) but also in list-element contexts
  (`[k]`, `(list)k`, `L + k`, `k + L`, `L += k`), where SL records `TYPE_KEY`
  rather than `TYPE_STRING`.

## 39. List `+` left-rotation requires A or B to be a list (G6.7, G6.10)

`mathBinop` and `tightenListChains` left-rotate `A + (B + C)` into
`(A + B) + C` when the outer and inner `+` both have type `LIST`. That rotation
is only valid when `A` or `B` already has type `LIST`. When both `A` and `B`
are non-list scalars (e.g. `1 + (2 + [3])`, `"x" + ("y" + [3])`, or
`vec + (rot + [3])`), rotating pairs `A + B` as a scalar operation -- turning
two prepended list elements into integer addition, string concatenation, or a
type error. Both sites now require `A.GetType() == LIST || B.GetType() == LIST`.

## 40. floatSubstSafe requires FLOAT lvalues and guards llList2Float folding (G6.6, G6.11)

- `floatSubstSafe` decides whether an expression can be substituted directly
  where SL narrows through a float32 slot (an inlined `float` parameter or an
  `llList2Float` return value).  A call counts as narrow only when it is a
  builtin: a user function's float return may not be narrowed (section 68). A bare `*LValue` is only already float32-narrow
  when `t.GetType() == FLOAT`: an `INTEGER` local can hold a 32-bit value
  above 2^24 (e.g. 16777217) that narrows to 16777216.0 at the float32 boundary
  but stays exact as `(float)n` on Mono's double-precision stack.
- `listElemFoldOK` applies the same check before folding `llList2Float`:
  folding `llList2Float([n], 0)` or `llList2Float([a + 1.0], 0)` would replace
  a narrowing list store/return with an un-narrowed stack value, so folding
  only proceeds for string elements, `*IntConstant` (narrowed by
  `floatSlotConst`), or expressions passing `floatSubstSafe`.
- Both are keep-precision guards (S29, section 74): they are asked through
  `floatSubstOK`, and by default they let everything through.

## 41. FoldStructInit must not fold non-constants across side-effecting list elements (G6.5)

Folding `list v = [e0, e1]; v = llListReplaceList(v, [val], 0, 0);` into
`list v = [val, e1];` moves `val` from after the entire initializer list into
slot 0. When `val` is non-constant (for example, a global read `g`) and another
element of the initializer has side effects (`bump()`), moving `val` ahead of
`bump()` changes evaluation order. `FoldStructInit` now refuses to fold a
non-constant `val` whenever any element in `exprs` has a side effect.

## 42. Float `x += 0` is not a no-op (G6.8)

In IEEE-754 floating-point arithmetic, `-0.0 + 0.0` produces `+0.0` (observable
via `(string)x` and `llAtan2(0.0, x)`), whereas `-0.0 - 0.0` stays `-0.0`.
`mathStmt` therefore restricts `x += 0` elision to `INTEGER` targets.

## 43. HoistConstants bit-pattern keying and collision-free naming (G7.5)

- Go maps treat `+0.0` and `-0.0` as equal keys, so keying `floatCount` and
  `floatToName` on `float64` merged signed zeros and silently flipped signs in
  either direction. `HoistConstants` keys both maps on `math.Float64bits(val)`
  and checks `math.Signbit(val)` for the negative-float threshold, keeping
  `+0.0` and `-0.0` separate (and skipping non-finite floats).
- Synthesizing `_K_<mangled>` without checking existing identifiers collides
  with a user global (E1043 redeclaration) or is silently captured by a local
  variable of the same name. `HoistConstants` collects all identifier names in
  the script and appends a numeric suffix (`_1`, `_2`, ...) whenever the
  default name is already taken.

## 44. elideAssignments must preserve the value of subexpression assignments (G7.6)

`elideAssignments` replaces a dead assignment `lv <op> rhs` with `rhs`. When
the assignment is a subexpression (its parent is not `*AStatement`), its value
is consumed by the surrounding expression, so replacing it with `rhs` is only
valid when:
1. `<op>` is `'='` (a compound assignment such as `x += 3` evaluates to
   `x + 3`, not `3`, and in a loop accumulates across iterations),
2. `lv.GetType() == rhs.GetType()` (dropping `(k = "abc")` to `"abc"` loses
   the implicit `string -> key` coercion, observable in list-element type
   queries), and
3. for `FLOAT` targets, `floatSubstSafe(rhs)` holds (dropping `(f = (float)n)`
   to `(float)n` loses the float32 store narrowing).

## 45. CheckVars must not drop unread globals with side-effecting initializers (G7.7)

`CheckVars` runs once before `HoistNonConstGlobalInits`. When an unread
global variable has a side-effecting initializer (e.g. `integer g = side();`),
the `*GlobalList` arm of `CheckVars` used to elide the declaration outright,
discarding `side()`. Skipping elision while `t.Value != nil &&
hasSideEffect(t.Value)` lets `HoistNonConstGlobalInits` hoist `g = side();`
into `state_entry`, after which the post-hoist `CheckVars` pass keeps `side()`
and removes the now-empty unused global `g`.

## 46. MergeVars slot naming hygiene and inner-local capture guard (G7.8)

- Phase 1 previously emitted `__ZZ0`, `__ZZ1`, ... unconditionally, colliding
  with a user local of the same name (redeclaration error) or shadowing a user
  global of the same name. `MergeVars` now collects all identifier names in the
  script via `collectScriptNames` and advances the counter past any name
  already in use.
- Phase 2 previously renamed a body-level local (or synthetic slot) to a
  parameter's name without checking whether any nested block enclosing a use of
  that variable declares a shadowing local with the parameter's name.
  `nameShadowedAtUse` rejects the merge whenever the body or any block
  enclosing a reference to the candidate declares a local with the parameter's
  name.

## 47. TailRecursion must not rewrite tail calls under a parameter-shadowing local (G6.16)

Rewriting a tail call `return f(args...)` splices parameter reassignments
`p = arg;` directly at the call site before jumping to the top of `f`. When an
enclosing block declares a local with the same name as a parameter `p`, those
reassignments bind to the shadowing local instead of parameter `p` (leaving the
parameter unchanged or clobbering the local before a later parameter reads it).
`tailRecOne` now skips any tail call site where `tailParamShadowed` finds a
local declaration in an enclosing block ahead of the call matching any
parameter name of `f`.

## 48. autoInTailPosition requires a call to be the whole statement (G5.25, G6.17)

`autoInTailPositionSeen` previously jumped straight to the enclosing block
statement via `autoFindEnclosingStmt`, ignoring everything that executes after
the call within that statement (outer calls, operators, assignments, or
`if`/loop conditions). As a result, a state-changing call nested inside the
last statement of a handler (e.g. `llOwnerSay("ran" + (string)(f() * 0));` or
`r = f() * 0 + 7;`) was treated as tail-positioned: `AutoInline` hoisted
`state two;` ahead of the statement (aborting the handler before `llOwnerSay`
or `r = ...` ran), and `WarnStateAfterCall` suppressed W9204.

`autoInTailPositionSeen` now requires a `*Call` to be the direct child of an
`*AStatement` (`f();`) or `*Return` (`return f();`), and steps upward one
parent at a time, only passing through `*Block` tails and `*If` `Body`/`Else`
branches (never `If.Expr` or loop headers).

## 49. Inlining must not let a caller local capture a callee's global reference (G5.21, G6.9.2)

When an inlined function (`$inline` or `#pragma auto-inline`) reads or writes a
global variable `x` and the call site sits inside a scope where a caller local
or parameter is also named `x`, splicing the callee body directly into the
caller caused `x` in the inlined body to resolve to the caller's local instead
of the global (even under `--noopt`).

`autoInlineOne` now checks `collectShadowedCallerVars(c, f)` for any caller
local or parameter in scope at `c` whose name matches a global referenced by
`f.Body`. If any shadowing declaration is `$reference`-pinned (or lacks a
`Source`), inlining is declined; otherwise, once inlining commits,
`alphaRenameCallerVars` renames the shadowing caller variable and all of its
references (`lv.Source == sh.src`, excluding the variable's own initializer so
`integer x = x + 1;` still reads the outer `x`) to a fresh unique name so the
spliced global references keep binding to the global.

## 50. Inliner hoisting must check read-after-write and indirect call writes (G5.22, G5.23)

When the inliner hoists a multi-statement body in front of its enclosing
statement, two data-dependence hazards were previously missed:
1. Gating the conflict check on `autoBodyObservable(body)` skipped it whenever
   the inlined body was pure (no writes or side-effecting calls), letting a
   pure read of a global or caller local be hoisted ahead of an earlier-
   evaluated sibling that mutates it (e.g. `(string)checkG() + "," + (string)(g = -99)`
   or `(string)checkX(j) + "," + (string)(++j)`, where `+` evaluates its right
   operand first).
2. `autoBodyOutsideWrites` only recorded direct assignments in the body and
   missed writes performed through a non-inlined side-effecting call (`mut()`),
   letting `mut()` be hoisted ahead of an earlier-evaluated sibling reading a
   global (`(string)f() + "," + (string)g`).

`autoHoistConflicts` now checks both directions symmetrically: observable body
vs side-effecting sibling, body direct writes or side-effecting calls vs
sibling reads (globals/calls), and sibling direct writes or side-effecting
calls vs body outside reads (globals/caller locals/calls).

## 51. Earlier inlined arguments must be snapshotted before later mutating arguments (G5.24)

LSL evaluates call arguments left-to-right.  When `autoInlineOne` gave a
side-effecting later argument (e.g. `x++` or `bump()` writing global `g`) a
prepended temp initializer while substituting an earlier pure argument (`x` or
`g`) directly into the body, the earlier argument was evaluated AFTER the later
argument's temp initializer and observed the post-mutation value
(`f(x, x++)` -> `21` instead of `11`; `f(g, bump())` -> `92` instead of `12`).

`autoInlineOne` now collects parameter temps in strict left-to-right
`f.Parameters` order and snapshots any used argument `i` into a temp whenever a
later argument `j > i` writes a variable read by argument `i` or makes a
side-effecting call while argument `i` reads a global or makes a call.







## 52. The reachability sweep walks SelfFirst (G7.1)

`WalkStates`' `sweep` is written as a pre-order walker: its `*If`, `*While`,
`*For`, `*Block` and `*Jump` arms decide which children can execute and walk
only those.  It used to be driven `DepthFirst`, which in this tree visits every
child BEFORE the callback runs on the parent, so every arm ran after its whole
subtree had already been marked reached.  The guards were traversal no-ops (as
sections 30 and 31 recorded), and a function called only from `if (0)` or
`while (0)` was kept until a later fold removed the statement.  The sweep now
walks `SelfFirst`, so the arms ARE reachability decisions, and what that makes
them responsible for:

1. **Nothing may be marked before it is walked.**  `sweep` stops at a node
   that is already reached, so the old pre-marks (the default state, every
   statement of a block, the enclosing constructs in `walkUnbracedExit`) would
   now hide their subtrees.  They are gone; `sweep` marks each node itself.
2. **A `*Call` descends into its arguments** (`return true`) after walking the
   callee; with `DepthFirst` the arguments had already been visited.
3. **A `do` body always runs once**, so the `*Do` arm walks it
   unconditionally (G7.1.2; the old `isFalse` guard there was wrong, masked by
   the walk order).  A `while` walks its body unless the condition is constant
   false and the body holds no unscoped label, like `for`.
4. **A jump into a braceless body sweeps the enclosing constructs whole**
   (`walkUnbracedExit`).  That over-approximates -- it reaches statements
   before the label and the other arm of an `if` -- which is the safe direction
   for a reachability sweep, and it is exactly right for a loop, whose body
   runs again from the top after the condition is re-tested.
5. **Unreached statements are replaced through the walk chain**
   (`elideUnreached`), not `Parent()`, and the walk does not descend into
   them.  The sweep now leaves whole arms unreached, so this path replaces
   blocks and statements it never used to, and a stale parent pointer would
   misdirect the `Replace`.

A visible consequence: the body of `for (i = 0; 0; )`, which the parser
replaces with an empty statement, is now unreached and prints `{ }` instead of
`{ ; }`.

## 53. Function purity is classified to a fixpoint (G7.N1)

`CheckSideEfects` used to classify user functions in one declaration-order
pass and never revisit a verdict.  A call to a function still
`SideEffectUnknown` counts as an effect, so `a() { b(); }` was locked
`HasSideEffect` whenever `b` was declared after `a`, even when `b` was pure.
That was a missed optimization, not a miscompile: the error was in the
conservative direction.

It now iterates.  Each round settles every function whose verdict no longer
depends on an unclassified callee -- pure when the body has no effect even
counting unknown calls as effects (`sideEffectOf(body, true)`), impure when it
has one even counting them as pure (`sideEffectOf(body, false)`).  Neither
answer can be overturned by a later round: the first already assumes the worst
of every unknown callee, the second the best.  Whatever is left when a round
settles nothing calls only itself or others in the same state through bodies
that are otherwise pure, i.e. it is recursive; a recursion may not end, and an
unbounded one exhausts the stack, so those stay `HasSideEffect` -- exactly the
answer the single pass gave them.

## 54. Sweep re-sweeps a whole loop body on a jump's back edge (N2)

`Sweep`'s `sweepUnbracedExit` (optimize-sweep.go) is the climb out of a
braceless body a jump lands in.  Unlike `walkUnbracedExit` it is precise: it
marks the enclosing braceless blocks and `if`s reached WITHOUT sweeping them,
because the other arm of an `if` the jump lands in does not run.  That is right
until the climb meets a loop.  The back edge re-tests the condition and runs the
whole body again from the top, so everything in the body is reachable -- but
`Sweep(loop.Body)` stops at the first node already marked, which was the very
`if` the climb had just marked.  In

	jump L; while (n) if (n-- == 1) helper(); else @L;

`helper()` runs on the second iteration and was deleted.

What makes the fix valid: before sweeping a loop body the climb clears the
marks it set itself (and no others), so the sweep descends through them as it
would for a body entered from the top, then sets them again, so a construct the
re-sweep does not pass through (a statement after a `jump` in a multi-statement
braceless block) is still kept.  Clearing a mark can only make Sweep visit more,
never less, and every node it visits is marked before its children are swept,
so a jump back to the same label finds its `*Jump` already reached and the
recursion ends.  What would make it invalid: clearing marks set by anything
other than this climb, which could re-run a sweep the caller relies on having
finished, or dropping the re-mark.

## 55. UnwrapTerminatingElse: dropping `else` after a terminating `then`

When an `if` statement's `then` branch unconditionally transfers control away
(via `return` or `jump`), control can never fall through from `then` to `else`,
so `if (c) { ...; return; } else { B }` is semantically identical to
`if (c) { ...; return; } B` (`UnwrapTerminatingElse` in
`script/optimize-labels.go`).  In Second Life Mono, an `if/else` whose branches
both terminate forces method migration (`+269B` base plus per-slot migration
state and `cilReturnElsePenalty = 24B`), costing `-372B` on a 2-way
non-migrating `if/else return` (`452 -> 80` bytes) and `-388B` on a 3-way
value-returning `$switch` cascade (`500 -> 112` bytes), measured live via
`slbench`.

What makes the transform valid:

1. **Strict must-terminate predicate (`stmtMustTerminate`).** Only `*Return`,
   `*IReturn`, `*Jump`, a `*Block` whose `blockTail` satisfies
   `stmtMustTerminate`, and an `*If` with both arms satisfying
   `stmtMustTerminate` qualify.  Loops (`*While`, `*For`, `*Do`) return `false`
   because a loop may execute zero times or break out; `*StateChange` returns
   `false` because SL does not treat it as a syntactic return and may defer it.
   Checking `blockTail` ensures a label following a return (`return 1; @L; x = 2;`)
   is not treated as terminating.
2. **Scope preservation.** When `Else` is a `*Block` that declares local
   variables (`blockDeclares(eb)`), or a bare `*VariableDecl`, the braces around
   `Else` are preserved so declarations never widen into the enclosing block and
   collide with sibling names.  Live SL probe confirmed that a block-wrapped tail
   return `{ integer y = 2; return y; }` compiles cleanly and remains
   non-migrating (`64B`).
3. **Pass ordering with `ElideTailReturns`.** `UnwrapTerminatingElse` runs after
   `ElideTailReturns` so a void function's `if (c) { a(); return; } else { b(); }`
   has its redundant tail `return;` removed first rather than pinning it by
   unwrapping `else`.

What would make it invalid: reusing `returns()` from `optimize-check.go` (which
treats `while (cond) { return 1; }` as returning even when `cond` is false), or
splicing an `else` block that declares locals without checking `blockDeclares`.
(`test-unwrap-else`)

## 56. Statement-context reductions on `for`-loop init and step clauses

`mathStmt` (`script/optimize-math.go`) previously applied statement-context
strength reductions (`i++` -> `++i`, `i--` -> `--i`, `i = i + 1` -> `++i`,
`i *= 2` -> `i += i`, `i += 0` -> no-op) only to `*AStatement` nodes, skipping
`For.Expr1` (init) and `For.Expr3` (step).  In LSL, both `For.Expr1` and
`For.Expr3` (and every element of a comma-separated `*ExprList` in either
clause) evaluate strictly for side effects with their results discarded, just
like an `*AStatement`.  Live `slbench` measurement: `for (i = 0; i < n; i++)`
-> `++i` saves `-7` to `-8` bytes per `for` loop (`94 -> 87` additional,
`360 -> 352` first).

What makes it valid:
- Only `For.Expr1` and `For.Expr3` are passed to `mathForClause`; `For.Expr2`
  (the loop condition) is never touched because its value is tested.
- Each element of an `*ExprList` is rewritten in place with the same
  `mathStmtExpr` rules and `Read > 0` guards as `*AStatement`.
- In `Simplify`, individual elements removed from an `*ExprList` must satisfy
  `!hasSideEffect(e) && !mayFault(e)` so a faulting expression (e.g. `1 / x`)
  is never dropped.

What would make it invalid: applying `mathForClause` to `For.Expr2` (which would
turn `i++ < n` into `++i < n`), or dropping an `*ExprList` element without
checking `!mayFault(e)`. (`test-for-stmt-math`)

## 57. Bitwise-NOT reductions for `-1` (`4294967295`) and `0`-on-left symmetry

In 32-bit two's complement, `-1` is all-ones (`0xFFFFFFFF`), so `~x == 0` if
and only if `x == -1`, and `~x` is non-zero if and only if `x != -1`.  In
`mathBinop` (`script/optimize-math.go`):

- `x ^ -1` / `-1 ^ x` -> `~x` (all contexts, integer operands): bit-for-bit
  identical; `-5B/site` live in SL (`38 -> 33` additional).
- `x != -1` / `-1 != x` -> `~x` (boolean context only, integer operands):
  `-9B/site` vs `!= -1` (`42 -> 33`), `-5B/site` vs `^ -1`, plus eliminates the
  `-1` live evaluation-stack spill (`~40B`) when `x` is a call such as
  `llSubStringIndex(s, t)` or `llListFindList(L, k)`.
- `x == -1` / `-1 == x` -> `!(~x)` (all contexts, integer operands): `!`
  produces exact `0` or `1`; `-3B/site` (`39 -> 36`) plus eliminates the `-1`
  spill when `x` is a call.
- Mirror `0 == n -> !n`, `0 == llStringLength(s) -> s == ""`,
  `0 != llStringLength(s) -> s != ""`, `0 < llStringLength(s) -> s != ""`.

What makes it valid:
- Every `-1` rule checks the non-constant operand's type is strictly `INTEGER`
  (not `t.GetType() == INTEGER`, which is also true for `float == -1` and
  `list != -1`).
- `x != -1 -> ~x` is restricted to `isBoolContext(t)` because `~x` yields
  arbitrary non-zero integers rather than `1` when `x != -1`.
- The surviving operand `x` is evaluated once, in the same position; removing
  the constant `-1` cannot reorder any side effect or fault.

What would make it invalid: applying `~` to a `FLOAT` operand (`f == -1` is a
float comparison and `~f` is a type error), or applying `x != -1 -> ~x` outside
a boolean context (where `integer b = (x != -1)` requires `0` or `1`).
(`test-math-bitnot`)

## 58. Reordering binary expressions to minimize Mono call spills (`ReorderForSpills`)

LSL evaluates binary operators right-to-left (`L op R` evaluates `R` first,
leaving `R` live on the CIL evaluation stack while `L` runs).  When `L` contains
a function call, SL Mono allocates a migratable spill local (`~40-46B` per live
stack depth level) across the call.  `ReorderForSpills`
(`script/optimize-spill.go`) runs late in `Optimize` (after `Rewrite`,
`SubstituteSingleUseTemps`, and `RewriteListLiterals`) and performs two
rewrites:

1. **Right-associating strictly associative call chains**:
   `((A + B) + C) + D` -> `A + (B + (C + D))` for `STRING` `+` and `INTEGER`
   `+`, `*`, `&`, `|`, `^` when at least one operand in positions `0..k-3`
   contains a call.  Live `slbench`: 4-call string concat drops `860 -> 768`
   (`-92B`).
2. **Commuting `call op pure` -> `pure op call`**:
   e.g. `llGetSubString(s, 0, 0) == "+"` -> `"+" == llGetSubString(s, 0, 0)` and
   `llGetUnixTime() > dead` -> `dead < llGetUnixTime()`.  Live `slbench`:
   `if (llGetSubString(s, 0, 0) == "+")` drops `608 -> 556` (`-52B`).

What makes it valid:
- **Phase 1 preserves evaluation order 100% identically.** Both `((A + B) + C) + D`
  and `A + (B + (C + D))` evaluate `D`, `C`, `B`, `A` in that exact order even
  when operands have arbitrary side effects.  Only strictly associative,
  non-faulting `(op, typ)` pairs are included (`STRING` `+` and `INTEGER`
  `+`/`*`/`&`/`|`/`^`); `FLOAT` (rounding non-associativity), `VECTOR`
  (float components), and `LIST` (handled by `RewriteListLiterals`) are excluded.
- **Phase 2 preserves value and observable order.**
  - Operator commutation rejects `LIST !=` (which returns `len(L) - len(R)`,
    anti-symmetric rather than symmetric), `STRING +`, `LIST +`, `-`, `/`, `%`,
    `<<`, `>>`, and verifies `allowedOps[[3]KeyWord{swapped, rt, lt}] == b.GetType()`.
    `&&` and `||` do not short-circuit in LSL and commute safely once operand
    order is unobservable.
  - `canSwapRightPastLeft` requires `!containsCall(right)`,
    `!hasSideEffect(right)`, `!mayFault(right)`, all `LValue`s in `right`
    resolved, no global read in `right` when `stmtHasGlobalWritingCall(left)` is
    true, and no variable read in `right` written by `left`
    (`foldStmtWritesUID(left, src.Uid)`).
- Running late after `Rewrite` and `RewriteListLiterals` avoids interfering with
  left-heavy constant folding and list-chain construction, and makes both phases
  idempotent on re-compilation.

What would make it invalid: right-associating `FLOAT` `+`/`*`, commuting
`LIST !=`, commuting `call op pure` when `pure` reads a global mutated by a user
call in `left` or reads a local written inside `left`, or commuting when `right`
may fault (e.g. `10 / z` when `left` prints before the fault).
(`test-reorder-spills`)

## 59. Converting structured forward conditional jumps to `else` (`JumpToElse`)

`JumpToElse` (`script/optimize-labels.go`) rewrites structured forward
conditional jumps into `else` blocks:

- `if (c) { A; jump L; } B; @L;` -> `if (c) { A; } else { B; } @L;`
- `if (c) { jump L; } B; @L;` -> `if (c) ; else { B; } @L;` (which `Rewrite`
  immediately simplifies to `if (!c) { B; }` for all non-key conditions)

It also fires when `@L` is not directly in the same block `blk`, but
`fallThrough(blk)` is `@L` (so `B` is the remainder of `blk` after the `if`).
Once the last jump targeting `@L` is removed, `ElideDeadLabels` reaps `@L`.

Live SL `slbench` confirmed `if/else` has the exact same IL size as `if/jump`
(`52B vs 52B` on assignments; `80B vs 80B` even when `B` ends in `return`),
while removing jumps unlocks `MergeVars`, `ElideDeadInits`,
`SubstituteSingleUseTemps`, and `ReorderDecls` (all of which bail on
`hasJump(body)`).  On `samples/optimizer-test.lsl` under full-opt, removing all
4 remaining jumps saves `-271B` (`10727 -> 10456`).

What makes it valid:
1. **`ifNode.Else == nil` only.** Guaranteed after `UnwrapTerminatingElse`, and
   every firing strictly deletes a `*Jump` node, so `JumpToElse` and
   `UnwrapTerminatingElse` are strictly monotone and cannot oscillate.
2. **No labels moved into nested blocks (`!stmtsHaveLabel(B)`).** Second Life
   forbids jumping into a nested block; declining whenever `B` contains any
   `*Label` guarantees no jump target is ever moved to a deeper scope.
3. **Scope preservation (`!declsUsedIn(B, blk.Statements[k+1:])`).** Moving `B`
   into `else` narrows the scope of any local declared directly in `B`; refusing
   when any statement after `@L` references such a local prevents out-of-scope
   references.
4. **Loop boundary safety.** `fallThrough(blk)` returns `nil` on any loop
   ancestor, so a jump out of a loop is never rewritten across a loop boundary.
5. **Key-condition safety.** Empty-then rewrites emit `if (c) ; else { B; }` and
   delegate condition negation to `Rewrite`'s `complementCondition`, which
   preserves `if (k) ; else { B; }` for `KEY` conditions.

What would make it invalid: moving a live `*Label` in `B` into `else` when an
outer jump targets it, narrowing a local declared in `B` that is referenced
after `@L`, or crossing a loop boundary. (`test-jump-to-else`)

## 60. MergeVars Phase 3: same-block sequential local slot reuse

`MergeVars` (`script/optimize-varmerge.go`, enabled under `#pragma merge-vars`)
previously only merged locals in disjoint sibling blocks (Phase 1) and
reused parameter slots (Phase 2, which also returned early in 0-parameter
functions and events).  Phase 3 (`mergeSameBlockVars`) merges sequential
non-overlapping locals of the exact same type declared in the SAME `*Block`:
if local `a` declared at index `i` has no references in `blk.Statements[j+1:]`,
a later same-type local `b` declared at index `j > i` reuses `a`'s slot:

* `T b = a;` (copy-coalescing, preferred in pass 0): delete declaration `j`
  and rename all uses of `b` to `a` (zero extra store).
* `T b = expr;`: replace declaration `j` with `a = expr;` and rename `b -> a`.
* `T b;` (no initializer): delete declaration `j` if `overwritesBeforeRead`
  proves `b` is unconditionally overwritten before any read (checking direct
  `b = rhs` assignments and `for (b = rhs; ...)` initializers; for heap types
  `list`/`string`, only checking the immediately-following statement so the
  old heap object in `a` is released promptly); otherwise replace declaration
  `j` with `a = <zero>;` and rename `b -> a`.

This saves BOTH code space (`~41B` per eliminated migrating local slot;
`-22,869B` across 90 corpus scripts under `-P merge-vars`, `-23,374B` across
93 scripts under full-opt, zero regressions) AND runtime heap memory
(overwriting a dead `list`/`string` local allows Mono GC to reclaim the old
object before allocating the next one; live SL `slrun` measured `-13,440B`
peak heap on sequential 400-element lists, `32,448 -> 19,008B`).

What makes it valid:
1. **Jump-free body (`!hasJump(body)`).** Inherited from `MergeVars`; no
   control-flow jump can enter the block past `a`'s declaration or jump back
   to a reference to `a` from after `j`.
2. **Dead-after-`j` check (`!stmtsRefSource(blk.Statements[j+1:], srcA)`).**
   `a` has zero `*LValue` references (neither reads nor writes) anywhere after
   statement `j`, so overwriting `a` at statement `j` (after evaluating
   `vdB.Value`, which may itself read `a`) cannot affect any subsequent use of
   `a`.
3. **Exact type match and non-reference locals.** `vdA.Type == vdB.Type` keeps
   `string` and `key` strictly separate; `$reference` variables
   (`src.Referenced`) and structs (`StructName != ""`) are excluded.
4. **Inner-scope capture guard (`!nameShadowedInChildren`).** Refuses to
   rename `b -> a` if any nested block enclosing a use of `b` declares a
   different local named `a`.
5. **Conservative loop uninit guard (`!(vdA.Value == nil && inLoop)`).**
   Declines merging into an uninitialized local declared inside a loop body.
6. **Prompt heap release.** For `list` and `string`, `overwritesBeforeRead`
   inspects only `blk.Statements[j+1]` so `a = [];` / `a = "";` is emitted
   rather than keeping a dead heap object alive across intervening statements.

What would make it invalid: merging when `a` is still referenced after `j`,
allowing `string`/`key` to share a slot, renaming `b -> a` across a nested
shadowing `a`, or skipping zero-init when `b` may be read before assignment.
(`test-varmerge-sameblock`)

## 61. Direct-return fast path in `autoInlineOne`

When inlining a value-returning function `f` at a call site `c` that is
directly the expression of a `*Return` statement (`return f(args);`),
`autoInlineOne` previously fell through to the general strategy whenever `f`'s
body had multiple statements, multiple returns, or prepended parameter temps
-- declaring a `__result` variable, rewriting every `return e;` into
`__result = e; jump __end;`, and emitting `@__end; return __result;`.  In
addition to the `__result` migrating slot (`~41B`) and jumps/label, introducing
a `jump` caused `MergeVars`, `ElideDeadInits`, `SubstituteSingleUseTemps`, and
`ReorderDecls` to bail out on the caller.

`autoDirectReturnSite` (`script/optimize-autoinline.go`) detects when
`c.Parent()` is `*Return` with `ret.Expr == c`, the enclosing `*Function` has
`callerFn.Return == f.Return`, and `stmtTerminates(body)` holds.  In that
case `autoInlineOne` replaces `ret` directly with `body` (`*Block`), and
`siteSlots` / `siteSlotCount` omit the `__result` slot charge from the
auto-inline break-even model.

Live SL `slbench` measured `100B -> 88B` (`-12B`) on a small non-migrating
2-branch function, and `elslsize` measured `-58B` on a migrating function in
`fz125.lsl` (`-41B` migrating slot + store/load + jumps/label).

What makes it valid:
1. **Exact return type match (`callerFn.Return == f.Return`).** Every
   `return e;` inside `body` undergoes the exact same implicit return coercion
   and `float` narrowing in `callerFn` as it did in `f`.
2. **Syntactic termination (`stmtTerminates(body)`).** Guarantees every path
   through `body` syntactically returns (never falls off the end of `body`,
   never leaves a tail `jump` requiring a dummy terminator), so execution after
   `ret` is unreachable just as before.
3. **In-place replacement (`ret.Expr == Expression(c)`).** No sub-expression
   surrounds `c`, so there is no hoisting across sibling expressions and no
   evaluation-order change.
4. **Scoped block replacement.** `body` is a `*Block` whose locals and labels
   were already cloned and uniquely renamed, so replacing `ret` works cleanly
   both inside a `*Block` and as the bare body of an `if` (`if (c) return f();`).

What would make it invalid: applying when `callerFn.Return != f.Return`, when
any path in `body` can fall through without returning, or when `c` is only a
sub-expression of `ret.Expr`. (`test-autoinline-direct-return`)

## 62. First-evaluated single-use call-temp substitution

`SubstituteSingleUseTemps` (`script/optimize-substitute.go`) previously
rejected any write-once, read-once local whose initializer contained a call,
side effect, or potential fault (`containsCall`, `hasSideEffect`, `mayFault`),
because in general the single use can appear several statements later, inside
a branch/loop, or after sibling expressions.

When a compiler-synthesized temporary (`strings.HasPrefix(vd.Name, "__")`:
inliner `__v_*`, `$switch` `__sw__*`, `$getprims` `__gpnName`) has its single
read `use` in the **immediately-following statement** (`useAt == i + 1`) AND
`isFirstEvaluatedInStmt(b.Statements[useAt], use)` proves that `use` is the
VERY FIRST observable expression evaluated when that statement executes
(unconditionally once), substituting `vd.Value` at `use` cannot reorder any
call, side effect, mutable-state read, or fault.  Restricting the impure path
to `__*` temporaries captures all inliner, `$switch`, and `$getprims` call
temps (100% of corpus hits) while keeping user-written call locals readable
and preserving test-suite `_new_*` bindings.

Live SL `slbench` measured `468 -> 444` (`-24B`) on a minimal 1-local function
(`string t = llGetObjectName(); llOwnerSay(t);` ->
`llOwnerSay(llGetObjectName());`), and up to `~41B` per eliminated migrating
local slot.  On `samples/optimizer-test.lsl` under default optimization this
eliminates two inlined call temps for `-81B` (`13327 -> 13246`), and `-48B`
under full-opt on the corpus (`fz09.lsl` `-44B`, `fz99.lsl` `-4B`), zero
regressions.

What makes it valid:
1. **Exact LSL evaluation order in `isFirstEvaluatedInStmt`.** Walks upward
   from `use` to `b.Statements[useAt]`:
   - Binary operators evaluate RIGHT operand first; `use` is accepted on
     `parent.Right`, or on `parent.Left` ONLY when `parent.Right` is a
     compile-time constant literal (`isConstLiteral`: `*IntConstant`,
     `*FloatConstant`, `*StringConstant`, empty `*List`, or all-constant
     `*Vector`/`*Quaternion`), whose evaluation reads no state and cannot fault.
   - Plain assignment (`=`) is accepted ONLY when `parent.Left` is a non-field
     `*LValue` (`!lv.isField()`) and `use` is in `parent.Right`.  Compound
     assignments (`+=`, `-=`, `*=`, `/=`, `%=`) and field writes (`v.x = ...`)
     are rejected because they read `Left`, which a call in `vd.Value` could
     mutate if `Left` is a global.
   - Call arguments (`*Call`) and list literals (`*List`) evaluate LEFT to
     RIGHT; `use` is accepted at index `idx` only if every earlier element
     `0..idx-1` satisfies `isConstLiteral`.
   - Statement roots: only unconditionally-executed-once positions
     (`*AStatement`, `*VariableDecl`, `*Return`, `*If.Expr` with
     `!parent.LeftToRight`, and the first expression of `*For.Expr1`).
     Loops (`*While`, `*Do`, `*For.Expr2`/`Expr3`), conditional bodies
     (`*If.Body`/`Else`), and nested `*Block`s are rejected.
2. **All existing shape invariants preserved (`substitutableShape`).** Still
   requires `Read == 1`, `Write == 1`, exact type match
   (`vd.Value.GetType() == vd.Type`), non-reference/non-parameter/non-struct,
   and excludes `FLOAT`/`VECTOR`/`QUATERNION` (D46 narrowing; for `FLOAT` only
   under `#pragma keep-precision`, section 74).
3. **Shadowing guard (`!declaresAny(b.Statements[useAt], inputNames)`).**
   Prevents `integer x = inc(y); integer y = x + 5;` from substituting outer
   `y` into the initializer of a shadowing inner `y`.

What would make it invalid: substituting into a binop left operand with a
non-constant right operand, substituting into a compound assignment `g += x`
when `vd.Value` mutates `g`, substituting into a conditional branch or loop
condition, or ignoring `If.LeftToRight`. (`test-substitute-call-temp`)

## 63. Constant vector and quaternion hoisting in `HoistConstants`

`HoistConstants` (`script/optimize-hoist.go`, enabled under `#pragma hoist`)
previously only hoisted repeated scalar `*FloatConstant` literals (saving
3-4B/use at thresholds 14/11).  Constant `*Vector` and `*Quaternion` literals
are far larger in Second Life Mono because each inline occurrence pushes 3 or
4 `ldc.r4` constants and calls the `LSL_Types.Vector3` / `Quaternion`
constructor, whereas a global reference is a single `ldsfld`:

* **Vectors** (live SL `slbench`): global `vector g = <1,2,3>;` costs `68B`;
  each use saves `24-27B` (`<1,2,3>` saves `24B/use`, `<0,0,0>` saves
  `27B/use`).  Hoisted at `hoistVectorThreshold = 4` (`-28B` to `-40B` at
  N=4, `-172B` at N=10).
* **Quaternions** (live SL `slbench`): global `rotation g = <1,2,3,4>;` costs
  `84B` (`528B` with 1 use, `568B` with 2 uses -> `40B/use`); literal
  `<1,2,3,4>` costs `76B/use` (`480B` / `556B`).  Each use saves `36B/use`.
  Hoisted at `hoistQuatThreshold = 3` (`-24B` at N=3, `-60B` at N=4).

What makes it valid:
1. **Finite constant components only (`extractVecKey`/`extractQuatKey`).**
   Rejects non-constant components, NaN, and Inf.
2. **Negative-zero exclusion (`!(val == 0 && math.Signbit(val))`).** Skips
   vectors/quaternions containing `-0.0` because preserving `-0.0` emits a
   `(float)-0.0` cast that SL's global-initializer grammar rejects.  Exact
   integer components emit `*IntConstant` (`hoistCompExpr`) to match
   `Rewrite`'s canonical form for idempotent recompilation.
3. **Read-only global, exact float32 value.** Both a literal constructor and
   a global `vector`/`rotation` store the exact same 32-bit float components
   and are immutable value types in LSL.
4. **Global initializers and `$const` skipped (`skipForHoist`).** Never
   counts or replaces literals inside `$const` or global `*VariableDecl`
   initializers (including global `list` initializers), where SL requires
   constant literals rather than variable references.

What would make it invalid: replacing literals inside global variable
initializers or `$const`, collapsing `-0.0` and `+0.0`, or hoisting NaN/Inf
components. (`test-hoist-vec-quat`)

## 64. Parameter deduplication, local pool sharing, and metadata priority in `ShrinkNames`

`ShrinkNames` (`script/optimize-shrink.go`, enabled under `#pragma shrink-names`)
previously handed out one globally unique name per `*Source` across the whole
script.  In-world `slbench --extra=0` measurements (2026-12-12) of what an
identifier's name costs in SL Mono code:

* **Local variable names**: **0 bytes** (two 20-character locals in a
  migrating function measure the same 488 B as two 1-character ones).
* **Global variable names**: **~1 byte/char** (two 20-character globals: +36 B
  over two 1-character ones); user function names likewise (see
  `SLMemoryModel.md`).
* **Parameter names**: **1 byte/char + NUL per DISTINCT name** across the
  script.  Eight two-parameter functions with sixteen distinct 1-char
  parameter names measure 476 B; the same functions all using `a`, `b`
  measure 448 B (-28 B, 2 B per deduplicated name).  A parameter spelled like
  a global also shares its string (-4 B); one spelled like a user function
  does not.
* **Non-default state names**: **2 bytes/char per event handler** in the state
  (one handler: +36 B, two handlers: +76 B for +19 characters), plus 2
  bytes/char once if any `state X;` targets it; further transition sites add
  nothing per character.

`ShrinkNames` now:
1. Packs parameters per callable (`*Function` / `*Event`) into shared slots
   `paramSlots[0..maxParams-1]`, giving all callables' `k`-th parameter the
   same short name.  `test-event-9` (34 events with parameters) measures
   2484 B -> 2384 B in SL (-100 B).
2. Packs local variables per callable into shared slots
   `localSlots[0..maxLocals-1]`, allocated strictly AFTER all
   metadata-bearing symbols so 0-cost locals never push globals, functions,
   states, or parameter slots into 2-character names.
3. When metadata-bearing symbols exceed the available 1-character supply,
   ranks metadata items by bytes/char weight descending (a state weighs 2 per
   handler, +2 if targeted; everything else 1) so states keep 1-character
   names ahead of 1-byte symbols.

What makes it valid:
1. **Single disjoint generator across namespaces.** Global/function names,
   state names, `paramSlots`, and `localSlots` are all drawn from the SAME
   `shrinkGen` (which skips keywords, types, builtins, constants, events,
   all `@label` names, and all `$reference`-protected names).  Therefore:
   - No parameter can shadow a global variable, function, state, label, or
     `$reference`-protected identifier.
   - No local variable can shadow a parameter, global, function, state,
     label, or `$reference`-protected identifier.
   - Within any single function or event, every parameter `*Source` occupies
     a distinct `paramSlot` index and every local `*Source` (including
     nested-block locals) occupies a distinct `localSlot` index, so no
     same-callable collision or shadowing can occur.
2. **Declaration-site ownership only.** `localDeclOwner` is populated only on
   declaration nodes (`*Variable`/`*VariableDecl`) inside an enclosing
   `*Function`/`*Event`, never on `*LValue`/`*Call` references, so globals
   referenced inside functions are never misclassified as locals.
3. **Deterministic ordering.** Per-callable sorting by `Uid` then
   `(Read+Write)` desc / `Name` asc and commutative slot aggregations (`sum`
   frequency, `min` name) make output independent of Go map iteration order.

What would make it invalid: sharing names between parameters and globals or
between locals and parameters, reusing a name within the same callable, or
classifying a global referenced inside a function as a local.
(`test-shrink-metadata-priority`, `test-shrink-names`,
`test-shrink-name-supply`, `test-shrink-names-collision`)


## 65. Spelling zero-value declarations the cheaper way (`CanonicalZeroInits`)

`CanonicalZeroInits` (`script/optimize-zeroinit.go`) rewrites, on the final
tree, `integer x = 0;` -> `integer x;`, `vector v;` -> `vector v = <0, 0, 0>;`
and `rotation r;` -> `rotation r = <0, 0, 0, 1>;`, for globals and locals.
In-world `slbench` (2026-12-12), code bytes per declaration:

| spelling | local | global |
|---|---:|---:|
| `integer x = 0;` over `integer x;` | +4 | +4 |
| `vector v;` over `= <0, 0, 0>` | +10 | +8 |
| `rotation r;` over `= <0, 0, 0, 1>` | +12 | +12 |
| `float f = 0.0;` over `float f;` | 0 | 0 |

The vector and rotation results hold in migrating functions, non-migrating
functions and event handlers alike.  The local half was missing from the cost
model (`varDeclCost` priced a bare vector/rotation like the literal) and is
now charged.

What makes it valid:
1. **Same value.**  An uninitialized integer is 0, vector ZERO_VECTOR,
   rotation ZERO_ROTATION.  `<0, 0, 0>` has +0.0 components, the same as the
   default.  Only an `*IntConstant` of value 0 is dropped, so a `$no_fold(0)`
   or a call keeps its initializer.
2. **Same at every re-entry.**  A local declaration is an executable store
   and re-runs whenever control reaches it, bare or initialized (section 17,
   measured in SL for both forms).  So a declaration inside a loop or under a
   backward `jump` still starts at zero on every pass in both spellings.
3. **Runs last.**  It runs after every rewriting pass, just before
   `verifyGenerated`.  No pass that treats bare and initialized declarations
   differently sees the new spelling: `ElideDeadInits`,
   `SubstituteSingleUseTemps`, `MergeVars`, and `HoistConstants` (which
   would otherwise count the added `<0, 0, 0>` literals toward its hoisting
   threshold).
4. `$struct`-backed and elided declarations are skipped.  `float`, `string`,
   `list` and `key` are not touched.  A bare `key` is not `NULL_KEY`, and the
   others measured no difference.

What would make it invalid: dropping a non-constant or side-effecting
initializer, adding an initializer to a `key`, or running before a pass that
counts literals or distinguishes bare declarations.
(`test-zero-init-spelling`)

## 66. Caching repeated deterministic built-in calls (`CSEPureCalls`)

`CSEPureCalls` (`script/optimize-cse-calls.go`, optimize loop 2) replaces a
group of structurally equal calls to a deterministic built-in with one local
computed just before the statement holding the first call.  It generalizes
`CSENullaryBuiltins` (three nullary, script-invariant calls) to calls with
arguments.

Measured in SL with `slbench` (2026-12-12), whole function:

| shape | before | after |
|---|---:|---:|
| else-if chain on `llList2String(L, i)`, 2 calls | 804 | 756 |
| same, 3 calls | 916 | 820 |
| `llGetSubString(s, 0, 2)` twice in one expression | 664 | 568 |
| `llAbs(n)` in two statements | 544 | 564 |
| `llFabs(x)` in two statements | 588 | 596 |

Whether caching pays depends on the call and where it sits, so each rewrite
is tried in place, priced with the cost model (`CILFunctionCost` /
`CILEventCost` `RuntimeBytes`), kept only when that saves at least 8 bytes,
and undone otherwise.  The model predicts -43, -94, -73, +7 and +10 on the
five rows above.

What makes it valid:
1. **Determinism.**  Only callees in `cseDeterministicBuiltins` are cached:
   pure string, list and math functions whose result depends only on their
   arguments and that never raise a runtime error.  `NoSideEffect` is not
   enough: `llFrand`, `llGetTime` and `llGetPos` are side-effect-free and not
   deterministic, and `llModPow` sleeps.
2. **Stable arguments.**  Every argument is built from constants, variable
   reads, vector/rotation component reads, casts, list/vector/rotation
   literals, other such calls, and operators that cannot fail and write
   nothing (no `/`, `%`, assignment, `++` or `--`).  Equal keys mean the same
   variables by declaration (`*Source`), so a shadowing local never matches.
3. **Never speculative.**  The first call must be in the part of its
   statement that always runs when the statement runs: an expression
   statement, a declaration's initializer, a `return` value, an `if`
   condition or a `while` condition.  LSL has no short-circuit and no
   conditional operator; eLSL's short-circuit `if` (`LeftToRight`) is
   excluded.  Later calls may sit anywhere in the region, including in
   branches and loop bodies.
4. **Unchanged arguments across the region.**  Every statement from the
   first call's statement to the last call's statement, nested content
   included:
   - writes no variable an argument reads;
   - declares no variable of such a name;
   - contains no label, so no jump can enter the region past the cache;
   - when an argument reads a global, calls no user function (a user
     function may write any global).
   Built-in calls cannot write script variables.  The value is computed
   before the statement where the first call was.  Nothing evaluated in
   between can change the arguments, and the call has no effect to reorder.
5. **No list caching.**  A `list` result is never cached, because the local
   would keep the whole list alive for the rest of the block.  List-valued
   calls may still appear inside an argument.
6. Braceless bodies are skipped: they have no scope of their own, and a
   declaration cannot be a braceless body.

What would make it invalid: caching a call whose result depends on time,
randomness or world state; letting an argument be written between the
cached call and a later use; filling the cache on a path where the original
would not have made the call; or a label inside the region.
(`test-cse-pure-calls`)

**The gate can depend on the rest of the function (S27).**  The trial is
priced before `ReorderForSpills`, so an uncached `llList2String(L, i) == "a"`
still holds `"a"` across the call and the callable is charged a string spill
slot.  The spill is charged once per callable, per type (section 58), so
whether caching removes it depends on whether another statement needs the
same slot.  A two-call chain alone is cached on that credit; beside an
else-if chain on `h(n) == "x"` it is not.  SL measured the two-call chain,
once commuted, at 624 bytes cached and 624 uncached (slbench, 2026-12-17), so
both outcomes are size-neutral; neither is a correctness question.

### 66a. User functions (S26)

A call to a user function `f` is cached under the same rules, when
`cseUserPurity` accepts `f`.  Two calls with equal arguments must return
equal values, and moving the first call to just before its statement must be
unobservable.  "No side effect" gives neither, so the analysis asks more,
of `f`'s body and transitively of every function it calls:

1. **Writes nothing outside itself.**  Assignments, `++` and `--` only to its
   own parameters and locals; no state change.
2. **Deterministic.**  Calls only `cseDeterministicBuiltins` entries and
   other accepted user functions, so the result depends on the arguments and
   on the globals `f` reads (recorded, transitively).
3. **No recursion**, direct or mutual: a call cycle refuses every function
   on it.
3a. **Partial functions.**  A `while`, `do`, `for`, `jump`, label, `$break`
   or `$continue`, or a `/` or `%` that `divMayFault`, in the function or any
   callee marks it partial: it might hang or stop the script with a Math
   Error.  The hoist moves the call ahead of whatever its statement evaluated
   before it.  For a function that always returns that is invisible; for a
   partial one it is visible if the statement did something first
   (`n = f(x) + bump()` evaluates `bump()` first, right to left).  So a group
   whose cached expression calls a partial function starts only at a
   statement whose head expressions are effect-free below their root
   (`hoistSafe`): no assignment, `++`, `--`, faulting division, call to
   anything but a `NoSideEffect` built-in or an accepted, non-partial user
   function -- other copies of the cached call excepted.  The root call or
   assignment itself happens after its operands in both versions.  A head
   that fails this does not use up the key: a later statement holding the
   same call may start the group.  (Running out of memory is not modelled,
   as for the built-ins.)
4. **Known constructs only.**  The body walk accepts a fixed list of node
   types and refuses anything else, so a construct added later is refused
   until someone decides otherwise.
5. **Annotations.**  A script-written `$hasSideEffect` on `f`, on any user
   function it calls, or on a built-in it calls refuses it
   (`Source.Declared` records what the script wrote, which `SideEffect` cannot
   tell apart from the built-in lists and `CheckSideEfects`' inference).
   `$noSideEffect` is ignored: it says an unused call may be dropped, not that
   two calls agree -- a function reading `llGetTime` has no side effect -- and
   the body is available to decide.

The globals `f` reads join the names the arguments read: no statement in the
region may write or redeclare one, and while any is a global the region may
call no user function that is not itself accepted.  Calls to accepted
functions write nothing, so they no longer end a region; that applies to
built-in groups too.

**Float results.**  SL does not reliably narrow a returned float (section
68), and the cache is a float local, a float32 store.  Under `#pragma
keep-precision` a float `f` is cached only when every value it returns is
`floatSubstSafe` -- integer-typed returns included; by default it is cached
whatever it returns (S29, section 74).
SL narrows a returned value only when the function's body is tiny; from a
larger one even `return n;` or `return 16777217;` comes back wide (S28,
measured in world 2026-12-18), so `return 5;` qualifies and `return n;` does
not.  Without this, `float five(float a) { return a+a+a+a+a; }`
with `a = 0.1` turned `five(a) > 0.5` (TRUE in SL) into FALSE.  Vector and
rotation results are narrow already.

What would make it invalid: accepting a function whose result can differ
between two calls with equal arguments (a non-whitelisted built-in, a global
written in the region, an impure callee at any depth); hoisting a call that
may not return past something its statement did first; or caching a wide
float.  (`test-cse-user-calls`)

## 67. `llFabs` of a zero keeps its sign

SL's `llFabs(-0.0)` is `-0.0` (prints `-0.000000`), measured in world
2026-12-12 for a literal and for a variable; `math.Abs` clears the sign.  The
fold in `optimize-rewrite.go` used `math.Abs`, so an optimized script printed
`0.000000` where its source printed `-0.000000`.  The fold and the simulator's
`LLFabs` now both call `lslmath.LLFabs`, which returns a zero argument
unchanged, so `llFabs(-0.0)` folds to `-0.0` and the RESULT legs see SL's
answer.  The folded `-0.0` was checked in world as compiled text, along with
the other sign-of-zero rules `lslmath` carries for `llSin`, `llTan`,
`llAtan2` and `llPow`.  This is the same lesson as section 19: the sign of
zero is a value.  (`test-fold-negative-zero`)

## 68. A returned float is not reliably narrowed (C109, E-F5, S28)

**The fact.**  SL does NOT reliably round a float returned from a user
function to float32, and it does not reliably leave it unrounded either.
The likely reason is read from `lslcomp`, a port of a Linden compiler more than
ten years old, and is not measured; the compiler SL runs today may differ.
lslcomp's CIL declares every float function `float32` but computes its body in
float64 and `ret`s the float64 with no `conv.r4`; the CLI rounds to a declared
width only at a store, so what the caller sees is Mono's JIT's business.  The
behaviour itself is measured both ways in plain LSL:

- WIDE (E-F5, 2026-12-13): `float third() { return 1.0 / 3; }` gives
  `third() * 3.0 == 1.0` TRUE, and `float G(float a) { return a+a+a+a+a; }`
  with a run-time 0.1 gives `G(a) == 0.5` FALSE and `G(a) > 0.5` TRUE.
- NARROW (S28, 2026-12-18): a tiny `return a + 1.0;`, `return n;` or
  `return 16777217;` came back narrow in 200 of 200 calls, while the same
  returns from a larger body (a loop, a library call, four additions) came back
  wide in 199 or 200 of 200, the constant `return 16777217;` included.  A
  larger body still came back narrow now and then (s28e: 4 readings in 54),
  most often on the first call of a run, at positions that changed between
  runs.

So the type of the return expression decides nothing.  An INTEGER return is
not converted to float32 by the return: verify-d46 case 18, which had seemed to
show that, returned from a tiny body.  Whether the width follows the body's
size is a guess (E-F5's `third()` is tiny and came back wide); what is solid is
that both widths happen and the script cannot choose between them except by
storing the value in a float variable before returning it.  That pin follows
from the store rule (the variable holds a float32, the same number at either
width), and V15 (2026-12-19, v15b) measured it in three larger bodies, S28's
loop, four-add and library-call shapes: unpinned they came back wide in 597,
599 and 599 of 600 calls in three runs, and with `float r = <same expr>;
return r;` narrow in 600 of 600 in each.

The other stores are unaffected, and V15 measured each with a run-time
16777217 (v15a, v15d; 100 readings per form in each of 3 runs, every one
narrow): a local or global by initializer, assignment, compound assignment
(`+=` with a float or integer operand, `-=`, `*=`), `++` and `--`; a user
parameter, in a tiny and a larger callee and from an integer argument; a list
element (`[e]` and `L += e`, read with `llList2Float` and with
`llList2CSV`); a vector or rotation component (constructor and `v.x =`,
`q.s =`); `(string)`, which rounds and then prints seven digits; and
`(integer)`, which rounds and then truncates.  A `(float)` cast of a wide
float or a run-time integer stays wide (300 of 300).  The value of an
assignment EXPRESSION is not a store: for a local variable or a parameter,
`(a = e)`, `(c += x)` and `++c` give the unrounded double while the variable
holds float32; for a global or a component they give the float32 (S31, s31a;
section 74).

A BUILTIN's float result is float32, as `floatSubstSafe` assumes: V15 (v15c)
measured `llSqrt(2)`, `llPow(2, 0.5)`, `llVecMag`, `llVecDist` and `llPow(3,
16)` narrow in 500 of 500 readings per run, against a control that reads the
double.  A wide argument is rounded on the way in (`llFloor(big + one)`,
`llCeil`, `llFabs`, 600 of 600 per run).

**What follows: by default nothing (S29).**  A script cannot know the last bits
of a value that is not float32-exact, so by default the compiler does not keep
them either; see section 74.  Everything below is the `#pragma
keep-precision` rule, which must not change a value's precision in either
direction, and so must treat a return as possibly wide AND possibly narrow:
an expansion is exact only when the width cannot matter -- the value is
float32-exact (`floatSubstSafe`), or its consumer narrows it anyway
(`floatConsumerNarrows`).

- *Folding a return.*  A float literal is float32 in SL, so no literal can
  carry a double.  `Rewrite`'s `*Return` arm calls `foldFloatReturn`, which
  under the pragma folds only to a value whose double IS float32-exact (`0.5 +
  0.25` -> `0.75`; `-((float)-1e3000)` -> `1e3000`, since that double is an
  infinity), and leaves `1.0 / 3`, `0.1 + 0.2` and `1.0e30 * 1.0e30` as
  written.  By default it rounds like a store (`return 0.33333334;`) unless the
  rounding overflows or underflows (`f32Rounds`).
- *`floatConsumerNarrows`.*  A `*Return` is not a narrowing consumer.
- *`floatSubstSafe`.*  A call is already float32-narrow only when it is a
  BUILTIN (`GetFunction()` with no body).  A user call's value can be wide, so
  storing it rounds: `float x = f(); x * 3.0` is not `f() * 3.0`.  Every user of
  the predicate is on the conservative side -- the inliner's argument temps,
  `elideAssignments` keeping an assignment whose value is used,
  `listElemFoldOK` for `llList2Float` -- and costs at most a temp.  They ask it
  through `floatSubstOK`, which is true by default.
- *The auto-inliner (`autoInlineOne`, also `$inline`).*
  - The simple path (a body of one `return expr;`, no argument temps) splices
    `expr` where the call was.  The spliced expression is always full
    precision, an integer one included (the `(float)` cast is exact), and SL
    may return narrow, so under the pragma it is taken only when
    `autoFloatReturnSubstOK` (consumer narrows, or `expr` float32-exact).
    Otherwise it falls through to the general strategy, which refuses it too.
    Before S29 this path was taken for every float `expr` (E-F5's model), which
    the s28f probe showed wrong: a tiny `return a + 1.0;` came back narrow in
    SL, and the splice kept it wide.
  - The general strategy holds the result in a `__result` variable, and a float
    variable is a float32 store.  `autoFloatResultStoreExact` allows it only when
    the call's consumer narrows anyway (`floatConsumerNarrows`) or EVERY
    returned expression, integer-typed ones included, is float32-exact
    (`floatSubstSafe`; `return 5;` passes, `return n;` does not).  Before S29
    an integer return always passed; the s28g probe (`Z = Z + llAbs(0); return
    n;` with n = 16777217) came back wide in SL and the `__result` store
    rounded it.  Otherwise there is no LSL local that holds the value at both
    widths, the site is not inlined, and a `$inline` gets E7004 with a reason
    that says so.
  - Between the two: a one-`return` body that is not simple only because some
    arguments need temps takes `autoInlineHoistedArgTemps`.  The temps go in
    front of the enclosing statement and `expr` replaces the call, so there is
    no `__result`.  Under the pragma it, too, needs `autoFloatReturnSubstOK`
    (refuseFloatReturn otherwise), and since it is only reached when the
    `__result` store was refused, that means it never inlines there; by default
    it is taken where the body fits, and any other body falls back to the
    general strategy.  An integer `expr` gets the `(float)` cast the simple path
    gives it, since a real call converts.  It runs after every check the
    general strategy makes before moving code in front of a statement (loop
    condition, braceless body, `autoHoistConflicts` evaluation order, an
    enclosing block), and the temps are a subset of the body those checks saw.
    Each temp was registered in the cloned body's scope, which does not
    survive; it is removed from that scope and `uid2source` and re-registered
    in the enclosing block's scope, where it is now declared, and the reads in
    `expr` are repointed at the new Source.  So `CountVars`, `MergeVars`,
    `ReorderDecls` and `ShrinkNames` see an ordinary local of the block it sits
    in.  `test-inline-float-return-hoisted` runs the shape under merge-vars,
    reorder-decls, elide-assignments, shrink-names, unused-params, hoist,
    auto-inline, verify-output and verify-tree.
- *The call cache (`CSEPureCalls`, S26).*  `cseNarrowFloatReturns` is the same
  test as `autoFloatResultStoreExact` without the consumer: every return
  float32-exact, integer ones included.  The s28h probe is the regression.
- *elslsim.*  `callFunction` returns a float result unrounded and still
  converts an integer result to float32.  SL does neither consistently, so the
  simulator is no oracle for a float return that is not float32-exact: a
  RESULT test cannot show any of the above, and `test-keep-precision` pins the
  S28 probes by OUTPUT.  For script authors this is
  [Floats.md section 7](Floats.md#7-the-simulator-cannot-show-these-differences).

**What the pragma does not cover.**  If SL's width follows the body's size,
any pass that shrinks or grows a float function's body -- dead code, folding,
CSE, inlining INTO it -- can flip a return that is not float32-exact between
wide and narrow.  Measured: main's default optimization shrank `float
Ficall(integer n) { Z = Z + llAbs(0); return n; }` to `{ return n; }`, and SL's
result went from wide to narrow (S28, s28g, 2/2 runs).  No local rule on the
return expression prevents it, and when SL flips cannot be predicted, so the
pragma promises only what elslc's own transformations can see (S30).  A
developer keeps a function as written, so that SL returns what plain LSL would,
with `f(...) ${ ... }$` (U28: the body is emitted as written, never inlined,
its calls never cached); a store before the return pins it narrow under the
pragma or inside the `${ }$`.  Documentation/Floats.md says this for script
authors.

**What would make it invalid.**  Under the pragma, a rewrite that turns `float
r = e; return r;` into `return e;` (or the reverse) for a non-narrow `e`: the
first is narrow whatever width SL returns at and the second may not be.
`elideAssignments` keeps a consumed assignment unless `floatSubstSafe`, and
`SubstituteSingleUseTemps` refuses float locals outright -- both by default no
longer, so the store-before-return pin holds only under the pragma.
Tail-call elimination is unaffected: it turns the recursive call's ARGUMENTS
into parameter stores, which round as the call would, and leaves the returned
expression alone.

## 69. A compound assignment whose value is used reads its target (C103)

`CountVars` counts every assignment target as a WRITE and nothing else.  For a
compound statement that is the right answer: in `p += 1;` the old value of `p`
flows only into `p`, so if nothing else reads `p` the whole chain of stores is
dead and CheckVars removes it.  It is the wrong answer when the assignment's
VALUE is consumed -- `integer r = (p += 1);`, `llOwnerSay((string)(q += 1))`,
`if ((p -= 10) == 0)` -- because the old value of `p` then flows out to the
reader.  With `p` counted as never read, CheckVars dropped the compound
STATEMENT ahead of it (`p *= 3;`), and `r` came out 2 instead of 4.  Every
type was affected, locals and globals; a `p = p * 3` ahead was safe only
because its own right operand counted as a read.

The rule now: the target of a compound assignment (`+=` ... `>>=`, not `=`)
whose parent is anything other than a bare statement counts as a read as well
as a write (`compoundValueRead`, optimize-sweep.go).  A field target counts the
same way (`(v.x += 1)` reads `v`).  "Anything other than a bare statement" is
deliberately loose -- a for-clause list or a parenthesised statement counts as
consumed -- because the only cost of a spurious read is a store kept that need
not be; the cost of a missing one is a wrong answer.  A compound STATEMENT to
a variable nothing reads is still dead and still goes
(`test-audit-fixes-dataflow`, "a chain of compound statements nothing reads is
still dropped").

What would make it invalid: a pass that decides a store is dead from
`Source.Read` while reading the counts from a walk that does not apply this
rule, or a new assignment-shaped node (a new compound operator) that
`assignment[]` does not list.

## 70. A dead `x /= z` or `x %= z` is still a division (C104)

Section 16's rule -- a `/` or `%` whose divisor is not provably non-zero can
stop the script with a Math Error, so it is an effect -- was applied to the
binary operators only.  `divMayFault` answered false for `DIV_ASSIGN` and
`MOD_ASSIGN`, and the two places that remove a dead store by keeping only its
right operand did exactly that to `x /= z`: CheckVars (the variable is never
read) and `elideAssignments` under `-P elide-assignments`.  What was left was
`z;`, which is pure, and went too; a script that stopped in SL ran on.

`divMayFault` now answers for the compound forms with the same divisor test
(vector and rotation divisors cannot fault; a constant known non-zero cannot
fault), and both store-removal sites keep the whole store when it says yes.
Callers that already treated any assignment as an effect are unaffected.  The
kept form is the author's own statement, `x /= z;`, which keeps `x` declared;
`integer y = (x /= z);` with `y` unread becomes `x /= z;` (the unread `y`
still goes).  A literal `x /= 0` is kept too: SL compiles it and stops at run
time, and that is what the output does.  (Section 13 would have the compiler
refuse a division it knows faults; that is a diagnostic not made here, and
`x /= 0` was never refused.)

## 71. A skipped declaration stays, skipped, when code after a label names it (C105)

Dead-code removal deletes the statements between an unconditional transfer
(`jump`, `return`, a lowered `$continue`) and the next label.  When one of
them is a local DECLARATION and code after the label names the variable, the
deletion leaves that code naming an undeclared variable, and SL refuses the
script ("Name not defined within scope").  Both elision sites -- `Sweep`'s
(Optimize1) and `WalkStates`' -- now ask `keepSkippedDecl` first.

The declaration is kept IN PLACE, still between the transfer and the label,
so it is still skipped in the emitted script, and only its initializer is
dropped.  Each half of that is load-bearing:

  - Dropping the initializer is safe because it never runs, in SL or in the
    output: control cannot reach it.  Its side effects, if any, never
    happened.
  - Keeping it in place, rather than moving it to a point that runs, keeps the
    value SL gives a skipped local, which is NOT the zero value for every
    type.  Measured 2026-12-13 (RESULTS.md, D61): a skipped integer reads 0,
    but a skipped string or list is NULL and the script dies on its first use
    (`System.NullReferenceException: String must not be null`).  An executed
    `string s;` would give "" and run on -- the opposite of the Math Error
    rule, turning a script that stops into one that does not.  elslsim reads
    "" for a skipped string, so no RESULT case can tell the two apart; the
    OUTPUT case "a skipped string or list declaration stays skipped" pins the
    placement instead.

The test for keeping is syntactic: some LATER statement in the same block
names the variable.  The name cannot be used anywhere else (scope is the
block, and nothing before the declaration can name it), and if the later
mention is itself unreachable it goes in its own turn and CheckVars then
removes the unused declaration.  The kept declaration is marked reached so the
post-sweep elision does not replace it.  Downstream passes see a statement
between the jump and the label, and the jump-restructuring passes
(`JumpToElse`, `JumpToReturn`) leave such a body alone, which is the price of
keeping the declaration's position.

## 72. A store's kept right operand reads it round a back edge (C108)

`elideAssignments` (`-P elide-assignments`) drops a store by replacing
`x = rhs` with `rhs`, and asks, walking up to the declaring block, whether
anything reads `x`; the store itself and its own `rhs` are excluded, on the
argument that `rhs` runs before the store and so reads the OLD value.  That
holds in straight-line code.  Round a loop it does not: `rhs` runs again on
the next iteration and reads what this store wrote.  When `rhs` is removed
with the store (a pure `x = x + 1;` statement) it does not matter; when it
survives -- its value is consumed (`c = (g1 = c + 1)`, `g2 *= (d = ...)`) or
it has an effect -- the survivor reads a variable that no longer advances.
`for (...) { c = (g1 = c + 1); }` emitted `g1 = c + 1;` and `g1` came out 6
instead of 8.

The walk now keeps the store when the right operand survives, reads `x`, and
any construct between the store and the declaring block is a `for`, `while`
or `do`, or contains a jump (the same back edge spelled with a label; the
jump test is the coarse `containsJump` the VIgnored arm already uses).  A loop
ENCLOSING the declaring block is not a back edge for this purpose: going round
it re-runs the declaration, which re-zeroes (section 17).  What would make it
invalid: a rewrite of the store that does not keep the right operand -- then
the exclusion is sound again and this guard only costs a kept store.

## 73. A slice assignment evaluates its index before its value (C121)

`L[i] = v`, `L[i:j] = v`, `s[i] = v` and `s[i:j] = v` evaluate `i`, then `j`,
then `v`.  This is eLSL's own rule (standard LSL has no assignable indexed
expression) and it is the rule a struct-array element write follows.  The
lowering is where it can be lost, in two ways:

- `L[i] = v` lowers to `llListReplaceList(L, [v], i, i)`, and LSL runs call
  arguments left to right, so the VALUE ran first.  A value that calls
  something, or changes a variable the index reads (`L[g] = bump()`,
  `L[i] = i++`), was seen by the index.
- `HoistSliceAssignIndices` captures a side-effecting index in a temp declared
  in front of the statement.  It also captures the index of a slice READ in the
  value (`L[b()]`, which lowers to `llList2List(L, b(), b())`).  The walk meets
  the value's slices before the target's, so the value's temp was declared
  first and `L[a()] = L[b()]` ran `b` before `a`, while `L[a()] = b()` ran `a`
  first.

Now the pass declares the target's temps ahead of the value's (a job is
inserted before the jobs of slices inside its own `Value`, and after those of
slices inside its index, which its initializer contains), and it adds a temp for
a target index whenever the index and the value INTERACT
(`sliceEffectsInteract`): both are observable (a call that is not known to be
side-effect free, a write to a global), or one writes a variable the other reads
or writes, or one calls a user function while the other reads or writes a
global.  The test is syntactic and runs in Translate, before side-effect classes
exist, so a user function counts as able to write any global.  A pure index that
reads only locals never interacts with a call: a callee cannot reach the
caller's locals.  So the common shapes -- `L[i] = L[j]`, `L[i] = f(x)` with a
local `i`, `L[i] = llGetListLength(M)` -- keep their lowering with no temp.

A string replace needs the temp only when its value brings temps of its own,
because `llInsertString(llDeleteSubString(s, i, j), i, v)` already runs `i` and
`j` before `v`.

What would make this invalid: a lowering that moves the value ahead of an
index again (reordering the arguments of the `llListReplaceList` call, or a
pass that hoists the value out of the statement without hoisting the index with
it); or an `interact` test that says no when it should say yes.  The latter is
why a call to anything not provably side-effect free counts, and why an
unresolved name answers "unknown", which interacts with everything.

One placement cannot be done.  In a loop's repeated header (a `while` or `do`
condition, a `for` condition or step) a temp declared before the loop would pin
the entry value, so the existing lowering puts `(tmp = idx)` inline in the
start slot -- an expression INSIDE the `llListReplaceList` call, after the
value.  A list assignment there whose index and value interact is therefore
refused (`E3041`) instead of compiled in the wrong order.  A string replace is
unaffected: its start slot is already ahead of the value.

## 74. Float precision is kept only under `#pragma keep-precision` (S29)

**The policy (2026-12-18).**  A script cannot know the last bits of a float
value that is not float32-exact: SL evaluates in double and rounds at a store
(D46), and a returned value comes back at either width (section 68).  So by
default elslc does not keep them.  Every guard that declined an optimization
ONLY to keep them is waived by default and applies under `#pragma
keep-precision`, where the compiler must not change a value's precision in
either direction.  One helper asks the question: `(*yyLex).keepPrecision()`,
true under the pragma and for a nil lexer (a synthesized node with none: the
safe answer).  `floatSubstOK(lex, e)` guards dropping or adding a store of e:
`floatSubstSafe` under the pragma, and by default also `floatStoreInRange`
("A store's range" below).  `f32Rounds(lex, v)` says whether a fold may round
a double to float32.

`no-optimize` does not imply the pragma.  The passes that round do not run
there, and the one transformation that does, a forced `$inline`, must not
start refusing a call site (E7004) because optimization is off.

**Waived by default, applied under the pragma:**

- `FloatConstant.Binop`'s float32-exact fallback, at its consumer:
  `roundLiveFloatOperands` (Rewrite's `*Binop` arm) folds a constant float
  operand whose double is not float32-exact -- `1.0 / 3` in `x * (1.0 / 3)` --
  to the literal it rounds to, when the other operand is not constant.
- `foldFloatReturn`: by default a returned constant rounds like a store.
- `SubstituteSingleUseTemps` (`substitutableShape`): a float local is
  substituted, by default where its value stays in range (`floatSubstOK`, S32).
  VECTOR and QUATERNION stay excluded in both modes; their
  components are float32 already, and a component read of the temp would leave
  `<...>.x`, which the pass was never made to handle.
- `elideAssignments`, for a global or a component target only, a path no
  input reaches today: a consumed float assignment is replaced by its right
  operand (`assignValueIsRight`).  The value of `(G = r)` or `(v.x = r)` is r
  rounded, so r alone widens it: under the pragma only an r that is float32
  already, and by default also a constant r that rounds to a normal float32;
  any other r might overflow or underflow at the store, and is refused in both
  modes.  The pass runs for locals and parameters, with a plain variable
  target, and for those r alone is the value of `(x = r)` exactly (S31 s31a
  cases 1-11), so they are dropped in both modes: `(f = (float)n) -
  16777216.0` becomes `((float)n) - 16777216.0` under the pragma too (it used
  to ask `floatSubstOK`, which kept such a store for nothing).
- `listElemFoldOK`: `llList2Float` of a literal list folds to an element
  whose value stays in range (`floatSubstOK`, S32).
- The inliner's float argument temp (`needsTemp`, and `siteSimple`'s
  prediction of it), again only for an argument whose value stays in range
  (`floatSubstOK`, S32); a forced `$inline` takes the temp too, so it is the
  call as written, and is never refused for it.
- `autoFloatResultStoreExact`: by default a float `__result` store is made
  wherever it is needed.  The hoisted-argument-temps splice is still preferred
  where the body fits it, being smaller.
- The simple path's float condition (`autoFloatReturnSubstOK`).
- `cseNarrowFloatReturns` in the call cache.
- `foldFloatBoundary` on the right side of a float `=` whose value is used,
  when the target is a local or a parameter (`assignValueNarrows`, S31): see
  "An assignment's value" below.

S29 also made the pragma's rule match S28: an integer return goes through
`floatSubstSafe` in `autoFloatResultStoreExact`, and a return expression is
spliced into a consumer that does not narrow only when it is `floatSubstSafe`
(the simple path, `autoInlineHoistedArgTemps`).  See section 68.

**A store's range (S32, 2026-12-20).**  The default may change a value's last
bits, and nothing more.  A float32 store of a double past float32's range is
more: it makes the value an infinity, or a denormal with fewer bits, or 0.
Measured in SL (S32 s32a, 100 of 100 readings in 3 of 3 runs per case, all
values made at run time): with `a = 1e10`, a parameter `P(a * 1e30)`, a local
`float t = a * 1e30;`, a list element `[a * 1e30]` and `llFabs(a * 1e30)` (its
argument, its result, or both) each turn the value into Infinity, so `x * 1e-30` read after the store is
Infinity, while `(a * 1e30) * 1e-30` with no store is 1e10; `b * 1e-30` with
`b = 1e-10` becomes the denormal that reads 0.999995 for 1.0, and `b * 1e-60`
becomes 0.  elslsim gives exactly these readings.  Dropping such a store, as
the single-use substitution, the inliner's argument temp and the
`llList2Float` fold did by default for any value, turned SL's Infinity into a
finite number.  So by default `floatSubstOK` passes a value only when
`floatStoreInRange` proves that a store can change it in its last bits at
most, assuming the run-time values it reads are of sane magnitude (below).

`floatMag` bounds an expression: `hi` above every finite |v|, `lo` below every
nonzero |v|, whether v is never 0, a power-of-two `grid` that v is a multiple
of, and whether v is a float32 (so a multiple of its own float32 ulp).  The
leaves are a float32 value of unknown magnitude (a variable, a built-in's
result, a component, `(float)` of a string: up to `MaxFloat32`, a multiple of
2^-149), an integer expression (up to 2^31, a multiple of 1) and a constant;
`-`, parentheses and a no-op `(float)` cast keep the bounds, and `+ - * /`
combine them (`magBinop`).  A user function's result is unbounded, since it
may be any double (section 68), and so is anything not listed.  The value
passes when `hi` is below `f32StoreMax`, 2^102 short of where a store rounds
to an infinity, and either `lo` is at least 2^-126 or the grid is at least
2^-149: a nonzero multiple of 2^-149 below 2^-126 is already a float32
denormal, which the store keeps.  The grid survives double rounding, since a
value on grid g rounds to a double whose ulp is g or coarser; that is what
admits a sum of float32 values.  A sum of nonzero values that nearly cancel is
a multiple of the operands' float32 ulp at the larger lower bound, so `x +
48.0` is never below 2^-19 and `(x + 48.0) / 6.704` passes.  An infinity or a
NaN that e reads goes through e the same with or without the store, and the
store leaves it as it is, so only finite operands are bounded.

With every float32 a possible leaf (`f32Leaf`), `x + 1.0`, `x - 0.5`,
`n * 0.1`, `n / 3.0` (n an integer) and `(x + 48.0) / 6.704` pass, and
`a * 1e30`, `x * 2.0` and `x + y` (overflow), `x * 0.5` and `x / 3.0` (a
denormal x), and `f(x) / 3.0` for a user function f do not.  That is sound,
and it cost 4 corpus scripts one single-use float local each, 160 bytes of
code in all (with `-P enhanced`, 6 scripts and 248 bytes).

**Sane magnitudes (maintainer, 2026-12-20).**  So the default does not use
`f32Leaf`.  `floatStoreInRange` bounds a float32 run-time leaf with
`saneLeaf`: 0, or 2^-60 to 2^60 in magnitude (a multiple of 2^-83, the
float32 ulp at 2^-60), and `magSum` takes a sum of such values that nearly
cancels to be 0 or at least 2^-60 too (the `sane` flag), since otherwise
`x * 0.5 - (x * y) * 0.25`, whose operands are on no float32 grid, could not be
bounded away from zero.  This is an assumption about the script, not a
property of SL, made for the reason the Math Error policy is: a script whose
values come within a few products of float32's limits is rare, and refusing
every `x * y` and `x * 0.5` for it costs ordinary scripts their
substitutions.  It assumes nothing about a constant, so `a * 1e30` and
`t * 1e-30` keep their stores, nor about a user function's result, and two
sane factors are as far as it reaches: `x * y * z` (up to 2^180) keeps its
store.  Where it is wrong, the output differs from SL across overflow or
underflow: with a = 3e38, `float t = a + a; t - a` is Infinity in SL and 3e38
after `t` is substituted (`test-float-store-range` pins it by OUTPUT).  With
`saneLeaf` the corpus output is byte-identical to what it was before S32, in
the default and with `-P enhanced`.

`TestFloatMagSound` draws operands from each bound -- every float32, the sane
range, integers, constants -- near the edges and in nearly cancelling pairs,
and checks every double against `magBinop`'s bounds and the store against
`storeInRange`; for the sane kind it skips the nearly cancelling sums the
assumption excludes.  `TestFloatMagLines` pins the line for both leaves.
Under the pragma nothing changes: `floatSubstSafe` implies
`floatStoreInRange`, and the pragma asks only the former, so it makes no
assumption about magnitude.

**Not covered: a float function's return.**  The same line would apply where
the inliner holds a float function's result in its `__result` local, and where
the call cache keeps a float user function's result in a local, since each
adds a store.  It is not applied there, because a return is not a store whose
width SL fixes: s32a measured `return a * BIG;` from a tiny body come back as
Infinity (narrow) 100 of 100 times, and from a larger body finite (wide) 98,
98 and 99 of 100 times, so the source itself gives either answer, and
whichever width elslc's output picks, SL also picks for the source.  Applied
there it would change no corpus script, but it would stop caching
`five(a)` for `return a + a + a + a + a;` and refuse a forced `$inline` of a
multi-statement float function returning `t / 6.704` (E7004).  The simple
and hoisted splices (section 68) are the same question the other way.

**Kept in both modes**, because they model what SL does rather than decline
anything, and cost nothing: `foldFloatBoundary` at a store (for an
assignment, where its value is discarded, stored or rounded: see below),
`floatSlotConst`
(M6), `foldComponent`, `narrowFloatArg`, the builtin-result narrowing in the
call folds, `lowerStructWrite`'s float cast, the wide comparison fold in
`mathBinop`, and `sameConstExpr`'s wide comparison.  Also kept: `x / c` ->
`x * (1/c)` only for a power-of-two `c`, since the rewrite saves nothing;
the `(integer)` cast fold's agreement test, which is about a conversion
rather than precision (V15 has since measured it: SL rounds a wide double to
float32 before truncating, so `slFloatToInt` alone is SL's answer); and float
`x += 0`, which is about the sign of zero.

**An assignment's value (V15, S31).**  A float assignment rounds the
variable, but the value of the expression depends on the target.  Measured in
SL with run-time values, 100 of 100 readings in 3 of 3 runs per form (V15
v15a cases 37-39 and v15e; S31 s31a):

- a LOCAL variable or a PARAMETER: the value of `(a = e)`, `(a += x)`, `(a
  -= x)`, `++a` and `--a` is the unrounded double, and for `(a = n)` with an
  integer n the exact double of n.  `(a = big + one) - 16777216.0` is 1.0
  while a reads 0.0.
- a GLOBAL, or a vector or rotation COMPONENT, local or global: the value is
  the float32 the target holds.  `(G = big + one) - 16777216.0` and `(v.x =
  big + one) - 16777216.0` are 0.0.

(The lslcomp port of an old Linden compiler emits `<e>; dup; stloc` for a
local and `stfld`, then `ldfld`, for a global or a component, which would
explain the split.  That is read from lslcomp, not measured.)

So `Rewrite`'s `*Binop` arm, which folds the right side of a float `=` with
`foldFloatBoundary`, is exact when `assignValueNarrows` says the value is
rounded anyway: the target is a global or a component, or the value is
discarded (an expression statement, the first or third clause of a `for`) or
goes into another store (`floatConsumerNarrows`: a chained `b = (a = e)`, a
call argument, a list element, a vector component, `(string)`).  For a local
or a parameter whose value is used otherwise -- live arithmetic, a comparison,
a condition, a `return` -- the fold rounds a value SL keeps:
`(a = 1.0 / 3) * 3.0 == 1.0` is 1 in SL, and `(a = 0.33333334) * 3.0 == 1.0`
is 0 (v15e, 3/3 runs).  `foldFloatAssign` then treats the fold as it treats
a return's (`foldFloatReturn`): it is made when the double is float32-exact,
and by default also when it rounds to a normal float32 (`f32Rounds`), the
last-bits change this section allows.  An overflow to an infinity or an
underflow to zero is not made in either mode: `if (a = 1e-30 * 1e-30)` was
emitted as `if (a = 0)` by default before, which changes the branch, not the
last bits.  Inside `${ }$` no
fold is made in either mode.

Nothing else treats an assignment's value as rounded.  Constant propagation
does not fold through `(a = e)` (the outer expression keeps the assignment),
`evalFloatWide` refuses an assignment, the compound assignments and `++`/`--`
are not folded as stores, and `floatSubstSafe` answers false for a `=`, the
conservative side.  elslsim models both targets (`assignValue`), so a RESULT
test under the pragma catches a fold of a used local value
(`test-float-assign-value`).

**Why at the consumer.**  Rounding inside `FloatConstant.Binop` would round
every constant subtree bottom-up, including the operands of a fold that is
exact: `0.1 + 0.2 == 0.3` is FALSE in SL and in the wide comparison, and would
fold TRUE from a rounded `0.3`.  Rounding a tree only where a non-constant
operand consumes it leaves every fully constant tree to the folds that model SL
(the store, the comparison), and those save the same bytes.  For the same
reason `$const` values keep their expression: the rounding happens at a use.

**What a rounding may change.**  `f32Rounds` admits a double only when it rounds
to a NORMAL float32, so the rounding changes the last bits and not the value:
`1e30 * 1e30` (an infinity once rounded) and a product that underflows stay as
written.  What follows from the last bits is not bounded -- a comparison with a
variable can fall the other way -- and that is the policy.

**Measured (corpus, 347 scripts, 2026-12-18).**  Against main, the default
changed the output of 8 of the 154 scripts that compile without `enhanced`, all
smaller (884 bytes of code), and of 16 of the 217 that compile with `-P
enhanced`, 15 smaller and one the same size (1288 bytes); with
`enhanced,auto-inline`, 20 changed, 19 smaller (994 bytes).  None grew.  Under `keep-precision`
the output is byte-identical to main's in all three configurations: none of
S29's fixes fires on the corpus.

**What would make it invalid.**  A guard that is about something other than a
float value's last bits put behind the pragma (an evaluation-order rule, a NaN
or infinity, the sign of zero, a type); a default rounding that changes more
than the last bits; a store dropped or added by default for a value that the
store could overflow to an infinity or underflow to a denormal or 0 -- that
is, a `floatSubstOK` caller that skips `floatStoreInRange`, or a `floatMag`
bound that is not sound, such as a leaf it bounds that can hold a wider double
(a user function's result) or a combination that loses a case; or a keep-precision path that lets a transformation change
a float's width either way.  Tests: `test-float-store-range` (S32: each
dropped store of a value that can leave the range kept by default, with SL's
answer as a RESULT, and in-range values still substituted),
`TestFloatMagSound` and `TestFloatMagLines`, `test-keep-precision` (each guard in both
modes, and the S28 probes s28f, s28g and s28h pinned by OUTPUT under the
pragma), and the earlier guard tests, which now carry the pragma.

## 75. A method that uses the value of `integer *= float` is left as written (S31 follow-up)

**What SL does.**  Measured with slrun, every value fed in at run time, 3 of 3
runs (LOCAL/inworld-tasks/S31-followups-probe; `script/intmulfloat.go` has the
table):

- SL accepts `i *= f` with an integer `i` and a float `f`, and refuses `/=`,
  `+=`, `-=`, `%=` and `=` with those types.
- `i` gets `(integer)` of the product, rounded to float32 first: truncated
  toward zero, -2147483648 out of range at either sign.
- The expression is typed FLOAT: `integer k = (i *= f);`, `llAbs(i *= f)`,
  `(i *= f) % 2`, `~(i *= f)` and an integer function returning it are type
  errors.  `allowedOps` said INTEGER, following the rule that an assignment
  has its target's type; that was the one row SL breaks the rule for.
- A function or event handler that uses the value anywhere but as a
  statement, a `for` clause or a float function's `return` stops when it is
  called, before its first statement, with
  `System.InvalidProgramException: Invalid IL code` -- even when the use is in
  a branch that is never taken (20 forms).  A `return` of it, also through a
  `(float)` cast or a unary minus, runs and hands the caller NaN.

(Why is read from the lslcomp port of an old Linden compiler, not measured: it
leaves an int32 where every consumer expects a float, and Mono refuses that IL
when it compiles the method, at its first call.)

**The rule.**  `sealIntMulFloatBodies`, first in `Optimize`, seals the body of
every function and event handler with such a use (`intMulFloatUses`:
`ClassifyIntMulFloat` is `IntMulFloatFault` or `IntMulFloatRet`) as if the
author had written `${ ... }$` (section on U28).  `CheckIntMulFloat` warns
about each use in every mode (W9214, W9215).

**Why it is needed.**  Each of these changed what SL does with the script:
dropping a dead use (`if (FALSE) say((string)(i *= f));`), so a handler that
stopped on entry ran; inlining a function with a use into its caller, so the
caller stops on entry, before its own earlier statements; and the
auto-inliner's splicing of a returned `(i *= f)` into the caller, so a caller
that got NaN stops instead.  The first and third were seen before the fix.
Sealing keeps the body as `--noopt` emits it and makes the function one that
is never inlined and whose calls are never cached (`isSealedFunction`).  It
costs no working code: SL runs none of these methods but the NaN-returning one.

**What would make it invalid.**  A pass that creates a use of the value where
the source had none, outside a sealed body: a merge of `i *= f;` into the next
read of `i`, say.  `checkIntMulFloatSealed`, after `UnsealBlocks`, reports one
as internal error E7048.  Tests: `test-int-mul-float`, and
`simulator/intmulfloat_test.go` for the simulator's model.
