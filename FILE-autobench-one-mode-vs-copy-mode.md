NEW -- `autobench -1` and `autobench` copy mode disagree by 3.7x on a call-heavy
shape, and `-1` mode cannot report a size larger than one 512-byte block

Same shape, same padding (389, measured by search and confirmed), same object,
2026-08-06, minutes apart:

    --code 'f_CNT(){llOwnerSay((string)llGetOwner());  x3 }'

        -1 mode      Size: 152     (Base mem 6436, Result mem 6948, pad 360)
        copy mode    Size: 560 +-7  (73 copies, so a 40KB difference of readings)

On a small shape they nearly agree -- `f_CNT(){}` reads 44 in `-1` mode and 38
+-0 in copy mode -- so this is not a constant offset.

`-1` mode's arithmetic is

    size = r.Test - baseMem - pad          with r.Test - baseMem == blockSize

which is `512 - pad`: it can only ever return a number in [0, 512].  A shape that
costs more than one block is out of its range by construction, and it does not
say so -- it returns `512 - pad` for whatever crossing the search happened to
find.  560 is over a block; 152 is what came back.

Two things are worth separating:

  - The **hard bound**: `-1` mode cannot measure anything over 512 bytes and
    should refuse rather than answer.  Anything with a couple of calls in it is
    already over (a single-call function measures ~340).
  - The **residual on small shapes**: 44 vs 38 on the empty function is inside
    the range and still disagrees.  Copy mode's 38 matches the model exactly;
    `-1`'s 44 does not.  Unexplained.  A candidate is the `+i` filler chain not
    costing exactly one heap byte per pad character, which is the calibration
    the whole of `-1` mode rests on.

This matters beyond the tool: the per-function constants in
`sl_bench/results.md` Round 18 -- the 297 migration base and the per-type local
migration costs -- were produced by autobench, and several of the shapes there
(`f(){llDie();}` at 336, the local-migration probes at 384-448) are over 512.
Re-measured in copy mode on 2026-08-06 they hold to within a few bytes, so the
constants themselves are fine; but if they were taken in `-1` mode they were
taken outside its range and agreeing was luck.

Repro: any `--code` with two or more calls in it, run both ways at the same
`--ipad`, titles held to the same length (see the separate `--title` entry).
