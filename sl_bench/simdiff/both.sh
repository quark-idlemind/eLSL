#!/bin/sh
# both.sh SIM ELSLC FILE.probe ... -- SL against elslsim, then SL against SL of elslc's output.
# SL's answers kept from an earlier run are used again if they are there.
sim=$1; elslc=$2; shift 2
here=$(dirname "$0")
for p in "$@"; do
	replay=; [ -f "$p.sl" ] && replay=--replay
	python3 "$here/simdiff.py" $replay --per 40 --sim "$sim" "$p" > "$p.sim.txt"
	echo "$(head -1 "$p.sim.txt")"
	python3 "$here/simdiff.py" --per 40 --replay --elslc "$elslc --norc -P auto-inline,elide-assignments,merge-vars" "$p" > "$p.opt.txt"
	echo "   compiled: $(head -1 "$p.opt.txt")"
done
