// Copyright 2026 Democratized Data Foundation
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

package defradb

import "github.com/sourcenetwork/defradb-go-sdk/defraerr"

// Error is a failure DefraDB reported. Its Message is DefraDB's own error
// text.
type Error = defraerr.Error

// ErrSignRetryable is returned by a [RemoteSigner] when the request did not
// reach its signer, or its answer did not come back. Signing the same bytes
// again is safe, so DefraDB may ask again. Any other error fails the
// signature.
var ErrSignRetryable = defraerr.ErrSignRetryable

func newError(message string) error {
	return defraerr.New(message)
}
