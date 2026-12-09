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

import (
	"fmt"
	"sync"

	"github.com/sourcenetwork/defradb-go-sdk/internal/capi"
)

// Identity is a handle to a native DefraDB identity.
//
// Create one with [NewIdentity], [IdentityFromPrivateKey], [Node.IdentityNew],
// [Node.IdentityFromPrivateKey], [Node.IdentityFromBearerToken] or
// [Node.IdentityRemote], and release it with [Identity.Free]. An identity stays
// valid until it is freed.
type Identity struct {
	handle uintptr
	mu     sync.Mutex
	freed  bool
}

func newIdentity(handle uintptr) *Identity {
	return &Identity{handle: handle}
}

// NewIdentity creates an identity with the requested key type: "secp256k1"
// (the default, for an empty string), "secp256r1" or "ed25519".
//
// Identities are process-wide rather than node-scoped, which is why this is a
// package function: a node can be started with an identity ([NodeInitOptions],
// Identity field) only if the identity exists first. Use [IdentityFromPrivateKey]
// to restore one that was persisted.
func NewIdentity(keyType string) (*Identity, error) {
	handle, err := capi.IdentityNew(keyType)
	if err != nil {
		return nil, err
	}
	return newIdentity(handle), nil
}

// IdentityFromPrivateKey imports an identity from a hexadecimal private key,
// as [Node.ExportIdentityPrivateKey] writes it.
func IdentityFromPrivateKey(privateKeyHex string) (*Identity, error) {
	handle, err := capi.IdentityFromPrivateKey(privateKeyHex)
	if err != nil {
		return nil, err
	}
	return newIdentity(handle), nil
}

// Pointer returns the underlying native handle. It is zero after Free.
func (i *Identity) Pointer() uintptr {
	if i == nil {
		return 0
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	return i.handle
}

// Free releases the native identity handle. It is safe to call more than
// once.
//
// A node keeps signing through a remote identity's signer after the identity
// handle is freed; the signer stays registered with the SDK.
func (i *Identity) Free() {
	if i == nil {
		return
	}
	i.mu.Lock()
	if i.freed {
		i.mu.Unlock()
		return
	}
	i.freed = true
	handle := i.handle
	i.handle = 0
	i.mu.Unlock()
	capi.IdentityFree(handle)
}

// DID returns the identity's DID (did:key:...), the name access-control calls
// take for an actor.
func (i *Identity) DID() (string, error) {
	return capi.IdentityDID(i.Pointer())
}

// ExportPrivateKey exports the identity's private key as a hexadecimal string,
// for [IdentityFromPrivateKey] to restore later.
func (i *Identity) ExportPrivateKey() (string, error) {
	return capi.IdentityExportPrivateKey(i.Pointer())
}

// String returns the handle in hexadecimal.
func (i *Identity) String() string {
	if i == nil {
		return "Identity(nil)"
	}
	return fmt.Sprintf("Identity(0x%x)", i.Pointer())
}

func identityPointer(identity *Identity) uintptr {
	if identity == nil {
		return 0
	}
	return identity.Pointer()
}
