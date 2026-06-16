// Confident crypto: md5 (with nonce), sha256, hmac (base64).
default {
    state_entry() {
        llOwnerSay("\nRESULT: md5-0 " + llMD5String("Hello, Avatar!", 0));
        llOwnerSay("\nRESULT: md5-n " + llMD5String("test", 42));
        llOwnerSay("\nRESULT: sha256 " + llSHA256String("abc"));
        llOwnerSay("\nRESULT: hmac-sha1 " + llHMAC("secret key", "Hello, Avatar!", "sha1"));
        llOwnerSay("\nRESULT: hmac-sha256 " + llHMAC("key", "The quick brown fox", "sha256"));
        llOwnerSay("DONE");
    }
}
