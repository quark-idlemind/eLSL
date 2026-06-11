// Probe: float32 cannot represent 2147483647 exactly (only 24-bit mantissa);
// the literal 2147483647.0 rounds to the nearest float32, which is 2^31 =
// 2147483648.0 -- one past INT_MAX.  Does (integer) of that literal then
// saturate to INT_MIN per the out-of-range rule, or does SL keep 2147483647?
default {
	state_entry() {
		float f = 2147483647.0;
		integer i = (integer)f;
		integer i2 = (integer)2147483647.0;
		llOwnerSay("RESULT:float=" + (string)f);
		llOwnerSay("RESULT:int-from-var=" + (string)i);
		llOwnerSay("RESULT:int-from-literal=" + (string)i2);
		llOwnerSay("DONE");
	}
}
