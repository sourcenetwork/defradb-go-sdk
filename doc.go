// Copyright 2026 Democratized Data Foundation
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

// Package defradb embeds a DefraDB node in Go applications.
//
// The SDK wraps the C API of defradb.rs, the Rust implementation of DefraDB,
// through cgo. It mirrors the DefraDB Java SDK: the same classes, with the
// same methods named in Go's exported form, over the same native calls.
// Start with [NewNode].
//
// Calls are synchronous unless their name ends in Async. Most methods return
// the JSON DefraDB answers with and a non-nil [*Error] when DefraDB reports a
// failure. Every node must be closed with [Node.Close].
//
// The package needs cgo, a C compiler, and the native libdefradb library.
// Build it with ./build.sh against a defradb.rs checkout; see the README.
package defradb
