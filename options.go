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
	"time"

	"github.com/sourcenetwork/defradb-go-sdk/internal/capi"
)

// CollectionOptions selects a collection, and its block signing, for a
// collection operation.
//
// The zero value selects nothing and leaves signing at the node's default.
type CollectionOptions struct {
	// Version is the collection version identifier, or empty if
	// unspecified.
	Version string

	// CollectionID is the collection identifier, or empty if unspecified.
	CollectionID string

	// Name is the collection name, or empty if unspecified.
	Name string

	// GetInactive allows inactive collection versions to be selected.
	GetInactive bool

	// EnableSigning controls whether the operation signs its blocks. Nil
	// uses the node-level default; a pointer to true or false explicitly
	// enables or disables signing.
	EnableSigning *bool
}

// NodeInitOptions configures the node [NewNode] creates.
//
// Use [DefaultNodeInitOptions] for the Java SDK's defaults, which keep P2P
// off. The zero value leaves P2P on, because the native library's zero value
// is every native default and P2P is on there; that is the one place this
// type does not mask the native defaults. NewNode(nil) uses
// DefaultNodeInitOptions.
//
// P2P runs over pinc, DefraDB's only transport: a node binds one UDP address,
// and peers are named <peer id>@<udp address>, the form
// [Node.GetP2PInfo] lists. Topic broadcasts reach peers through the hubs
// named in PincHubs.
type NodeInitOptions struct {
	// DBPath is the filesystem path for the database store. Empty keeps the
	// store in memory.
	DBPath string

	// ListeningAddresses is the UDP address the pinc endpoint binds, one
	// ip:port such as "127.0.0.1:0". Empty binds loopback on a port the OS
	// picks, so only this host can connect; "0.0.0.0:<port>" listens on
	// every interface.
	ListeningAddresses string

	// ReplicatorRetryIntervals holds comma-separated whole seconds between
	// replicator retries, the last one repeating. Empty keeps the default
	// ladder.
	ReplicatorRetryIntervals string

	// Peers holds comma-separated pinc addresses (<peer id>@<udp address>)
	// of peers to connect to once the node has started.
	Peers string

	// Identity is the node's identity, or nil if unspecified.
	Identity *Identity

	// InMemory keeps the store in memory.
	InMemory bool

	// DisableP2P runs the node without P2P. [DefaultNodeInitOptions] sets it.
	DisableP2P bool

	// EnableNodeACP enables node access control at startup, owned by the node
	// identity.
	EnableNodeACP bool

	// NodeACPOwner is the DID that owns node access control. Setting it enables
	// node access control whatever EnableNodeACP says, and the node does not
	// need the owner's key. The owner is set only the first time node access
	// control is set up on a store: a later start naming another keeps the
	// first owner and logs a warning. Empty leaves the owner to EnableNodeACP.
	NodeACPOwner string

	// EnableDevelopment runs the node in development mode, as
	// `defradb start --development`. Backup export and import, the store dump
	// and reading a lens module from a file path are available only in
	// development mode. Off by default.
	EnableDevelopment bool

	// MaxTransactionRetries is the number of retries of a conflicting
	// transaction. Zero keeps the default.
	MaxTransactionRetries int

	// StoreType is the store implementation: "regolith" (the default) or
	// "memory". "badger", the Go name, means "regolith".
	StoreType string

	// StoreFileSize is the store's compaction output target in bytes (the Go
	// Badger value log file size). Zero keeps the default.
	StoreFileSize int64

	// StoreEncryptionKey is a 32-byte key encrypting the store at rest, or
	// nil if encryption is disabled.
	StoreEncryptionKey []byte

	// DisableSigning runs without signing blocks. Signing is on by default,
	// with the node identity or a generated secp256k1 key.
	DisableSigning bool

	// SearchableEncryptionKey is a 32-byte key used for searchable
	// encryption, or nil if disabled.
	SearchableEncryptionKey []byte

	// P2PBlockSyncTimeout is how long a P2P block sync (a CAR fetch) may
	// take. Zero keeps the default (30s); a negative value fails the node.
	P2PBlockSyncTimeout time.Duration

	// LensPoolSize is the lens runtime pool size. Not supported yet: it must
	// be zero.
	LensPoolSize int

	// ChunkSize is the blockstore chunk size. Zero uses the default.
	ChunkSize int

	// EnablePubSub is Go's GossipSub switch. A pinc node always runs topics,
	// through PincHubs, so either value runs them.
	EnablePubSub bool

	// EnableRelay is Go's relay client switch, reported back as set. It
	// changes nothing: a pinc node reaches a peer behind a NAT by peer id
	// only through a hub started with "defradb hub --relay", which relays
	// over UDP only.
	EnableRelay bool

	// EnableClearBackoffOnRetry clears dial backoff before retrying a
	// replicator. Not supported yet: it must be false.
	EnableClearBackoffOnRetry bool

	// P2PPrivateKey is the Ed25519 private key (its 32-byte seed, or seed and
	// public key) the node's peer identity uses for this start, or nil for
	// the node's stored key. It is never recorded in the store. It wins over
	// PeerKeyring for this start.
	P2PPrivateKey []byte

	// HTTPAddress is the HTTP API address. Not supported yet: it must be
	// empty.
	HTTPAddress string

	// HTTPAllowedOrigins holds comma-separated allowed CORS origins. Not
	// supported yet.
	HTTPAllowedOrigins string

	// TLSCertPath is the TLS certificate path. Not supported yet.
	TLSCertPath string

	// TLSKeyPath is the TLS private key path. Not supported yet.
	TLSKeyPath string

	// HTTPReadTimeout is the HTTP read timeout. Not supported yet.
	HTTPReadTimeout time.Duration

	// HTTPWriteTimeout is the HTTP write timeout. Not supported yet.
	HTTPWriteTimeout time.Duration

	// HTTPIdleTimeout is the HTTP idle timeout. Not supported yet.
	HTTPIdleTimeout time.Duration

	// DocumentACPType is the document access-control backend: "local" (the
	// default). The legacy remote ACP fields remain part of the C API and
	// must be unset.
	DocumentACPType string

	// DocumentACPPath is a separate document ACP store path. Not supported:
	// document ACP lives in the node's store.
	DocumentACPPath string

	// RemoteDACLogID is an unsupported remote ACP option. Leave empty.
	RemoteDACLogID string

	// RemoteDACGRPCAddress is an unsupported remote ACP option. Leave empty.
	RemoteDACGRPCAddress string

	// RemoteDACCometRPCAddress is an unsupported remote ACP option. Leave
	// empty.
	RemoteDACCometRPCAddress string

	// NodeACPPath is a separate node ACP store path. Not supported: node ACP
	// lives in the node's store.
	NodeACPPath string

	// VeraChainID is an unsupported remote ACP option. Leave empty.
	VeraChainID string

	// VeraSignerKey is an unsupported remote ACP option. Leave nil.
	VeraSignerKey []byte

	// PincHubs holds comma-separated pinc hubs topics run through, each
	// <peer id>@<udp address>, at most four. Topic broadcasts and the KMS
	// key exchange reach peers only through a hub.
	PincHubs string

	// PincAllowedPeers holds comma-separated peer IDs (64 lowercase hex
	// characters each) allowed to open an inbound connection; empty admits
	// every peer.
	PincAllowedPeers string

	// MaxConcurrentDAGFetches is the maximum number of concurrent DAG fetch
	// tasks. Zero uses the default.
	MaxConcurrentDAGFetches uint64

	// MaxConcurrentPushTasks is the maximum number of concurrent push tasks.
	// Zero uses the default.
	MaxConcurrentPushTasks uint64

	// MaxDocSyncRequestDocIDs is the maximum number of DocSync request
	// document IDs. Zero uses the default (1000).
	MaxDocSyncRequestDocIDs uint64

	// RateLimitBurst is the per-peer rate limit burst capacity. Zero uses the
	// default (500).
	RateLimitBurst uint32

	// RateLimitRate is the per-peer rate limit refill rate in tokens per
	// second. Zero uses the default (50).
	RateLimitRate float64

	// ReplicationFilter decides which replicated documents the node keeps.
	// Nil keeps every document.
	ReplicationFilter ReplicationFilter

	// PeerKeyring keeps the node's peer key in a keystore the application
	// owns instead of in the store, or nil for the store. A store started with
	// a keyring is refused without one, and a store that already holds a
	// plaintext peer key is refused with one. P2PPrivateKey, when set, wins
	// and leaves the keyring alone.
	PeerKeyring PeerKeyring

	// QueryTimeout is how long a query or mutation may spend preparing its
	// inputs, and again on each attempt at running it. Zero keeps the default
	// (30s); a negative value turns the limit off. A positive duration under
	// a second is one second; a longer duration is rounded up.
	QueryTimeout time.Duration
}

