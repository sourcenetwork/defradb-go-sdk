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
	"strings"
	"sync"
	"time"

	"github.com/sourcenetwork/defradb-go-sdk/internal/capi"
)

// Node is an embedded DefraDB node.
//
// Most methods return the JSON DefraDB answers with and a non-nil [*Error]
// when DefraDB reports a failure. Each method that takes an identity runs as
// that identity; with nil it uses the node's default authorization context.
//
// Close the node with [Node.Close]. A node is safe for concurrent use.
type Node struct {
	store

	closeOnce     sync.Once
	closeErr      error
	filterHandle  uintptr
	keyringHandle uintptr

	subsMu sync.Mutex
	subs   map[string]*subscription
	stop   chan struct{}
	done   chan struct{}
}

type subscription struct {
	id       string
	callback func(string)
}

// NewNode creates and starts an embedded DefraDB node.
//
// Pass nil for the defaults of [DefaultNodeInitOptions].
func NewNode(options *NodeInitOptions) (*Node, error) {
	selected := options.withDefaults()
	handle, filterHandle, keyringHandle, err := capi.NodeNew(capiNodeOptions(selected))
	if err != nil {
		return nil, err
	}
	node := &Node{
		store:         store{handle: handle},
		filterHandle:  filterHandle,
		keyringHandle: keyringHandle,
		subs:          map[string]*subscription{},
		stop:          make(chan struct{}),
		done:          make(chan struct{}),
	}
	go node.dispatch()
	return node, nil
}

// Close closes the node and releases its native resources. It is safe to call
// more than once.
//
// It waits for the subscription dispatcher to stop, but not for callbacks
// already running on their own goroutines. Every node an application creates
// must be closed.
func (n *Node) Close() error {
	if n == nil || n.stop == nil {
		return nil
	}
	n.closeOnce.Do(func() {
		close(n.stop)
		<-n.done
		_, n.closeErr = capi.NodeClose(n.handle)
		// Released even when the close reported an error: a filter that is
		// no longer registered refuses documents, which fails closed.
		capi.ReleaseReplicationFilter(n.filterHandle)
		n.filterHandle = 0
		capi.ReleasePeerKeyring(n.keyringHandle)
		n.keyringHandle = 0
	})
	return n.closeErr
}

// GetNodeOptions returns the node's configuration options as JSON, with
// sensitive values redacted.
func (n *Node) GetNodeOptions() (string, error) {
	return capi.NodeOptionsJSON(n.handle)
}

// GetVersion returns DefraDB version information.
func (n *Node) GetVersion(full, asJSON bool) (string, error) {
	return capi.VersionGet(full, asJSON)
}

// ListActions returns the access-control actions available to an identity as
// JSON.
func (n *Node) ListActions(identity *Identity) (string, error) {
	return capi.ActionList(n.handle, identityPointer(identity))
}

// ACPPurgeNAC removes every node access-control relationship. DefraDB allows
// it in development mode only, for an admin.
func (n *Node) ACPPurgeNAC(identity *Identity) (string, error) {
	return capi.ACPNACPurge(n.handle, identityPointer(identity))
}

// DeleteCollection deletes the selected collections. activeOnly deletes only
// their active versions.
func (n *Node) DeleteCollection(names []string, activeOnly bool, identity *Identity) error {
	_, err := capi.CollectionDelete(n.handle, strings.Join(names, ","), activeOnly, identityPointer(identity))
	return err
}

// -----------------------------------------------------------------------------
// Identities
// -----------------------------------------------------------------------------

// IdentityNew creates a new identity with the requested key type:
// "secp256k1", "secp256r1" or "ed25519"; empty for the default.
func (n *Node) IdentityNew(keyType string) (*Identity, error) {
	handle, err := capi.IdentityNew(keyType)
	if err != nil {
		return nil, err
	}
	return newIdentity(handle), nil
}

// IdentityFromPrivateKey imports an identity from a hexadecimal private key.
func (n *Node) IdentityFromPrivateKey(privateKeyHex string) (*Identity, error) {
	handle, err := capi.IdentityFromPrivateKey(privateKeyHex)
	if err != nil {
		return nil, err
	}
	return newIdentity(handle), nil
}

