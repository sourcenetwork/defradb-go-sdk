// Copyright 2026 Democratized Data Foundation
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

// Package defraerr holds the error types shared by the public SDK and its
// native binding package.
package defraerr

import "errors"

// Error is a failure DefraDB reported. Its Message is DefraDB's own error
// text.
type Error struct {
	Message string
}

// Error implements the error interface.
func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return "defradb: operation failed"
	}
	return e.Message
}

// New returns an [*Error] with message, or a generic one when message is
// empty.
func New(message string) error {
	if message == "" {
		message = "defradb: operation failed"
	}
	return &Error{Message: message}
}

// ErrSignRetryable is returned by a remote signer when the request did not
// reach its signer, or its answer did not come back. Signing the same bytes
// again is safe, so DefraDB may ask again. Any other error fails the
// signature.
var ErrSignRetryable = errors.New(
	"defradb: the remote signing request did not complete; signing the same bytes again is safe",
)
