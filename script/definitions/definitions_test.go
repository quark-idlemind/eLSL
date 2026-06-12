package definitions

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// minimalCache is the smallest input Read accepts: a leading comment line
// (Read skips to the first '#' then to end-of-line) followed by a YAML body.
const minimalCache = "#\nconstants:\n  TRUE:\n    type: integer\n    value: \"1\"\n"

// unreachableSource is a source URL that can never be fetched (the .invalid
// TLD is reserved by RFC 2606), so Load always falls into its fetch-failure
// path regardless of network state.
const unreachableSource = "https://lsl-definitions.invalid/lsl_definitions.yaml"

// When the source cannot be fetched, Load must fall back to an existing cache
// even if it is older than age, rather than returning an error (let alone
// panicking up the stack).
func TestLoadFallsBackToStaleCache(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "lsl_definitions.yaml")
	if err := os.WriteFile(cache, []byte(minimalCache), 0644); err != nil {
		t.Fatal(err)
	}
	// age=0 forces CheckCache to treat the cache as stale, so Load must try
	// the (unreachable) source and then fall back to the stale cache.
	defs, err := Load(unreachableSource, cache, 0)
	if err != nil {
		t.Fatalf("Load with unreachable source + stale cache: unexpected error %v", err)
	}
	if defs == nil || defs.Constants["TRUE"].Value != "1" {
		t.Fatalf("Load did not return the cached definitions: %+v", defs)
	}
}

// A fresh cache (younger than age) is used directly without touching the
// source at all.
func TestLoadUsesFreshCache(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "lsl_definitions.yaml")
	if err := os.WriteFile(cache, []byte(minimalCache), 0644); err != nil {
		t.Fatal(err)
	}
	defs, err := Load(unreachableSource, cache, time.Hour)
	if err != nil {
		t.Fatalf("Load with fresh cache: unexpected error %v", err)
	}
	if defs == nil {
		t.Fatal("Load with fresh cache returned nil definitions")
	}
}

// With no cache at all and an unreachable source there is nothing to fall back
// to, so Load returns an error (the caller turns this into a clean exit).
func TestLoadNoCacheReturnsError(t *testing.T) {
	cache := filepath.Join(t.TempDir(), "does-not-exist.yaml")
	defs, err := Load(unreachableSource, cache, 0)
	if err == nil {
		t.Fatalf("Load with unreachable source + no cache: expected error, got defs %+v", defs)
	}
}
