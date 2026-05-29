// Round 2: flow control.  Each probe traces its path into a string and
// reports it.  Covers if/else-if, while, do-while, for (incl. comma
// init/incr), nested loops, jump (fwd/back/break/continue), dangling else,
// and early return.  State transitions are tested separately.

integer classify(integer n) {
    if (n < 0) return -1;
    if (n == 0) return 0;
    return 1;
}

default {
    state_entry() {
        // ---- if / else ----
        { string r; if (5 > 0) r = "T"; else r = "F"; llOwnerSay("\nRESULT: if_true=" + r); }
        { string r; if (-5 > 0) r = "T"; else r = "F"; llOwnerSay("\nRESULT: if_false=" + r); }

        // ---- else-if ladder ----
        { integer n = 2; string r;
          if (n == 1) r = "one"; else if (n == 2) r = "two"; else if (n == 3) r = "three"; else r = "many";
          llOwnerSay("\nRESULT: elseif=" + r); }

        // ---- dangling else binds to inner if ----
        { integer a = 1; integer b = 0; string r = "x";
          if (a) if (b) r = "ab"; else r = "a_notb";
          llOwnerSay("\nRESULT: dangling=" + r); }

        // ---- while ----
        { integer i = 1; integer s = 0; string seq = "";
          while (i <= 5) { s += i; seq += (string)i; i++; }
          llOwnerSay("\nRESULT: while_sum=" + (string)s);
          llOwnerSay("\nRESULT: while_seq=" + seq); }

        // ---- do-while runs body once even if cond false ----
        { integer i = 10; string seq = "";
          do { seq += (string)i; i++; } while (i < 10);
          llOwnerSay("\nRESULT: dowhile=" + seq); }

        // ---- for ----
        { integer i; string seq = "";
          for (i = 0; i < 5; i++) seq += (string)i;
          llOwnerSay("\nRESULT: for_basic=" + seq); }

        // ---- for with comma init / incr ----
        { integer i; integer j; string seq = "";
          for (i = 0, j = 10; i < 3; i++, j--) seq += (string)i + "/" + (string)j + ";";
          llOwnerSay("\nRESULT: for_comma=" + seq); }

        // ---- nested loops ----
        { integer i; integer j; string seq = "";
          for (i = 0; i < 3; i++) for (j = 0; j < 2; j++) seq += (string)(i * 10 + j) + ";";
          llOwnerSay("\nRESULT: nested=" + seq); }

        // ---- jump forward (skip) ----
        { string out = ""; out += "a"; jump skip; out += "b"; @skip; out += "c";
          llOwnerSay("\nRESULT: jump_fwd=" + out); }

        // ---- jump backward (loop) ----
        { integer i = 0; string seq = "";
          @top; if (i < 3) { seq += (string)i; i++; jump top; }
          llOwnerSay("\nRESULT: jump_back=" + seq); }

        // ---- jump out of nested loop ("break") ----
        { integer i; integer j; string seq = "";
          for (i = 0; i < 3; i++) { for (j = 0; j < 3; j++) { if (i == 1 && j == 1) jump done; seq += (string)(i * 10 + j) + ";"; } }
          @done;
          llOwnerSay("\nRESULT: jump_break=" + seq); }

        // ---- jump as "continue" within for ----
        { integer i; string seq = "";
          for (i = 0; i < 5; i++) { if (i == 2) jump cont; seq += (string)i; @cont; }
          llOwnerSay("\nRESULT: jump_cont=" + seq); }

        // ---- early return from function ----
        llOwnerSay("\nRESULT: ret_neg=" + (string)classify(-5));
        llOwnerSay("\nRESULT: ret_zero=" + (string)classify(0));
        llOwnerSay("\nRESULT: ret_pos=" + (string)classify(7));

        llOwnerSay("DONE");
    }
}