// IdentityFromBearerToken creates an identity for did that authenticates
// with a bearer token.
func (n *Node) IdentityFromBearerToken(did, bearerToken string) (*Identity, error) {
	handle, err := capi.IdentityFromBearerToken(did, bearerToken)
	if err != nil {
		return nil, err
	}
	return newIdentity(handle), nil
}

// IdentityRemote registers an identity whose private key stays outside
// DefraDB: it signs through signer.
//
// While the DID has live identities, its signer is fixed; registering it
// again with the same pointer-shaped signer gives another handle for it. A
// RemoteSignerFunc value cannot be compared, so each call registers it
// afresh: register a DID once per function value, or wrap the function in a
// pointer type. A signer stays registered for the life of the process, since
// nodes keep signing through it after its identity handles are freed.
func (n *Node) IdentityRemote(did, keyType, publicKeyHex string, signer RemoteSigner) (*Identity, error) {
	if signer == nil {
		return nil, &Error{Message: "a remote identity needs a signer"}
	}
	handle, err := capi.IdentityRemote(did, keyType, publicKeyHex, capi.RegisterRemoteSigner(signer))
	if err != nil {
		return nil, err
	}
	return newIdentity(handle), nil
}

// IdentityDID returns an identity's DID (did:key:...), the name access-control
// calls take for an actor.
func (n *Node) IdentityDID(identity *Identity) (string, error) {
	return capi.IdentityDID(identityPointer(identity))
}

// ExportIdentityPrivateKey exports an identity private key as a hexadecimal
// string.
func (n *Node) ExportIdentityPrivateKey(identity *Identity) (string, error) {
	return capi.IdentityExportPrivateKey(identityPointer(identity))
}

// FreeIdentity releases a native identity handle. It is equivalent to
// [Identity.Free].
func (n *Node) FreeIdentity(identity *Identity) {
	identity.Free()
}

// SetNodeIdentity sets the identity that signs the node's blocks; nil clears
// it.
func (n *Node) SetNodeIdentity(identity *Identity) (string, error) {
	return capi.NodeSetIdentity(n.handle, identityPointer(identity))
}

// -----------------------------------------------------------------------------
// Transactions
// -----------------------------------------------------------------------------

// TransactionCreate creates a database transaction.
func (n *Node) TransactionCreate(isReadOnly bool) (*Transaction, error) {
	handle, err := capi.TransactionCreate(n.handle, isReadOnly)
	if err != nil {
		return nil, err
	}
	return newTransaction(handle), nil
}

// -----------------------------------------------------------------------------
// Peer-to-peer
// -----------------------------------------------------------------------------

// AddP2PCollection adds collections to the P2P collection set. collections is
// a comma-separated list of collection names.
func (n *Node) AddP2PCollection(collections string, identity *Identity) (string, error) {
	return capi.P2PCollectionAdd(n.handle, collections, identityPointer(identity))
}

// DeleteP2PCollection removes collections from the P2P collection set.
func (n *Node) DeleteP2PCollection(collections string, identity *Identity) (string, error) {
	return capi.P2PCollectionDelete(n.handle, collections, identityPointer(identity))
}

// ListP2PCollections returns the P2P collection set as JSON.
func (n *Node) ListP2PCollections(identity *Identity) (string, error) {
	return capi.P2PCollectionList(n.handle, identityPointer(identity))
}

// AddP2PDocument adds documents to the P2P document set. docIDs is a
// comma-separated list.
func (n *Node) AddP2PDocument(docIDs string, identity *Identity) (string, error) {
	return capi.P2PDocumentAdd(n.handle, docIDs, identityPointer(identity))
}

// DeleteP2PDocument removes documents from the P2P document set.
func (n *Node) DeleteP2PDocument(docIDs string, identity *Identity) (string, error) {
	return capi.P2PDocumentDelete(n.handle, docIDs, identityPointer(identity))
}

// ListP2PDocuments returns the P2P document set as JSON.
func (n *Node) ListP2PDocuments(identity *Identity) (string, error) {
	return capi.P2PDocumentList(n.handle, identityPointer(identity))
}

