// Probe: does (float) string-cast handle an exponent suffix ("1e5") when
// there is NO decimal point, or only when one is present ("1.0e5")?
default {
	state_entry() {
		float a = (float)"1e5";
		float b = (float)"1.0e5";
		float c = (float)"2e3";
		float d = (float)"-1e2";
		float e = (float)"1e999";
		float f = (float)"-1e999";
		llOwnerSay("RESULT:1e5=" + (string)a);
		llOwnerSay("RESULT:1.0e5=" + (string)b);
		llOwnerSay("RESULT:2e3=" + (string)c);
		llOwnerSay("RESULT:-1e2=" + (string)d);
		llOwnerSay("RESULT:1e999=" + (string)e);
		llOwnerSay("RESULT:-1e999=" + (string)f);
		llOwnerSay("DONE");
	}
}
