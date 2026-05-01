#!/bin/sh

cat <<!
package script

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
