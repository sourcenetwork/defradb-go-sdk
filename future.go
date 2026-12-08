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

import "sync"

// QueryFuture is the result of a call to [Node.ExecuteQueryAsync] or
// [Transaction.ExecuteQueryAsync].
//
// Await blocks until DefraDB has answered. It may be called more than once;
// every call returns the same result.
type QueryFuture struct {
	done  chan struct{}
	once  sync.Once
	value string
	err   error
}

func newQueryFuture() *QueryFuture {
	return &QueryFuture{done: make(chan struct{})}
}

func (f *QueryFuture) complete(value string, err error) {
	f.once.Do(func() {
		f.value = value
		f.err = err
		close(f.done)
	})
}

// Done returns a channel that is closed when the query has completed.
func (f *QueryFuture) Done() <-chan struct{} {
	return f.done
}

// Await waits for the query to complete and returns its JSON response. A
// DefraDB failure is returned as an [*Error].
func (f *QueryFuture) Await() (string, error) {
	<-f.done
	return f.value, f.err
}
