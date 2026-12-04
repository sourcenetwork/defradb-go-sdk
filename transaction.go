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

import "github.com/sourcenetwork/defradb-go-sdk/internal/capi"

// Transaction is a DefraDB transaction, from [Node.TransactionCreate].
//
// It has the node's collection, document, index, lens, view, access-control
// and query methods; their writes become visible when Commit succeeds, and
// are dropped by Discard. Each method that takes an identity runs as that
// identity; with nil it uses the node's default authorization context.
type Transaction struct {
	store
}

func newTransaction(handle uintptr) *Transaction {
	return &Transaction{store: store{handle: handle}}
}

// Commit commits the transaction and releases its handle, whether or not the
// commit succeeds. It runs after every call made on the transaction before
// it, asynchronous queries included.
func (t *Transaction) Commit() (string, error) {
	return capi.TransactionCommit(t.handle)
}

// Discard discards the transaction and its writes, and releases its handle.
// It runs after every call made on the transaction before.
func (t *Transaction) Discard() {
	capi.TransactionDiscard(t.handle)
}
