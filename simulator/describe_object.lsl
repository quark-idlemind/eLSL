//@ pre:

// describe_object.lsl
// Touch the object to print a elslsim world.json description to owner chat.
// Copy the output into a world.json file, then add "scripts" arrays by hand.
//
// Child prim positions are output relative to the root prim.
// Child prim rotations are output in local (root-relative) frame via PRIM_ROT_LOCAL.

string prim_type_name(integer t)
{
    if (t == PRIM_TYPE_BOX)      return "box";
    if (t == PRIM_TYPE_CYLINDER) return "cylinder";
    if (t == PRIM_TYPE_PRISM)    return "prism";
    if (t == PRIM_TYPE_SPHERE)   return "sphere";
    if (t == PRIM_TYPE_TORUS)    return "torus";
    if (t == PRIM_TYPE_TUBE)     return "tube";
    if (t == PRIM_TYPE_RING)     return "ring";
    if (t == PRIM_TYPE_SCULPT)   return "sculpt";
    return "box";
}

// Format a vector as a JSON array [x, y, z]
string fv3(vector v)
{
    return "[" + (string)v.x + ", " + (string)v.y + ", " + (string)v.z + "]";
}

// Format a rotation as a JSON array [x, y, z, s]
string fv4(rotation r)
{
    return "[" + (string)r.x + ", " + (string)r.y
         + ", " + (string)r.z + ", " + (string)r.s + "]";
}

// Escape backslashes and double-quotes for JSON strings
string jesc(string s)
{
    s = llDumpList2String(llParseStringKeepNulls(s, ["\\"], []), "\\\\");
    s = llDumpList2String(llParseStringKeepNulls(s, ["\""], []), "\\\"");
    return s;
}

integer strlen(string msg) {
    msg = llStringToBase64(msg);
    integer n = (len(msg) * 3) / 4;
    if msg[-1] == "=" {
        if msg[-2] == "=" {
            return n - 2;
        }
        return n - 1;
    }
    return n;
}

string saymsg = "\n";
say(string msg) {
    if strlen(msg + saymsg) > 1022 {
        llOwnerSay(saymsg);
        saymsg = "\n";
    }
    saymsg += msg;
}

default
{
    state_entry() {
        integer n = llGetNumberOfPrims();
        vector  root_pos = llGetPos();
        rotation root_rot = llGetRot();

        say("[");
        say("  {");
        say("    \"prims\": [");

        integer link;
        for (link = 1; link <= n; link++)
        {
            // PRIM_TYPE returns a variable-length list so fetch it alone
            integer ptype = llList2Integer(
                llGetLinkPrimitiveParams(link, [PRIM_TYPE]), 0);

            list p = llGetLinkPrimitiveParams(link, [
                PRIM_NAME, PRIM_DESC,
                PRIM_POSITION, PRIM_SIZE,
                PRIM_ROT_LOCAL
            ]);

            string   name = jesc(llList2String(p, 0));
            string   desc = jesc(llList2String(p, 1));
            vector   pos  = llList2Vector(p, 2);
            vector   size = llList2Vector(p, 3);
            rotation rot  = llList2Rot(p, 4);

            // Convert child world position to root-relative
            if (link > 1)
                pos = (pos - root_pos) / root_rot;

            string trailing = "";
            if (link < n) trailing = ",";

            say("      {"
                + "\n        \"type\": \"" + prim_type_name(ptype) + "\","
                + "\n        \"name\": \"" + name + "\","
                + "\n        \"desc\": \"" + desc + "\","
                + "\n        \"pos\":  " + fv3(pos) + ","
                + "\n        \"size\": " + fv3(size) + ","
                + "\n        \"rot\":  " + fv4(rot)
                + "\n      }" + trailing);
        }

        say("    ]");
        say("  }");
        say("]");
    llOwnerSay(saymsg);
    }
}
