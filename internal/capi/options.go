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

import "time"

// RemoteSigner signs for an identity whose private key stays outside
// DefraDB. The public SDK's RemoteSigner has the same method set, so its
// values are passed here directly.
type RemoteSigner interface {
	Sign(did, keyType string, payload []byte) ([]byte, error)
}

// ReplicationFilter chooses which replicated documents a node keeps. The
// public SDK's ReplicationFilter has the same method set.
type ReplicationFilter interface {
	Keep(collectionID, collectionName, docID, fieldsJSON string) bool
}

// PeerKeyring keeps a node's peer key in a keystore the application owns.
// The public SDK's PeerKeyring has the same method set.
type PeerKeyring interface {
	Get(name string) (key []byte, found bool, err error)
	Set(name string, key []byte) error
}

// CollectionOptions selects a collection, and its block signing, for a
// collection operation. It mirrors the public SDK's CollectionOptions.
type CollectionOptions struct {
	Version       string
	CollectionID  string
	Name          string
	GetInactive   bool
	EnableSigning *bool
}

// NodeOptions is the public SDK's NodeInitOptions with handles in place of
// Go interface values. It mirrors every field the C API reads.
type NodeOptions struct {
	DBPath                    string
	ListeningAddresses        string
	ReplicatorRetryIntervals  string
	Peers                     string
	Identity                  uintptr
	InMemory                  bool
	DisableP2P                bool
	EnableNodeACP             bool
	NodeACPOwner              string
	EnableDevelopment         bool
	MaxTransactionRetries     int
	StoreType                 string
	StoreFileSize             int64
	StoreEncryptionKey        []byte
	DisableSigning            bool
	SearchableEncryptionKey   []byte
	P2PBlockSyncTimeout       time.Duration
	LensPoolSize              int
	ChunkSize                 int
	EnablePubSub              bool
	EnableRelay               bool
	EnableClearBackoffOnRetry bool
	P2PPrivateKey             []byte
	HTTPAddress               string
	HTTPAllowedOrigins        string
	TLSCertPath               string
	TLSKeyPath                string
	HTTPReadTimeout           time.Duration
	HTTPWriteTimeout          time.Duration
	HTTPIdleTimeout           time.Duration
	DocumentACPType           string
	DocumentACPPath           string
	RemoteDACLogID            string
	RemoteDACGRPCAddress      string
	RemoteDACCometRPCAddress  string
	NodeACPPath               string
	VeraChainID               string
	VeraSignerKey             []byte
	PincHubs                  string
	PincAllowedPeers          string
	MaxConcurrentDAGFetches   uint64
	MaxConcurrentPushTasks    uint64
	MaxDocSyncRequestDocIDs   uint64
	RateLimitBurst            uint32
	RateLimitRate             float64
	ReplicationFilter         ReplicationFilter
	PeerKeyring               PeerKeyring
	QueryTimeout              time.Duration
}

// durationMillis converts a Go duration to the integer milliseconds the
// native options take, keeping zero as zero. A positive duration under a
// millisecond is one millisecond, because 0 would mean "no limit".
func durationMillis(d time.Duration) int64 {
	if d <= 0 {
		return 0
	}
	millis := int64(d / time.Millisecond)
	if millis == 0 {
		return 1
	}
	return millis
}

// durationSeconds converts a Go duration to the whole seconds the native
// options take, rounding a positive duration up so the limit is never shorter
// than the one asked for. Zero keeps the native default and a negative
// duration turns the limit off.
func durationSeconds(d time.Duration) int64 {
	if d == 0 {
		return 0
	}
	if d < 0 {
		return -1
	}
	seconds := int64(d / time.Second)
	if d%time.Second != 0 {
		seconds++
	}
	return seconds
}
