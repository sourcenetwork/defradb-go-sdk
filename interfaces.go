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

// RemoteSigner signs for an identity whose private key stays outside
// DefraDB.
//
// Register one with [Node.IdentityRemote]. Sign runs on a goroutine owned by
// the SDK, never on one of DefraDB's, so it may block (on a user prompt or a
// remote keystore, for example).
//
// Return [ErrSignRetryable] when the request did not reach the signer or its
// answer did not come back. Any other error fails the signature.
//
// Reuse one signer instance rather than making a new one per call: DefraDB
// fixes a DID's signer while it has live identities, and a node keeps signing
// through a registered signer after its identity handles are freed.
type RemoteSigner interface {
	// Sign signs payload for did.
	//
	// keyType is the identity's key type, for example "secp256r1". For ECDSA
	// keys ("secp256r1", "secp256k1") the signature must be an ASN.1 DER /
	// X9.62 signature, not raw r || s.
	Sign(did, keyType string, payload []byte) ([]byte, error)
}

// RemoteSignerFunc adapts a function to [RemoteSigner].
type RemoteSignerFunc func(did, keyType string, payload []byte) ([]byte, error)

// Sign implements [RemoteSigner].
func (f RemoteSignerFunc) Sign(did, keyType string, payload []byte) ([]byte, error) {
	return f(did, keyType, payload)
}

// ReplicationFilter chooses which replicated documents a node keeps.
//
// Set one as [NodeInitOptions.ReplicationFilter]. Keep is called on the
// node's database workers and network threads, from several threads at
// once: it must be safe for concurrent use, must not block, and must not call
// back into DefraDB. One document may be asked about more than once, so Keep
// must decide from its arguments alone.
type ReplicationFilter interface {
	// Keep reports whether to keep a replicated document.
	//
	// collectionID stays the same across a rename. fieldsJSON holds the
	// values the document's commit writes as a JSON object; an encrypted
	// field, or one that has not arrived, is absent.
	Keep(collectionID, collectionName, docID, fieldsJSON string) bool
}

// ReplicationFilterFunc adapts a function to [ReplicationFilter].
type ReplicationFilterFunc func(collectionID, collectionName, docID, fieldsJSON string) bool

// Keep implements [ReplicationFilter].
func (f ReplicationFilterFunc) Keep(collectionID, collectionName, docID, fieldsJSON string) bool {
	return f(collectionID, collectionName, docID, fieldsJSON)
}

// PeerKeyring keeps a node's peer key in a keystore the application owns
// (the platform keychain, an HSM-backed store) instead of in plaintext in the
// node's store.
//
// Set one as [NodeInitOptions.PeerKeyring]. The node reads its key under the
// name "peer-key" when it starts, and stores a new one there on its first
// start. Get and Set run on the node's network edge thread while it starts:
// they must be quick, must not block on a prompt, must be safe for concurrent
// use, and must not call back into DefraDB. An error fails the node's start;
// it never falls back to the store. Use one keyring namespace per node.
type PeerKeyring interface {
	// Get returns the key stored under name. found is false when no key has
	// that name; a non-nil error is a keystore failure. Get may be called for
	// "peer-key" only.
	Get(name string) (key []byte, found bool, err error)

	// Set stores key under name, replacing any key stored there. A non-nil
	// error is a keystore failure.
	Set(name string, key []byte) error
}
