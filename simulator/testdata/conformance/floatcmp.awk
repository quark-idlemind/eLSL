# Float-tolerant line comparison for the conformance runner.
#
# Reads EXPECTED then GOT (two files, same line ordering).  Lines that are
# byte-identical pass.  Otherwise the lines match only if their non-numeric
# structure is identical AND every embedded number agrees: integers must match
# exactly, floats may differ by up to `eps` (absolute + relative).  Any line
# that still differs is printed (-expected / +got) and the script exits 1.
#
# Usage: awk -v eps=0.0001 -f floatcmp.awk expected got

BEGIN { if (eps == "") eps = 0.0001; bad = 0 }

FNR == NR { want[FNR] = $0; nwant = FNR; next }
          { got[FNR] = $0; ngot = FNR }

END {
	n = (nwant > ngot) ? nwant : ngot
	for (i = 1; i <= n; i++) {
		if (i > nwant) { printf("      + extra:   %s\n", got[i]); bad = 1; continue }
		if (i > ngot) { printf("      - missing: %s\n", want[i]); bad = 1; continue }
		if (want[i] == got[i]) continue
		if (!linematch(want[i], got[i])) {
			printf("      - %s\n      + %s\n", want[i], got[i]); bad = 1
		}
	}
	exit (bad ? 1 : 0)
}

function linematch(e, g,   ae, ag, ne, ng, i) {
	if (skel(e) != skel(g)) return 0          # non-numeric structure differs
	ne = nums(e, ae); ng = nums(g, ag)
	if (ne != ng) return 0
	for (i = 1; i <= ne; i++)
		if (!numclose(ae[i], ag[i])) return 0
	return 1
}

function skel(s,   r) { r = s; gsub(/-?[0-9]+[.]?[0-9]*/, "#", r); return r }

function nums(s, arr,   n) {
	n = 0
	while (match(s, /-?[0-9]+[.]?[0-9]*/)) {
		arr[++n] = substr(s, RSTART, RLENGTH)
		s = substr(s, RSTART + RLENGTH)
	}
	return n
}

function numclose(a, b,   d, m) {
	# integers (no decimal point on either side) must match exactly
	if (index(a, ".") == 0 && index(b, ".") == 0) return (a + 0 == b + 0)
	d = (a + 0) - (b + 0); if (d < 0) d = -d
	m = (a + 0); if (m < 0) m = -m
	if ((b + 0) > m) m = (b < 0) ? -(b + 0) : (b + 0)
	return (d <= eps + eps * m)
}
