#!/bin/ksh
# Compile the whole corpus with a given elslc and record, per script, the
# emitted text (timestamp masked) and the inline decisions -P show-inlines
# prints.  Usage: corpus-check.sh ELSLC OUTDIR [EXTRA-PRAGMAS]
#
# TWO TREES, each its OWN compile root: a src.lsl row compiles from
# $CORPUS (default ~/src.lsl), a src.elsl row from $CORPUS/src.elsl, with
# the path AS WRITTEN.  Includes are root-relative, so resolving one tree's script
# against the other tree's headers builds a DIFFERENT PROGRAM.  Outputs are
# keyed by tree/path, because the same basename occurs in both trees.
CORPUS=${CORPUS:-$HOME/src.lsl}
elslc=$1; out=$2; extra=$3
mkdir -p "$out"
while IFS='	' read -r tree path kind; do
    case "$kind" in header|include) continue ;; esac   # not compiled alone
    case "$tree" in src.elsl) root=$CORPUS/src.elsl ;; *) root=$CORPUS ;; esac
    case "$kind" in
        *-root) dir=$root ;;
        *)      dir=$root/$(dirname "$path") ;;
    esac
    P="show-inlines"
    case "$kind" in enhanced*) P="enhanced,$P" ;; esac
    if [ -n "$extra" ]; then P="$P,$extra"; fi
    key=$(echo "$tree/$path" | tr '/ ' '__')
    ( cd "$dir" && "$elslc" --norc -P "$P" "$root/$path" ) \
        > "$out/$key.out" 2> "$out/$key.err"
    grep -v '\$timestamp' "$out/$key.out" > "$out/$key.txt"
    rm -f "$out/$key.out"
done < "$CORPUS/MANIFEST.tsv"
