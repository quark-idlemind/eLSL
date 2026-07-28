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
while true; do 
	read name
	if [ ! "$name" ]; then
		break
	fi
	echo "	\$noSideEffect($name);"
done < NoSideEffect.txt
while true; do 
	read name
	if [ ! "$name" ]; then
		break
	fi
	echo "	\$hasSideEffect($name);"
done < HasSideEffect.txt
echo "\`)"
