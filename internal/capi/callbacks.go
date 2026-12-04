// Copyright 2026 Democratized Data Foundation
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

package capi

// This file is the only one that exports Go functions to C. Its cgo
// preamble must contain declarations only: cgo copies it into more than one
// translation unit. The declarations of the exported functions, and the
// DefraDB types they bridge, live in bridge.h and bridge.c.

/*
#include <stdint.h>
*/
import "C"

import (
	"errors"
	"reflect"
	"sync"
	"sync/atomic"
	"unsafe"

	"github.com/sourcenetwork/defradb-go-sdk/defraerr"
)

// These are the statuses defra.h defines for the keyring callbacks.
const (
	// keyringNotFound is DEFRA_KEYRING_NOT_FOUND: no key has that name.
	keyringNotFound = 1
	// keyringFailed is any other non-zero status: the keystore failed or is
	// locked, and the node must not start.
	keyringFailed = 2
)

// signRetryable is DEFRA_SIGN_RETRYABLE from defra.h: the status an
// asynchronous signature completes with when it did not reach the signer or
// its answer did not come back.
const signRetryable = 2

var (
	nextHandle atomic.Uint64

	// queryFutures maps an asynchronous query's context handle to the
	// completion function its result calls. The native callback removes the
	// entry.
	queryFutures sync.Map // uintptr -> func(string, error)

	// replicationFilters maps a node's replication-filter handle to the Go
	// filter. The node releases the handle when it closes.
	replicationFilters sync.Map // uintptr -> ReplicationFilter

	// peerKeyrings maps a node's keyring handle to the Go keyring. The node
	// releases the handle when it closes.
	peerKeyrings sync.Map // uintptr -> PeerKeyring

	// remoteSigners maps a signer's handle to the Go signer. A signer stays
	// registered for the life of the process: a node keeps signing through
	// it after the identity handles that named it are freed.
	remoteSigners sync.Map // uintptr -> RemoteSigner

	// signerHandles deduplicates pointer-shaped signer instances, so
	// registering the same instance again gives the handle DefraDB already
	// knows. Func-shaped signers are always registered afresh.
	signerHandlesMu sync.Mutex
	signerHandles   = map[signerKey]uintptr{}
)

type signerKey struct {
	typ reflect.Type
	ptr uintptr
}

func newHandle() uintptr {
	return uintptr(nextHandle.Add(1))
}

func registerQueryFuture(complete func(value string, err error)) uintptr {
	handle := newHandle()
	queryFutures.Store(handle, complete)
	return handle
}

func RegisterReplicationFilter(filter ReplicationFilter) uintptr {
	if filter == nil {
		return 0
	}
	handle := newHandle()
	replicationFilters.Store(handle, filter)
	return handle
}

func ReleaseReplicationFilter(handle uintptr) {
	if handle != 0 {
		replicationFilters.Delete(handle)
	}
}

func RegisterPeerKeyring(keyring PeerKeyring) uintptr {
	if keyring == nil {
		return 0
	}
	handle := newHandle()
	peerKeyrings.Store(handle, keyring)
	return handle
}

func ReleasePeerKeyring(handle uintptr) {
	if handle != 0 {
		peerKeyrings.Delete(handle)
	}
}

func RegisterRemoteSigner(signer RemoteSigner) uintptr {
	if signer == nil {
		return 0
	}
	value := reflect.ValueOf(signer)
	if value.Kind() == reflect.Ptr && !value.IsNil() {
		key := signerKey{typ: value.Type(), ptr: value.Pointer()}
		signerHandlesMu.Lock()
		if handle, ok := signerHandles[key]; ok {
			signerHandlesMu.Unlock()
			return handle
		}
		handle := newHandle()
		signerHandles[key] = handle
		signerHandlesMu.Unlock()
		remoteSigners.Store(handle, signer)
		return handle
	}
	handle := newHandle()
	remoteSigners.Store(handle, signer)
	return handle
}

// defraGoQueryResult receives an asynchronous query's result. The C
// trampoline calls it on the DefraDB worker that finished the query, then
// frees the result. It must return promptly and never panic into C.
//
//export defraGoQueryResult
func defraGoQueryResult(context C.uintptr_t, status C.int, errPtr *C.char, valuePtr *C.char) {
	defer func() {
		_ = recover()
	}()
	completeQueryResult(uintptr(context), int(status), C.GoString(valuePtr), C.GoString(errPtr))
}

// completeQueryResult is the Go side of the result callback, without C
// strings, so it can be tested.
func completeQueryResult(context uintptr, status int, value, errMsg string) {
	entry, ok := queryFutures.LoadAndDelete(context)
	if !ok {
		return
	}
	complete, ok := entry.(func(value string, err error))
	if !ok {
		return
	}
	switch status {
	case 0, 2:
		complete(value, nil)
	default:
		complete("", defraerr.New(errMsg))
	}
}

// defraGoReplicationFilter answers whether to keep a replicated document. It
// runs on DefraDB's database workers and network threads, synchronously, so
// it must be quick and safe for concurrent use. A panic refuses the
// document: a filter fails closed.
//
//export defraGoReplicationFilter
func defraGoReplicationFilter(
	context C.uintptr_t,
	collectionID, collectionName, docID, fieldsJSON *C.char,
) (keep C.int) {
	defer func() {
		if recover() != nil {
			keep = 0
		}
	}()
	if replicationFilter(
		uintptr(context),
		C.GoString(collectionID),
		C.GoString(collectionName),
		C.GoString(docID),
		C.GoString(fieldsJSON),
	) {
		return 1
	}
	return 0
}

