// llComputeHash across all documented algorithms.
default {
    state_entry() {
        llOwnerSay("\nRESULT: ch-md5 " + llComputeHash("abc", "md5"));
        llOwnerSay("\nRESULT: ch-md5sha1 " + llComputeHash("abc", "md5_sha1"));
        llOwnerSay("\nRESULT: ch-sha1 " + llComputeHash("abc", "sha1"));
        llOwnerSay("\nRESULT: ch-sha224 " + llComputeHash("abc", "sha224"));
        llOwnerSay("\nRESULT: ch-sha256 " + llComputeHash("abc", "sha256"));
        llOwnerSay("\nRESULT: ch-sha384 " + llComputeHash("abc", "sha384"));
        llOwnerSay("\nRESULT: ch-sha512 " + llComputeHash("abc", "sha512"));
        llOwnerSay("DONE");
    }
}
