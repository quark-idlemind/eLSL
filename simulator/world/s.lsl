integer say(string s) {
	llOwnerSay(s);
	return 0;
}
default {
	state_entry() {
		list a = [say("1"), say("2"), say("3")];
		llOwnerSay("hello world");
	}
	touch_start(integer n) {
		llOwnerSay("Touch Start");
	}
}
