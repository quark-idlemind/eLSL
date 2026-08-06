NEW -- slrund keeps using a gRPC connection that silently lost its
authentication when slgod restarted, and every run fails until slrund is
restarted

Symptom, from any client of slrund (`autobench`, `slrun`, `slrunctl run`):

    slrund: rpc error: code = Internal desc = rpc error: code = Unauthenticated
    desc = not authenticated: call Login on this connection first

The inner error is slgod's (`server/login.go` in `quark-idlemind/slgo`), not
slrund's, so the caller's own login is fine and the message points at the wrong
end.  `slprobe`, which dials slgod directly, keeps working throughout -- which
is what makes this look like "live SL is up" when the run path is down.

Cause.  slrund's `slgoClient` makes its connection lazily and keeps it
(`cmd/slrund/slgo.go`).  slgo's auth is per-CONNECTION and deliberately has no
bearer token -- "the connection is the session".  gRPC's `ClientConn` re-opens
the underlying transport by itself when the peer goes away, and the new
transport has never called `Login`.  So a slgod restart leaves slrund holding a
`ClientConn` that reconnects happily and is unauthenticated forever.  `drop()`
exists for exactly this but is not reached: the failure arrives as an
application-level `Internal` from a call that succeeded at the transport layer.

Observed 2026-08-06: slrund started 2026-08-04 17:37 and worked; slgod was
restarted 2026-08-05 20:28; every slrund run after that failed.  `kill` and
restart of slrund fixed it immediately and nothing else was changed.

Fix candidates, cheapest first:

  - treat `Unauthenticated` (however nested) from the slgo backend as a link
    failure: `drop()` and retry once.  That is one `status.Code` check and it
    turns a manual restart into a hiccup.
  - or re-login on transport state changes rather than only at Dial.

Worth having because the failure mode is invisible from the client side and the
error text names the wrong participant.
