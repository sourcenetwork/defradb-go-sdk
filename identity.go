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
// Create one with [Node.IdentityNew], [Node.IdentityFromPrivateKey],
// [Node.IdentityFromBearerToken] or [Node.IdentityRemote], and release it with
// [Identity.Free]. An identity stays valid until it is freed.
type Identity struct {
	handle uintptr
	mu     sync.Mutex
	freed  bool
}

func newIdentity(handle uintptr) *Identity {
	return &Identity{handle: handle}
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
