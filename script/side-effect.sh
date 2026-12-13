#!/bin/sh

cat <<!
package script

// sideEffectSource is the pseudo-path the built-in side-effect declarations are
// pushed under (see scope.go).  ExpandPragmas keys on it to tell a generated
// declaration from one the user wrote.
//
// It lives HERE, in the generator, because it belongs to the generated file:
// when it was only hand-added to side-effect.go, regenerating that file dropped
// it and the package stopped compiling.
const sideEffectSource = "\$side effects\$"

var sideEffectSrc = []byte(\`
!
# Read each list to its end.  A blank line is skipped, not taken for the end:
# the loops used to stop at the first empty name, so a blank line silently
# dropped every function after it (CodeReview G1.5).  The `|| [ -n "$name" ]`
# keeps a last line that has no newline.
while read name || [ -n "$name" ]; do
	if [ -z "$name" ]; then
		continue
	fi
	echo "	\$noSideEffect($name);"
done < NoSideEffect.txt
while read name || [ -n "$name" ]; do
	if [ -z "$name" ]; then
		continue
	fi
	echo "	\$hasSideEffect($name);"
done < HasSideEffect.txt
echo "\`)"
