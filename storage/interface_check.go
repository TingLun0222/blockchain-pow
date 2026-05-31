package storage

import "github.com/bc-pow/eth-pow/core"

// Compile-time assertion that *DB implements core.Store.
var _ core.Store = (*DB)(nil)
