#!/bin/ksh
# Run bench-kth scripts, up to 9 at a time (3 avatars x 3 groups of 4 objects).
# One whole script per invocation: each reading is self-contained (absolute
# llGetUsedMemory), so nothing is paired across runs.
# Usage: run-kth.sh OUTDIR FILE...
out=$1; shift
mkdir -p "$out"
n=0
for f in "$@"; do
    b=$(basename "$f" .lsl)
    /Users/claude/bin/automate --timeout 3m "$f" > "$out/$b.txt" 2>&1 &
    n=$((n+1))
    if [ $((n % 9)) -eq 0 ]; then wait; fi
done
wait
grep -h "running as\|RESULT" "$out"/*.txt | paste - - 2>/dev/null
