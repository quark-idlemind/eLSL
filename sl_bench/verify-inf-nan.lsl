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

		float inf1 = (float)"inf";
		float ninf1 = (float)"-inf";
		float nan1 = (float)"nan";
		llOwnerSay("RESULT:1:inf=" + (string)inf1);
		llOwnerSay("RESULT:1:inf=" + (string)ninf1);
		llOwnerSay("RESULT:1:an=" + (string)nan1);

		float inf2 = (float)"Infinity";
		float ninf2 = (float)"-Infinity";
		float nan2 = (float)"NaN";
		llOwnerSay("RESULT:2:Infinity=" + (string)inf2);
		llOwnerSay("RESULT:2:-Infinity=" + (string)ninf2);
		llOwnerSay("RESULT:2:NaN=" + (string)nan2);
		llOwnerSay("DONE");
	}
}
