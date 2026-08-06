NEW -- identical string literals intern for 0 marginal bytes; a varied 4-character
literal costs 10, and the heap model counts neither

Re-measured live 2026-08-06 because [[S10]] names it as a bench-design
constraint and every string probe in a copy-mode benchmark depends on it.
`autobench` copy mode, padding 389, titles held to 8 characters:

    f_CNT(){string x; x="skkk";}    49 +-0 bytes per copy   literal identical in every copy
    f_CNT(){string x; x="sCNT";}    59 +-0 bytes per copy   literal distinct in every copy

Ten bytes: two per UTF-16 character plus two.  The constraint holds -- a probe
whose literal is the same in all 512 copies measures the literal as free, and
nothing in the output says the measurement is vacuous.

Two things follow that are worth writing down beyond the benchmarking rule:

  - `~/bin/lslsize` models the identical-literal case exactly (49 measured
    against 50 modelled) and is 10 bytes low on the distinct-literal one.  The
    model has no term for user-string storage at all, because a literal lives in
    the PE's #US heap and not in any method body.  So it happens to be right for
    a script that says the same thing twice and wrong for one that does not.
  - It is a real optimizer fact, not just a measurement artefact: two occurrences
    of the same string literal in one script cost what one costs.  Any pass that
    would rewrite a shared literal into two different ones -- or that declines to
    unify two equal ones -- is trading 2 bytes a character.
