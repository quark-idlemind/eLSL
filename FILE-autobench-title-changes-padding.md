NEW -- `--title` changes a benchmark's padding, and the doc for `--ipad` says it
cannot; a title of a different length silently shifts every `-1` Size

`basePadding`'s doc comment (`cmd/autobench/main.go`) says the padding

    is a property of the benchmark's *shape* -- the harness plus --preamble,
    --postamble and --globals -- and not of the code under test, so every
    benchmark built on the same shape has the same base padding.

`--title` is missing from that list, and `buildScript` puts the title into the
script:

    title = `llOwnerSay("\nRESULT: TITLE=` + flags.Title + `");`

Strings cost 2 bytes a character, so the padding moves 2 bytes per character of
title.  Measured live 2026-08-06, same `--code 'f_CNT(){}'`, three searches:

    --title probe-empty       (11 chars)   Padding: 381
    --title fnempty1           (8 chars)   Padding: 389
    --title fn-empty-search   (15 chars)   Padding: 373

That is exactly -2 per character.  Handing 381 to `--ipad` while running an
8-character title reported `Size: 36` for a shape that measures 44 -- the error
is the padding error, byte for byte and in the same direction, which is what the
`checkIPad` failure text already warns about.

`--check-ipad` does NOT catch it.  It ran and passed on the wrong value, because
what it checks is that `pad` and `pad+1` straddle a block boundary -- and 381 and
382 straddle one for some OTHER shape.  Being a boundary is not being THIS
shape's boundary.

Impact: a session that measures the padding once and reuses it -- which is what
`--ipad` is for, and what the doc recommends -- gets a wrong Size on every probe
whose title happens to be a different length, with nothing in the output to say
so.  Copy mode is largely immune (it takes a difference of two readings at one
pad), so this shows up only in `-1` mode, which is the exact mode used to
produce the per-function constants in `sl_bench/results.md` Round 18.

Fix, in rough order of value:

  1. Take the title out of the measured script, or pad it to a fixed width
     before emitting it -- it is a label, not part of what is being measured.
  2. Failing that, name `--title` in the doc comment and make `--check-ipad`
     verify against the current shape rather than against any boundary.