// replicationFilter is the Go side of the filter callback, without C strings,
// so it can be tested.
func replicationFilter(context uintptr, collectionID, collectionName, docID, fieldsJSON string) (keep bool) {
	defer func() {
		if recover() != nil {
			keep = false
		}
	}()
	entry, ok := replicationFilters.Load(context)
	if !ok {
		return false
	}
	filter, ok := entry.(ReplicationFilter)
	if !ok {
		return false
	}
	return filter.Keep(collectionID, collectionName, docID, fieldsJSON)
}

// defraGoKeyringGet reads the key stored under name for the keyring context
// names. It runs on the node's network edge thread while the node starts, so
// it must be quick and must not call back into DefraDB. Writing out_key is
// safe because it points into C memory; the Go keyring's slice is copied
// before this returns.
//
//export defraGoKeyringGet
func defraGoKeyringGet(
	context C.uintptr_t,
	name *C.char,
	outKey *C.uchar,
	outKeyCapacity C.uintptr_t,
	outKeyLen *C.uintptr_t,
) (status C.int) {
	status = keyringFailed
	defer func() {
		if recover() != nil {
			status = keyringFailed
		}
	}()
	key, found, err := keyringGet(uintptr(context), C.GoString(name))
	if err != nil {
		return keyringFailed
	}
	if !found {
		return keyringNotFound
	}
	if outKeyLen != nil {
		*(*C.uintptr_t)(unsafe.Pointer(outKeyLen)) = C.uintptr_t(len(key))
	}
	if len(key) > 0 && outKey != nil && int(outKeyCapacity) >= len(key) {
		copy(unsafe.Slice((*byte)(unsafe.Pointer(outKey)), len(key)), key)
	}
	return 0
}

// defraGoKeyringSet stores key under name for the keyring context names.
//
//export defraGoKeyringSet
func defraGoKeyringSet(
	context C.uintptr_t,
	name *C.char,
	key *C.uchar,
	keyLen C.uintptr_t,
) (status C.int) {
	status = keyringFailed
	defer func() {
		if recover() != nil {
			status = keyringFailed
		}
	}()
	var data []byte
	if keyLen > 0 {
		data = C.GoBytes(unsafe.Pointer(key), C.int(keyLen))
	}
	if err := keyringSet(uintptr(context), C.GoString(name), data); err != nil {
		return keyringFailed
	}
	return 0
}

// keyringGet is the Go side of the keyring read callback, without C strings,
// so it can be tested.
func keyringGet(context uintptr, name string) (key []byte, found bool, err error) {
	entry, ok := peerKeyrings.Load(context)
	if !ok {
		return nil, false, errors.New("defradb: the peer keyring is no longer registered")
	}
	keyring, ok := entry.(PeerKeyring)
	if !ok {
		return nil, false, errors.New("defradb: invalid peer keyring")
	}
	return keyring.Get(name)
}

// keyringSet is the Go side of the keyring write callback, without C strings,
// so it can be tested.
func keyringSet(context uintptr, name string, key []byte) error {
	entry, ok := peerKeyrings.Load(context)
	if !ok {
		return errors.New("defradb: the peer keyring is no longer registered")
	}
	keyring, ok := entry.(PeerKeyring)
	if !ok {
		return errors.New("defradb: invalid peer keyring")
	}
	return keyring.Set(name, key)
}

// defraGoRemoteSignAsync starts signing payload for did and returns at once.
// The signature completes later through defra_remote_sign_complete, so no
// DefraDB thread waits while the signer runs. The payload and strings are
// valid only until this returns, so everything the goroutine needs is
// copied first.
//
//export defraGoRemoteSignAsync
func defraGoRemoteSignAsync(
	signerHandle C.uintptr_t,
	didPtr, keyTypePtr *C.char,
	payloadPtr *C.uchar,
	payloadLen C.uintptr_t,
	completion C.uintptr_t,
) (status C.int) {
	status = 1
	defer func() {
		if recover() != nil {
			status = 1
		}
	}()
	did := C.GoString(didPtr)
	keyType := C.GoString(keyTypePtr)
	var payload []byte
	if payloadLen > 0 {
		payload = C.GoBytes(unsafe.Pointer(payloadPtr), C.int(payloadLen))
	}
	return C.int(startRemoteSign(uintptr(signerHandle), did, keyType, payload, uintptr(completion)))
}

// startRemoteSign is the Go side of the signer callback, without C strings,
// so it can be tested. It answers 0 once the signature is under way and 1
// when it could not start.
func startRemoteSign(signerHandle uintptr, did, keyType string, payload []byte, completion uintptr) int {
	defer func() {
		_ = recover()
	}()
	entry, ok := remoteSigners.Load(signerHandle)
	if !ok {
		return 1
	}
	signer, ok := entry.(RemoteSigner)
	if !ok {
		return 1
	}
	go func() {
		defer func() {
			if recover() != nil {
				completeRemoteSign(completion, 1, nil)
			}
		}()
		signature, err := signer.Sign(did, keyType, payload)
		switch {
		case err != nil:
			if errors.Is(err, defraerr.ErrSignRetryable) {
				completeRemoteSign(completion, signRetryable, nil)
			} else {
				completeRemoteSign(completion, 1, nil)
			}
		case len(signature) == 0:
			completeRemoteSign(completion, 1, nil)
		default:
			completeRemoteSign(completion, 0, signature)
		}
	}()
	return 0
}
