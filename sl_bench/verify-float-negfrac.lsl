// Probe: does (float) string-cast of a negative number with a fractional
// part apply the sign to the whole value, or only to the integer part
// (e.g. is "-1.5" -1.5, or -1 + 0.5 = -0.5)?
default {
	state_entry() {
		float a = (float)"-1.5";
		float b = (float)"-0.25";
		float c = (float)"-1.5e2";
		float d = (float)"-2.75";
		llOwnerSay("RESULT:-1.5=" + (string)a);
		llOwnerSay("RESULT:-0.25=" + (string)b);
		llOwnerSay("RESULT:-1.5e2=" + (string)c);
		llOwnerSay("RESULT:-2.75=" + (string)d);
		llOwnerSay("DONE");
	}
}
