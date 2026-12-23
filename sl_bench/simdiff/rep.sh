#!/bin/sh
# rep.sh FILE.lsl [TIMEOUT] -- run one script eight times in SL at once and count the distinct transcripts.
d=$(mktemp -d); b=$(basename "$1" .lsl)
for i in 1 2 3 4 5 6 7 8; do cp "$1" "$d/$b$i.lsl"; done
python3 "$(dirname "$0")/slregion.py" --timeout "${2:-25s}" -j 8 "$d"/$b?.lsl > "$d/out" 2>&1 || cat "$d/out"
for i in 1 2 3 4 5 6 7 8; do grep "^$b$i.lsl:" "$d/out" | sed "s,^$b$i.lsl: *,," | tr '\n' ';'; echo; done | sort | uniq -c | sort -rn
rm -rf "$d"
