// Rezzed-object wave (2026-06-17): mass / ground / water / region geometry.
// Single rezzed default cube (0.5 x 0.5 x 0.5, volume 0.125 m^3).  The mass
// formula (sim uses volume*1000) is the headline unvalidated guess.  No state
// is mutated, so no restoration is needed.
//
// SL ground truth (2026-06-17 live, test object was a 0.25 m cube, vol 0.015625):
//   scale <0.25,0.25,0.25>; mass 0.156250 (= volume * 10); massmks 15.625000
//   (= mass * 100 = volume * 1000 kg, water density); objmass 0.156250 (== mass);
//   ground 22.023400 (real region terrain -- the sim models a flat configurable
//   ground, default 21, so this is environment data, not a sim bug); water
//   20.000000 (matches sim default); regioncorner <269824,253952,0> (region
//   placement -- configurable, not a bug).
default {
    state_entry() {
        llOwnerSay("\nRESULT: scale " + (string)llGetScale());
        llOwnerSay("\nRESULT: mass " + (string)llGetMass());
        llOwnerSay("\nRESULT: massmks " + (string)llGetMassMKS());
        llOwnerSay("\nRESULT: objmass " + (string)llGetObjectMass(llGetKey()));
        llOwnerSay("\nRESULT: ground " + (string)llGround(ZERO_VECTOR));
        llOwnerSay("\nRESULT: water " + (string)llWater(ZERO_VECTOR));
        llOwnerSay("\nRESULT: regioncorner " + (string)llGetRegionCorner());
        llOwnerSay("DONE");
    }
}