// ConnectP2PPeers connects to P2P peers. peerAddresses is a comma-separated
// list of multiaddrs.
func (n *Node) ConnectP2PPeers(peerAddresses string, identity *Identity) (string, error) {
	return capi.P2PConnect(n.handle, peerAddresses, identityPointer(identity))
}

// DisconnectP2PPeers disconnects from P2P peers.
func (n *Node) DisconnectP2PPeers(peerAddresses string, identity *Identity) (string, error) {
	return capi.P2PDisconnect(n.handle, peerAddresses, identityPointer(identity))
}

// GetP2PInfo returns information about the P2P node as JSON.
func (n *Node) GetP2PInfo(identity *Identity) (string, error) {
	return capi.P2PInfo(n.handle, identityPointer(identity))
}

// ListP2PActivePeers returns active P2P peers as JSON.
func (n *Node) ListP2PActivePeers(identity *Identity) (string, error) {
	return capi.P2PPeerList(n.handle, identityPointer(identity))
}

// AddP2PReplicator adds a P2P replicator for collections and peer addresses,
// both comma-separated.
//
// filtersJSON is a JSON object keyed by collection name, each value a
// replication filter, so the replicator receives only the documents its
// filters match; empty filters nothing.
func (n *Node) AddP2PReplicator(collections, addresses, filtersJSON string, identity *Identity) (string, error) {
	return capi.P2PReplicatorAdd(n.handle, collections, addresses, filtersJSON, identityPointer(identity))
}

// DeleteP2PReplicator deletes a P2P replicator. collections is a
// comma-separated list to stop replicating, or empty for every one.
func (n *Node) DeleteP2PReplicator(collections, id string, identity *Identity) (string, error) {
	return capi.P2PReplicatorDelete(n.handle, collections, id, identityPointer(identity))
}

// ListP2PReplicators returns configured P2P replicators as JSON.
func (n *Node) ListP2PReplicators(identity *Identity) (string, error) {
	return capi.P2PReplicatorList(n.handle, identityPointer(identity))
}

// RetryP2PReplicators retries every replicator that failed to receive
// updates.
func (n *Node) RetryP2PReplicators(identity *Identity) (string, error) {
	return capi.P2PReplicatorRetry(n.handle, identityPointer(identity))
}

// SyncP2PBranchableCollection synchronizes a branchable collection from
// connected P2P peers. A zero timeout means no limit.
func (n *Node) SyncP2PBranchableCollection(collectionID string, timeout time.Duration, identity *Identity) (string, error) {
	return capi.P2PSyncBranchable(n.handle, collectionID, timeout, identityPointer(identity))
}

// SyncP2PCollectionVersions synchronizes collection versions from connected
// P2P peers. versionIDs is comma-separated. A zero timeout means no limit.
func (n *Node) SyncP2PCollectionVersions(versionIDs string, timeout time.Duration, identity *Identity) (string, error) {
	return capi.P2PSyncVersions(n.handle, versionIDs, timeout, identityPointer(identity))
}

// SyncP2PDocuments synchronizes documents from connected P2P peers. docIDs is
// comma-separated. A zero timeout means no limit.
func (n *Node) SyncP2PDocuments(collection, docIDs string, timeout time.Duration, identity *Identity) (string, error) {
	return capi.P2PDocumentSync(n.handle, collection, docIDs, timeout, identityPointer(identity))
}

// -----------------------------------------------------------------------------
// Mobile helpers
// -----------------------------------------------------------------------------

// GetShareableAddress returns an address another device can connect to this
// node at.
func (n *Node) GetShareableAddress(identity *Identity) (string, error) {
	return capi.MobileShareableAddress(n.handle, identityPointer(identity))
}

// GetSyncStatus returns how far this node's sync has got.
func (n *Node) GetSyncStatus(identity *Identity) (string, error) {
	return capi.MobileSyncStatus(n.handle, identityPointer(identity))
}

// NotifyNetworkChange tells the node its network changed, so it reconnects.
func (n *Node) NotifyNetworkChange(identity *Identity) (string, error) {
	return capi.MobileNotifyNetworkChange(n.handle, identityPointer(identity))
}

