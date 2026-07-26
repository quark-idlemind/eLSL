#!/bin/sh
# LSL conformance suite for elslsim.
#
# Each <name>.lsl probe emits self-labeled "RESULT: label=value" lines.  The
# matching <name>.expected golden file holds the SAME lines captured from real
# Second Life (via ~/bin/automate).  This runner runs each probe through elslsim
# BOTH unoptimized (default) and optimized (-O) and compares each against the
# golden using floatcmp.awk (float values may differ within a small margin;
# integers and non-numeric text must match exactly).
#
# Real SL runs raw/unoptimized source, so unoptimized elslsim is the oracle.
# A failure WITHOUT -O is an elslsim runtime regression.  A failure only WITH -O
# means the OPTIMIZER changed observable behavior -- it must produce the same
# results as the unoptimized run (the point of the suite).
#
# Usage:  ./run.sh [path-to-elslsim] [eps]   (defaults: `elslsim` on PATH, eps=0.0001)
#
# Most rounds are compared as a SORTED set: evaluation order, where it matters,
# is encoded inside the value (e.g. addorder=421), so sorting loses nothing.
# The `state` round is order-sensitive and is compared in emission order.
#
# Regenerating a golden from Second Life:
#   automate ./NAME.lsl | sed 's/^[^:]*: //' | sort > NAME.expected   # (omit sort for state)

ELSLSIM="${1:-elslsim}"
eps="${2:-0.0001}"
dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)
tmp=$(mktemp)
dif=$(mktemp)
err=$(mktemp)
fail=0

# check NAME ORDERED OPT
#   ORDERED = yes (keep emission order) | no (sort)
#   OPT     = "" (default) | "-O"
check() {
	name=$1
	ordered=$2
	opt=$3
	label="$name${opt:+ $opt}"
	if [ "$ordered" = yes ]; then
		"$ELSLSIM" $opt "$dir/$name.lsl" 2>"$err" | grep 'RESULT:' | sed 's/.*RESULT: //' > "$tmp"
	else
		"$ELSLSIM" $opt "$dir/$name.lsl" 2>"$err" | grep 'RESULT:' | sed 's/.*RESULT: //' | sort > "$tmp"
	fi
	if awk -v eps="$eps" -f "$dir/floatcmp.awk" "$dir/$name.expected" "$tmp" > "$dif" 2>&1; then
		printf 'PASS  %-16s (%s probes)\n' "$label" "$(wc -l < "$dir/$name.expected" | tr -d ' ')"
	else
		printf 'FAIL  %s\n' "$label"
		[ -s "$err" ] && sed 's/^/      stderr: /' "$err"
		cat "$dif"
		fail=1
	fi
}

run_all() {
	opt=$1
	for t in eval-order operators flow builtins escapes json liststats unicode edge; do
		check "$t" no "$opt"
	done
	check state yes "$opt"
}

echo "== unoptimized (elslsim, default) =="
run_all ""
echo ""
echo "== optimized (elslsim -O) =="
run_all "-O"

rm -f "$tmp" "$dif" "$err"
echo ""
if [ "$fail" -eq 0 ]; then
	echo "ALL CONFORMANCE TESTS PASS (both modes match Second Life within float tolerance)"
else
	echo "CONFORMANCE FAILURES above."
	echo "  - failure WITHOUT -O: elslsim runtime diverges from Second Life."
	echo "  - failure only WITH -O: the optimizer changed observable behavior."
	exit 1
fi
