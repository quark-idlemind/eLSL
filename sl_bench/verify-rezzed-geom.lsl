// Rezzed-object wave (2026-06-17): position & geometry builtins that could not
// be ground-truthed while the automate test object was an attachment.
// Single rezzed default cube (0.5 x 0.5 x 0.5).  Placement-dependent values are
// emitted as RELATIONS (equalities) so the probe is independent of where the
// object happens to sit.  Rotation is snapshotted and restored.
//
// SL ground truth (2026-06-17 live, test object was a 0.25 m cube):
//   pos/rot local==root==world equalities all 1; scale <0.25,0.25,0.25>;
//   geomcenter <0,0,0>; bbox-identity AND bbox-yaw45 both
//   [<-0.125,-0.125,-0.125>, <0.125,0.125,0.125>] -- llGetBoundingBox is
//   OBJECT-LOCAL and rotation-INVARIANT for a single prim (the sim's
//   rotation-agnostic half-size box was correct after all); od-physics 0,
//   od-phantom 0, od-primcount 1, od-bodyshape -1.0, od-scale <0.25,0.25,0.25>,
//   od-root-is-self 1.  Surfaced that the sim's OBJECT_* numeric codes were
//   wrong (see verify-rezzed-objconsts.lsl).
default {
    state_entry() {
        rotation origRot = llGetRot();

        // --- local/root vs world equality for a single rezzed root prim ---
        llOwnerSay("\nRESULT: pos-eq-localpos " + (string)(llGetPos() == llGetLocalPos()));
        llOwnerSay("\nRESULT: pos-eq-rootpos " + (string)(llGetPos() == llGetRootPosition()));
        llOwnerSay("\nRESULT: rot-eq-localrot " + (string)(llGetRot() == llGetLocalRot()));
        llOwnerSay("\nRESULT: rot-eq-rootrot " + (string)(llGetRot() == llGetRootRotation()));

        // --- intrinsic geometry ---
        llOwnerSay("\nRESULT: scale " + (string)llGetScale());
        llOwnerSay("\nRESULT: geomcenter " + (string)llGetGeometricCenter());

        // --- bounding box: identity rotation, then a 45-deg yaw ---
        llSetRot(ZERO_ROTATION);
        llOwnerSay("\nRESULT: bbox-identity " + llList2CSV(llGetBoundingBox(llGetKey())));
        llSetRot(llEuler2Rot(<0.0, 0.0, PI_BY_TWO / 2.0>)); // 45 deg about Z
        llOwnerSay("\nRESULT: bbox-yaw45 " + llList2CSV(llGetBoundingBox(llGetKey())));
        llSetRot(origRot);

        // --- llGetObjectDetails on self: intrinsic fields only ---
        list d = llGetObjectDetails(llGetKey(), [OBJECT_PHYSICS, OBJECT_PHANTOM,
            OBJECT_PRIM_COUNT, OBJECT_BODY_SHAPE_TYPE, OBJECT_SCALE]);
        llOwnerSay("\nRESULT: od-physics " + llList2String(d, 0));
        llOwnerSay("\nRESULT: od-phantom " + llList2String(d, 1));
        llOwnerSay("\nRESULT: od-primcount " + llList2String(d, 2));
        llOwnerSay("\nRESULT: od-bodyshape " + llList2String(d, 3));
        llOwnerSay("\nRESULT: od-scale " + llList2String(d, 4));
        llOwnerSay("\nRESULT: od-root-is-self " + (string)(llList2Key(
            llGetObjectDetails(llGetKey(), [OBJECT_ROOT]), 0) == llGetKey()));

        // --- confirm restoration ---
        llOwnerSay("\nRESULT: restored-rot " + (string)(llGetRot() == origRot));
        llOwnerSay("DONE");
    }
}