// GetPeerDetails returns what this node knows of a peer.
func (n *Node) GetPeerDetails(peerID string, identity *Identity) (string, error) {
	return capi.MobilePeerDetails(n.handle, peerID, identityPointer(identity))
}

// -----------------------------------------------------------------------------
// Subscriptions and events
// -----------------------------------------------------------------------------

// Subscribe subscribes to a GraphQL query and dispatches each result to
// callback on its own goroutine.
//
// It returns the subscription identifier, for [Node.Unsubscribe]. The query
// must be a GraphQL subscription; use ExecuteQuery for mutations and ordinary
// queries.
func (n *Node) Subscribe(query string, callback func(string)) (string, error) {
	if callback == nil {
		return "", &Error{Message: "a subscription needs a callback"}
	}
	if !isSubscriptionQuery(query) {
		return "", &Error{Message: "query is not a subscription: use ExecuteQuery for mutations and regular queries"}
	}
	status, value, errMsg := capi.QueryExecute(n.handle, query, 0, "", "")
	if status != 2 {
		if status == 1 {
			return "", newError(errMsg)
		}
		return "", &Error{Message: fmt.Sprintf("expected a subscription response (status 2), got status %d", status)}
	}
	n.addSubscription(value, callback)
	return value, nil
}

// SubscribeEvents subscribes to node events named in names, comma-separated
// ("update,merge-complete"; "*" names them all), delivering each event as JSON
// to callback on its own goroutine.
//
// It returns the subscription identifier, for [Node.Unsubscribe].
func (n *Node) SubscribeEvents(names string, callback func(string), identity *Identity) (string, error) {
	if callback == nil {
		return "", &Error{Message: "an event subscription needs a callback"}
	}
	status, value, errMsg := capi.EventSubscribe(n.handle, names, identityPointer(identity))
	if status != 0 && status != 2 {
		return "", newError(errMsg)
	}
	n.addSubscription(value, callback)
	return value, nil
}

// Unsubscribe cancels a query or event subscription. Unsubscribing an unknown
// identifier does nothing.
func (n *Node) Unsubscribe(id string) error {
	n.subsMu.Lock()
	_, ok := n.subs[id]
	delete(n.subs, id)
	n.subsMu.Unlock()
	if !ok {
		return nil
	}
	_, err := capi.SubscriptionClose(id)
	return err
}

func (n *Node) addSubscription(id string, callback func(string)) {
	n.subsMu.Lock()
	n.subs[id] = &subscription{id: id, callback: callback}
	n.subsMu.Unlock()
}

// dispatch polls every subscription and hands each result to its callback on
// its own goroutine. The callbacks therefore run concurrently, and a slow
// callback does not stop the poller.
func (n *Node) dispatch() {
	defer close(n.done)
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-n.stop:
			return
		case <-ticker.C:
		}
		n.subsMu.Lock()
		subs := make([]*subscription, 0, len(n.subs))
		for _, sub := range n.subs {
			subs = append(subs, sub)
		}
		n.subsMu.Unlock()
		for _, sub := range subs {
			for {
				status, value, _ := capi.SubscriptionPoll(sub.id)
				if status != 0 || value == "" {
					break
				}
				go func(callback func(string), event string) {
					// A panicking application callback must not take the
					// process down from a goroutine the SDK started.
					defer func() { _ = recover() }()
					callback(event)
				}(sub.callback, value)
			}
			select {
			case <-n.stop:
				return
			default:
			}
		}
	}
}

// isSubscriptionQuery reports whether query is a GraphQL subscription rather
// than another kind of request. Leading comment and blank lines are skipped.
func isSubscriptionQuery(query string) bool {
	for _, line := range strings.Split(query, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		return strings.HasPrefix(strings.ToLower(line), "subscription")
	}
	return false
}

// -----------------------------------------------------------------------------
// Profiling
// -----------------------------------------------------------------------------

// ProfilingStart starts recording a trace of DefraDB's work to outputPath.
//
// Only a library built with DefraDB's profiling feature records; any other
// returns an error.
func ProfilingStart(outputPath string) (string, error) {
	return capi.ProfilingStart(outputPath)
}

// ProfilingStop stops the trace ProfilingStart started and writes it.
func ProfilingStop() (string, error) {
	return capi.ProfilingStop()
}
