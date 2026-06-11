// Probe: does (float) string-cast treat "inf"/"nan" as PREFIXES, accepting
// trailing junk, or only exact tokens ("inf"/"infinity"/"nan")?
default {
	state_entry() {
		float a = (float)"infx";
		float b = (float)"-infx";
		float c = (float)"infinityblah";
		float d = (float)"nanblah";
		float e = (float)"-nanblah";
		float f = (float)"1e999";
		float g = (float)"-1e999";
		float h = (float)"infinit";
		float i = (float)"naan";
		llOwnerSay("RESULT:infx=" + (string)a);
		llOwnerSay("RESULT:-infx=" + (string)b);
		llOwnerSay("RESULT:infinityblah=" + (string)c);
		llOwnerSay("RESULT:nanblah=" + (string)d);
		llOwnerSay("RESULT:-nanblah=" + (string)e);
		llOwnerSay("RESULT:1e999=" + (string)f);
		llOwnerSay("RESULT:-1e999=" + (string)g);
		llOwnerSay("RESULT:infinit=" + (string)h);
		llOwnerSay("RESULT:naan=" + (string)i);
		llOwnerSay("DONE");
	}
}
