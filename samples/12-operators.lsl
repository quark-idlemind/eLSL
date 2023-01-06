// Full set of X= operators

example() {
	int i;

	i = 1;
	i += 2;
	i -= 3;
	i *= 4;
	i /= 5;
	i |= 6;
	i &= 7;
	i ^= 8;
	i <<= 9;
	i >>= 10;

	say(%"%{i}");
}

// example() {
//     integer i;
//     i = 1;
//     i += 2;
//     i -= 3;
//     i *= 4;
//     i /= 5;
//     i = i | 6;
//     i = i & 7;
//     i = i ^ 8;
//     i = i << 9;
//     i = i >> 10;
//     llOwnerSay((string)i);
// }