// DefaultNodeInitOptions returns the options [NewNode] uses when given nil:
// the Java SDK's defaults, with P2P off.
func DefaultNodeInitOptions() NodeInitOptions {
	return NodeInitOptions{
		DisableP2P: true,
	}
}

func (o *NodeInitOptions) withDefaults() NodeInitOptions {
	if o == nil {
		return DefaultNodeInitOptions()
	}
	return *o
}

// capiCollectionOptions converts the public collection selector for the
// native binding package.
func capiCollectionOptions(o CollectionOptions) capi.CollectionOptions {
	return capi.CollectionOptions{
		Version:       o.Version,
		CollectionID:  o.CollectionID,
		Name:          o.Name,
		GetInactive:   o.GetInactive,
		EnableSigning: o.EnableSigning,
	}
}

// capiNodeOptions converts the public node options for the native binding
// package. It resolves the identity to its handle and leaves the callback
// interfaces for capi to register.
func capiNodeOptions(o NodeInitOptions) capi.NodeOptions {
	return capi.NodeOptions{
		DBPath:                    o.DBPath,
		ListeningAddresses:        o.ListeningAddresses,
		ReplicatorRetryIntervals:  o.ReplicatorRetryIntervals,
		Peers:                     o.Peers,
		Identity:                  identityPointer(o.Identity),
		InMemory:                  o.InMemory,
		DisableP2P:                o.DisableP2P,
		EnableNodeACP:             o.EnableNodeACP,
		NodeACPOwner:              o.NodeACPOwner,
		EnableDevelopment:         o.EnableDevelopment,
		MaxTransactionRetries:     o.MaxTransactionRetries,
		StoreType:                 o.StoreType,
		StoreFileSize:             o.StoreFileSize,
		StoreEncryptionKey:        o.StoreEncryptionKey,
		DisableSigning:            o.DisableSigning,
		SearchableEncryptionKey:   o.SearchableEncryptionKey,
		P2PBlockSyncTimeout:       o.P2PBlockSyncTimeout,
		LensPoolSize:              o.LensPoolSize,
		ChunkSize:                 o.ChunkSize,
		EnablePubSub:              o.EnablePubSub,
		EnableRelay:               o.EnableRelay,
		EnableClearBackoffOnRetry: o.EnableClearBackoffOnRetry,
		P2PPrivateKey:             o.P2PPrivateKey,
		HTTPAddress:               o.HTTPAddress,
		HTTPAllowedOrigins:        o.HTTPAllowedOrigins,
		TLSCertPath:               o.TLSCertPath,
		TLSKeyPath:                o.TLSKeyPath,
		HTTPReadTimeout:           o.HTTPReadTimeout,
		HTTPWriteTimeout:          o.HTTPWriteTimeout,
		HTTPIdleTimeout:           o.HTTPIdleTimeout,
		DocumentACPType:           o.DocumentACPType,
		DocumentACPPath:           o.DocumentACPPath,
		RemoteDACLogID:            o.RemoteDACLogID,
		RemoteDACGRPCAddress:      o.RemoteDACGRPCAddress,
		RemoteDACCometRPCAddress:  o.RemoteDACCometRPCAddress,
		NodeACPPath:               o.NodeACPPath,
		VeraChainID:               o.VeraChainID,
		VeraSignerKey:             o.VeraSignerKey,
		PincHubs:                  o.PincHubs,
		PincAllowedPeers:          o.PincAllowedPeers,
		MaxConcurrentDAGFetches:   o.MaxConcurrentDAGFetches,
		MaxConcurrentPushTasks:    o.MaxConcurrentPushTasks,
		MaxDocSyncRequestDocIDs:   o.MaxDocSyncRequestDocIDs,
		RateLimitBurst:            o.RateLimitBurst,
		RateLimitRate:             o.RateLimitRate,
		ReplicationFilter:         o.ReplicationFilter,
		PeerKeyring:               o.PeerKeyring,
		QueryTimeout:              o.QueryTimeout,
	}
}
