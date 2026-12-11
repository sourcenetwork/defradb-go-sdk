// Package defra is a Go SDK for defradb.rs: it opens a Rust node in-process
// through the C ABI of `crates/entry-points/ffi` and offers Go Shinzo's client
// methods on it, with the names and argument types of Go DefraDB's `client`
// package at shinzo-develop, so a Shinzo program switches to it mostly by its
// import.
//
// Build: the C library and its header come from a defradb.rs checkout at the
// commit in DEFRADB_RS_COMMIT (see the README).
//
//	cargo build -p ffi --profile super-dev
//	just build-ffi-header
//	CGO_CFLAGS="-I$DEFRADB_RS/crates/entry-points/ffi" \
//	CGO_LDFLAGS="-L$DEFRADB_RS/target/super-dev -Wl,-rpath,$DEFRADB_RS/target/super-dev" go test ./...
//
// The library is libffi from that target directory, so -L and the rpath must
// name it ahead of the system's libffi.
package defra

/*
#cgo LDFLAGS: -lffi -ldl -lpthread -lm
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	"github.com/sourcenetwork/defradb/acp/identity"
	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/immutable"
)

// cargs holds the C memory one call passes; free releases it all.
type cargs struct {
	p []unsafe.Pointer
}

// s is v as a C string that lives until free.
func (a *cargs) s(v string) *C.char {
	c := C.CString(v)
	a.p = append(a.p, unsafe.Pointer(c))
	return c
}

// opt is s, except that an empty string is a null pointer: the library reads
// null as an argument not given.
func (a *cargs) opt(v string) *C.char {
	if v == "" {
		return nil
	}
	return a.s(v)
}

// bytes is v as C memory that lives until free.
func (a *cargs) bytes(v []byte) *C.uint8_t {
	p := C.CBytes(v)
	a.p = append(a.p, p)
	return (*C.uint8_t)(p)
}

// json is v marshalled as a C string.
func (a *cargs) json(v any) (*C.char, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return a.s(string(raw)), nil
}

// list is v comma-joined, as the library takes a list.
func (a *cargs) list(v []string) *C.char {
	return a.s(strings.Join(v, ","))
}

func (a *cargs) free() {
	for _, p := range a.p {
		C.free(p)
	}
	a.p = nil
}

// result turns a DefraResult into its value or its error, freeing both.
func result(r C.struct_DefraResult, op string) (string, error) {
	defer C.defra_result_free(&r)
	if r.status == 1 {
		return "", ffiError(op, C.GoString(r.error))
	}
	if r.value == nil {
		return "", nil
	}
	return C.GoString(r.value), nil
}

// ffiError is the library's error message, wrapping the `client` sentinel
// errors Go DefraDB returns for it, so errors.Is matches as it does there.
func ffiError(op, message string) error {
	switch {
	case strings.Contains(message, "not authorized to perform operation"):
		return fmt.Errorf("%w: %s", client.ErrNotAuthorizedToPerformOperation, message)
	case strings.Contains(message, "document not found or not authorized"):
		return fmt.Errorf("%w: %s", client.ErrDocumentNotFoundOrNotAuthorized, message)
	case strings.Contains(message, "collection not found"),
		strings.Contains(message, "collection '") && strings.Contains(message, "' not found"):
		return fmt.Errorf("%w: %s", client.ErrCollectionNotFound, message)
	default:
		return fmt.Errorf("defra: %s: %s", op, message)
	}
}

// call is the JSON value a DefraResult holds, unmarshalled as T.
func call[T any](r C.struct_DefraResult, op string) (T, error) {
	raw, err := result(r, op)
	if err != nil {
		var zero T
		return zero, err
	}
	return decode[T](raw, op)
}

// outsideTxn refuses op on a transaction, keeping Go DefraDB develop's
// behaviour for methods it runs outside any transaction.
func (s *store) outsideTxn(op string) error {
	if s.txn != 0 {
		return fmt.Errorf("defra: %s inside a transaction: %w", op, ErrNotSupported)
	}
	return nil
}

// identities caches one library identity handle per DID, so a call's
// identity costs one key import per node. Close frees them.
type identities struct {
	m sync.Map // DID -> C.uintptr_t
}

// handle is the library identity handle of id, 0 for none.
func (ids *identities) handle(id immutable.Option[identity.Identity]) (C.uintptr_t, error) {
	if !id.HasValue() || id.Value() == nil {
		return 0, nil
	}
	return ids.identityPtr(id.Value())
}

// identityPtr imports id's private key into the library once and returns
// its handle.
func (ids *identities) identityPtr(id identity.Identity) (C.uintptr_t, error) {
	if h, ok := ids.m.Load(id.DID()); ok {
		return h.(C.uintptr_t), nil
	}
	full, ok := id.(identity.FullIdentity)
	if !ok || full.PrivateKey() == nil {
		return 0, fmt.Errorf("defra: identity %s: %w", id.DID(), identity.ErrPrivateKeyNotAvailable)
	}
	key := full.PrivateKey()
	var a cargs
	defer a.free()
	keyHex := a.s(hex.EncodeToString(key.Raw()))
	opts := C.DefraIdentityNewOptions{key_type: a.s(string(key.Type()))}
	r := C.defra_identity_new_from_private_key(keyHex, opts)
	defer C.defra_new_identity_result_free(&r)
	if r.status != 0 {
		return 0, ffiError("identity", C.GoString(r.error))
	}
	h := C.uintptr_t(r.identity_ptr)
	if prev, loaded := ids.m.LoadOrStore(id.DID(), h); loaded {
		C.defra_identity_free(h)
		return prev.(C.uintptr_t), nil
	}
	return h, nil
}

// free releases every cached handle.
func (ids *identities) free() {
	ids.m.Range(func(k, v any) bool {
		C.defra_identity_free(v.(C.uintptr_t))
		ids.m.Delete(k)
		return true
	})
}
