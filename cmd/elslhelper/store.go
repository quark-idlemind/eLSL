package main

import (
	"log"

	"github.com/quark-idlemind/elsl/internal/store"
)

// newStore returns a Store for recording saved scripts, or nil if nothing
// would be retained.  See internal/store for the on-disk layout.
func newStore(cfg *Config, logger *log.Logger) *store.Store {
	return store.New(cfg.DataDir, cfg.Save, cfg.HistorySave, cfg.Mirror, cfg.History, logger)
}
