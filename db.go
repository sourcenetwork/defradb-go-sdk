package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"sync"
	"time"

	"github.com/sourcenetwork/defradb/acp/identity"
	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/event"
	"github.com/sourcenetwork/immutable"
)

// DB is a started node's database: Go DefraDB's `client.TxnStore` and
// `client.P2P`, with its event bus, so Go DefraDB's HTTP handler serves it.
// It is safe for concurrent use.
type DB struct {
	store
	events *relay
	closed sync.Once
}

var (
	_ client.TxnStore = (*DB)(nil)
	_ client.Txn      = (*Txn)(nil)
)

// openDB is the database the node handle ptr names, its events relayed to a
// Go bus. self is the identity the node was started with, if any; ids
// caches the identity handles its calls use and is freed on Close.
func openDB(ptr C.uintptr_t, self identity.Identity, ids *identities) (*DB, error) {
	var ident C.uintptr_t
	if self != nil {
		var err error
		if ident, err = ids.identityPtr(self); err != nil {
			return nil, err
		}
	}
	events, err := startRelay(ptr, ident)
	if err != nil {
		return nil, err
	}
	return &DB{store: store{ptr: ptr, self: self, ids: ids}, events: events}, nil
}

// Events is the database's event bus: update, merge-complete,
// replicator-completed, topic-peer-event and se-artifact-received events.
func (d *DB) Events() event.Bus {
	return d.events.bus
}

// Close stops the event relay and closes the database. Closing again does
// nothing.
func (d *DB) Close() {
	d.closed.Do(func() {
		d.events.stop()
		_, _ = result(C.defra_node_close(d.ptr), "close")
		d.ids.free()
	})
}

// GetNodeIdentityToken is a bearer token of the node's identity for
// audience, valid for a day, as Go DefraDB makes it; nil when the node has
// no identity.
func (d *DB) GetNodeIdentityToken(ctx context.Context, audience immutable.Option[string]) ([]byte, error) {
	if d.self == nil {
		return nil, nil
	}
	full, ok := d.self.(identity.FullIdentity)
	if !ok || full.PrivateKey() == nil {
		return nil, identity.ErrPrivateKeyNotAvailable
	}
	return full.NewToken(24*time.Hour, audience, immutable.None[string]())
}

// RebuildCollectionIndexes only checks the collection exists, as Go defra
// does: every write keeps the collection's indexes, so they never need
// rebuilding.
func (d *DB) RebuildCollectionIndexes(ctx context.Context, collectionName string) error {
	_, err := d.GetCollectionByName(ctx, collectionName)
	return err
}

// NewTxn begins a transaction; its writes land when it commits.
func (d *DB) NewTxn(readOnly bool) (client.Txn, error) {
	var opts C.DefraTransactionOptions
	if readOnly {
		opts.read_only = 1
	}
	r := C.defra_transaction_create(d.ptr, opts)
	defer C.defra_new_txn_result_free(&r)
	if r.status != 0 {
		return nil, ffiError("new_txn", C.GoString(r.error))
	}
	st := d.store
	st.txn = C.uintptr_t(r.txn_ptr)
	return &Txn{store: st, started: time.Now()}, nil
}

// Txn is a transaction: Go's `client.Txn`, a store whose writes land when
// it commits.
type Txn struct {
	store
	started time.Time
}

// ID is the transaction's handle.
func (t *Txn) ID() uint64 {
	return uint64(t.txn)
}

// StartTS is when the transaction began.
func (t *Txn) StartTS() time.Time {
	return t.started
}

// Commit commits the transaction.
func (t *Txn) Commit() error {
	_, err := result(C.defra_transaction_commit(t.txn), "commit")
	return err
}

// Discard discards the transaction: nothing it wrote lands.
func (t *Txn) Discard() {
	C.defra_transaction_discard(t.txn)
}
