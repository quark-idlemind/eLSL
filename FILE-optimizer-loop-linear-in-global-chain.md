NEW -- the first optimize loop needs one iteration per link of a reverse-ordered global constant chain, so 48 links exhaust the 50-iteration limit and the compile is refused

Out-of-order global initializers are a supported eLSL feature -- `README.md:540`
says "both declared later" of exactly this shape, and the chain folds away
completely.  But each iteration of Optimize's first fixpoint loop resolves only
ONE link of it, so the iteration count is linear in the length of the chain and
a long enough chain hits `optimizeLoopLimit`.

## Repro

    $ n=48; { i=$n; while [ $i -ge 1 ]; do echo "integer v$i = v$((i-1)) + 1;"; i=$((i-1)); done
              echo "integer v0 = 1;"
              echo "default { state_entry() { llOwnerSay((string)v$n); } }"; } > chain.lsl
    $ elslc chain.lsl
    chain.lsl:0:0 E7044: internal error: optimizer loop 1 did not converge on this
    script after 50 iterations ...
    exit 1

47 links compile.  48 do not.  The boundary is exact and the growth is 1:1: at n
links the loop takes n + 3 iterations (measured at n = 10, 30, 40, 60, 80).

Before this batch the same input crashed with `panic: looping` and no message.
E7044 is the give-up diagnostic, not this defect; see the branch that added it.

## What it is not

Not oscillation.  The loop is making real progress every iteration, just one
link of progress.  Nothing undoes anything, and the answer it converges to (for
a short enough chain) is correct: 10 links compiles to `llOwnerSay("11")`.

## Where to look

The constant table the folds consult is filled in DECLARATION order while the
dependencies of a reverse-ordered chain run against that order, so a pass sees
`v48 = v47 + 1` before it has learned that `v47` is constant.  The forward-order
chain -- the same 80 globals written the other way round -- converges in 3
iterations regardless of length, which is what makes the ordering the variable
rather than the size.

`orderHoistedInits` (`script/optimize-init.go:361`) already computes exactly the
dependency order this needs, for the NON-constant case; it runs between the two
loops, long after the folds have finished.  Whatever fills the constant table
does not have an equivalent.

## Measured headroom for the limit

Over the whole `./script` suite (13457 compiles) the deepest script takes 8
iterations of the first loop and 4 of the second.  Over the 984 files of
`/Users/prb/src.lsl`, 6 and 2.  So nothing real is near 50 and raising the limit
would only move the cliff; the ordering is the fix.

---

Found 2026-08-06 by the batch-20 agent while answering C63 part 2's "try to make
it fire".
