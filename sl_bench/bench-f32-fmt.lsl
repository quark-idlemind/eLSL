// Probe SL's float->string precision rule (hypothesis: round to 7 significant
// digits, then 6 decimal places).
default {
    state_entry() {
        llOwnerSay("\nRESULT: a " + (string)12345678.0);   // 7sig -> 12345680
        llOwnerSay("\nRESULT: b " + (string)123456.7);      // f32 123456.703 -> 123456.7
        llOwnerSay("\nRESULT: c " + (string)1234.5678);     // f32 1234.56775 -> 1234.568
        llOwnerSay("\nRESULT: d " + (string)0.12345678);    // -> 0.123457
        llOwnerSay("\nRESULT: e " + (string)2.2);           // -> 2.200000
        llOwnerSay("\nRESULT: f " + (string)3.1415927);     // -> 3.141593
        llOwnerSay("\nRESULT: g " + (string)1234567.5);     // 8 digits, half at 7th
        llOwnerSay("\nRESULT: h " + (string)(-16777217.0)); // -> -16777220
        llOwnerSay("\nRESULT: i " + (string)1.0000005);     // 7th-digit rounding
        llOwnerSay("\nRESULT: j " + (string)98765432.0);    // 7sig -> 98765430
        llOwnerSay("DONE");
    }
}
