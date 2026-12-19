#!/bin/sh
# migrate-rc.sh -- move eLSL config from the pre-rename names to the new ones.
#
# Since the lslparse -> eLSL rename, the tools read only the new names; the old
# ones are ignored (see NAMING.md):
#
#   ~/.lslrc                       ->  $XDG_CONFIG_HOME/elsl/elslrc
#   a project's .lslrc             ->  .elslrc in the same directory
#   $XDG_CONFIG_HOME/lslparse/     ->  $XDG_CONFIG_HOME/elsl/
#   $XDG_CACHE_HOME/lslparse/      ->  $XDG_CACHE_HOME/elsl/
#   $XDG_DATA_HOME/lslparse/       ->  $XDG_DATA_HOME/elsl/
#
# (each XDG variable defaulting to ~/.config, ~/.cache and ~/.local/share).
#
# Usage: migrate-rc.sh [-n] [DIR ...]
#
#   The user-wide file and directories are always migrated.  Each DIR is
#   searched, recursively, for project .lslrc files to rename.  -n only says
#   what would be done.
#
# Nothing is overwritten: when the new name already exists, the old one is left
# where it is and reported, and the exit status is 1.  The old and new files
# are then both there to compare by hand.

dry=
case $1 in
-n) dry=1; shift ;;
-h|--help) sed -n '2,/^$/s/^# \{0,1\}//p' "$0"; exit 0 ;;
-*) echo "usage: $0 [-n] [DIR ...]" >&2; exit 2 ;;
esac

rc=0
config=${XDG_CONFIG_HOME:-$HOME/.config}
cache=${XDG_CACHE_HOME:-$HOME/.cache}
data=${XDG_DATA_HOME:-$HOME/.local/share}

# move OLD NEW: rename OLD to NEW unless NEW exists.
move() {
	if [ -e "$2" ] || [ -L "$2" ]; then
		echo "skipped: $1 (the new name $2 already exists)" >&2
		rc=1
		return
	fi
	echo "$1 -> $2"
	[ -n "$dry" ] && return
	mkdir -p "$(dirname "$2")" && mv "$1" "$2" || rc=1
}

# note FILE: point out old names inside an rc file about to be migrated, which
# still have to be edited by hand.  Read before the move, so -n reports them too.
note() {
	[ -f "$1" ] || return
	if grep -e lslparse -e '\.lslrc' "$1" >/dev/null 2>&1; then
		echo "  $1 mentions an old name; edit these lines by hand:"
		grep -n -e lslparse -e '\.lslrc' "$1" | sed 's/^/    /'
	fi
}

# Directories first, so that ~/.lslrc lands in the moved config directory
# rather than in a fresh one that would block the move.
for base in "$config" "$cache" "$data"; do
	[ -d "$base/lslparse" ] && move "$base/lslparse" "$base/elsl"
done

if [ -f "$HOME/.lslrc" ]; then
	note "$HOME/.lslrc"
	move "$HOME/.lslrc" "$config/elsl/elslrc"
fi

for dir in "$@"; do
	if [ ! -d "$dir" ]; then
		echo "not a directory: $dir" >&2
		rc=1
		continue
	fi
	# -prune keeps the walk out of .git; the rest is every .lslrc file.
	# The loop runs in an explicit subshell -- some shells run the end of a
	# pipeline in a subshell and some do not, and this way all agree -- so
	# what it does to rc comes back out through its exit status.
	find "$dir" -name .git -prune -o -name .lslrc -type f -print | (
		while IFS= read -r old; do
			note "$old"
			move "$old" "$(dirname "$old")/.elslrc"
		done
		exit $rc
	) || rc=1
done

# The environment variables were renamed too; they cannot be moved from here.
for v in LSLPARSE LSL_HELPER_CONFIG LSL_HELPER_DATA LSL_HELPER_LAUNCHER \
	LSL_HELPER_LOG LSL_HELPER_TERMINAL; do
	if eval "[ -n \"\${$v+set}\" ]"; then
		echo "note: \$$v is set; the new name is in NAMING.md" >&2
	fi
done

exit $rc
