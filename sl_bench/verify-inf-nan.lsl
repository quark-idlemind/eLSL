// This script shows how LSL handles NaN and Inf.
default {
	state_entry() {
		float inf = (float)"inf";
		float ninf = (float)"-inf";
		float nan = (float)"nan";
		llOwnerSay("RESULT:inf=" + (string)inf);
		llOwnerSay("RESULT:-inf=" + (string)ninf);
		llOwnerSay("RESULT:nan=" + (string)nan);
		inf = (float)"Infinity";
		ninf = (float)"-Infinity";
		nan = (float)"NaN";
		llOwnerSay("RESULT:Infinity=" + (string)inf);
		llOwnerSay("RESULT:-Infinity=" + (string)ninf);
		llOwnerSay("RESULT:NaN=" + (string)nan);
		llOwnerSay("DONE");
	}
}
