package defra

/*
#include <stdlib.h>
#include "defradb.h"
extern int defraSDKReplicationFilterShim(uintptr_t context, const char *collection_id,
                                         const char *collection_name, const char *doc_id,
                                         const char *fields_json);
*/
import "C"

import (
	"context"
	"errors"
	"log/slog"
	"net"
	gohttp "net/http"
	"runtime/cgo"
	"strings"
	"sync"

	"github.com/sourcenetwork/defradb/acp/identity"
	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/client/options"
	defrahttp "github.com/sourcenetwork/defradb/http"
	"github.com/sourcenetwork/defradb/node"
)

// Node is a defradb.rs node in this process, shaped as Go DefraDB's
// `node.Node`: build it with New, set ReplicationFilter, PincHubs and
// StoreFileSize, then Start it. DB is set once it has started.
type Node struct {
	// DB is the database; nil until Start.
	DB *DB
	// APIURL is where Go DefraDB's HTTP API serves DB, once started, unless
	// the API is disabled.
	APIURL string
	// ReplicationFilter refuses replicated documents before anything of them
	// is stored. Set it between New and Start.
	ReplicationFilter ReplicationFilter
	// P2PResources is ignored: the pinc node has no resource manager. It is
	// logged once when set.
	P2PResources P2PResources
	// PincHubs are the pinc hubs (`<id>@<ip:port>`) the node joins. Set it
	// between New and Start.
	PincHubs []string
	// StoreFileSize is the store's compaction output target in bytes, Go's
	// Badger value log file size; 0 keeps the default. Set it between New
	// and Start.
	StoreFileSize int64

	opts    *options.NodeOptions
	handles []cgo.Handle
	server  *defrahttp.Server
	handler *defrahttp.Handler
	apiErr  chan error
	peerID  string
}

// P2PResources are the libp2p resource manager's budgets; zero keeps the
// default.
type P2PResources struct {
	// MemoryMiB is the memory budget in MiB.
	MemoryMiB uint64
	// FileDescriptors is the file descriptor budget.
	FileDescriptors uint64
	// MaxStreamsPerPeer is the streams one peer may hold open.
	MaxStreamsPerPeer uint64
}

// New resolves opts over Go DefraDB's defaults; nothing opens until Start.
func New(ctx context.Context, opts ...options.Enumerable[options.NodeOptions]) (*Node, error) {
	resolved := node.DefaultNodeOptions()
	applyOptions(&resolved, opts...)
	return &Node{opts: &resolved, apiErr: make(chan error, 1)}, nil
}

// APIError receives at most one error: the HTTP API's server stopping for
// any reason but Close, as Go DefraDB's `node.Node.APIError` does. It is
// never closed.
func (n *Node) APIError() <-chan error {
	return n.apiErr
}

// Options are the node's resolved options.
func (n *Node) Options() *options.NodeOptions {
	return n.opts
}

// Start opens the database, its pinc P2P endpoint when P2P is enabled and
// given a listen address, and Go DefraDB's HTTP API over it unless the API is
// disabled.
//
// Of the options it honours the store path and in-memory store, DisableP2P,
// DisableAPI, the HTTP options, the DB identity, EnableSigning,
// MaxTxnRetries, ChunkSize, the store's encryption key (32 bytes), the
// searchable encryption key, node access control, and the P2P listen
// address (the first), bootstrap peers (pinc `<id>@<ip:port>` strings),
// private key, GossipSub and relay switches. A remote document ACP is
// refused. Options the Rust node has no equivalent for are ignored.
func (n *Node) Start(ctx context.Context) error {
	o := n.opts
	if o.NodeACP.IsEnabled && !o.DB.Identity.HasValue() {
		return client.ErrCanNotStartNACWithoutIdentity
	}
	if o.DocumentACP.DocumentACPType == options.NodeRemoteDocumentACPType {
		return errNotSupported("remote document ACP")
	}
	peerID := ""
	if key := o.P2P.PrivateKey; len(key) > 0 {
		id, err := PeerID(key)
		if err != nil {
			return err
		}
		peerID = id
	}
	ids := &identities{}
	var a cargs
	defer a.free()

	var c C.struct_DefraNodeInitOptions
	if path := n.storePath(); path != "" {
		c.db_path = a.s(path)
	} else {
		c.in_memory = 1
	}
	if o.DB.MaxTxnRetries.HasValue() {
		c.max_transaction_retries = C.int(o.DB.MaxTxnRetries.Value())
	}
	if o.DB.ChunkSize.HasValue() {
		c.chunk_size = C.int(o.DB.ChunkSize.Value())
	}
	if key := o.Store.BadgerEncryptionKey; len(key) > 0 {
		c.store_encryption_key = a.bytes(key)
		c.store_encryption_key_len = C.int(len(key))
	}
	if key := o.DB.SearchableEncryptionKey; len(key) > 0 {
		c.searchable_encryption_key = a.bytes(key)
		c.searchable_encryption_key_len = C.int(len(key))
	}
	c.store_file_size = C.int64_t(n.StoreFileSize)
	// Go signs only with an identity. Without one the library would sign with
	// a key it generates per node, and docIDs derive from the signed blocks.
	if !o.DB.EnableSigning || !o.DB.Identity.HasValue() {
		c.disable_signing = 1
	}
	if o.DB.Identity.HasValue() {
		ptr, err := ids.identityPtr(o.DB.Identity.Value())
		if err != nil {
			ids.free()
			return err
		}
		c.identity_ptr = ptr
	}
	if o.NodeACP.IsEnabled {
		c.enable_node_acp = 1
	}
	if o.EnableDevelopment {
		c.enable_development = 1
	}
	if o.DisableP2P || len(o.P2P.ListenAddresses) == 0 {
		c.disable_p2p = 1
	} else {
		n.p2pOptions(&c, &a)
	}
	if n.ReplicationFilter != nil {
		h := cgo.NewHandle(n.ReplicationFilter)
		n.handles = append(n.handles, h)
		c.replication_filter = (*[0]byte)(C.defraSDKReplicationFilterShim)
		c.replication_filter_context = C.uintptr_t(h)
	}

	r := C.defra_node_new(c)
	if r.status != 0 {
		message := C.GoString(r.error)
		C.defra_new_node_result_free(&r)
		ids.free()
		n.freeHandles()
		return ffiError("start", message)
	}
	C.defra_new_node_result_free(&r)
	var self identity.Identity
	if o.DB.Identity.HasValue() {
		self = o.DB.Identity.Value()
	}
	db, err := openDB(C.uintptr_t(r.node_ptr), self, ids)
	if err != nil {
		_, _ = result(C.defra_node_close(r.node_ptr), "close")
		ids.free()
		n.freeHandles()
		return err
	}
	n.DB = db
	if peerID == "" {
		// Without a key the library generated one; its peer info carries the id.
		if addrs, err := db.peerAddresses(); err == nil && len(addrs) > 0 {
			if id, _, ok := strings.Cut(addrs[0], "@"); ok {
				peerID = id
			}
		}
	}
	n.peerID = peerID
	if o.DisableAPI {
		return nil
	}
	if err := n.startAPI(); err != nil {
		// A failed Start leaves nothing open.
		_ = n.Close(ctx)
		n.DB = nil
		return err
	}
	return nil
}

// storePath is where the node's store lives on disk, empty when it lives in
// memory.
func (n *Node) storePath() string {
	o := n.opts.Store
	if o.Path == "" || o.BadgerInMemory || o.Store == options.NodeMemoryStore {
		return ""
	}
	return o.Path
}

// startAPI serves Go DefraDB's HTTP handler over DB.
func (n *Node) startAPI() error {
	handler, err := defrahttp.NewHandler(n.DB, n.opts)
	if err != nil {
		return err
	}
	server, err := defrahttp.NewServer(handler, options.NodeHTTP().SetAll(n.opts.HTTP))
	if err != nil {
		handler.Close()
		return err
	}
	if err := server.SetListener(); err != nil {
		handler.Close()
		return err
	}
	go func() {
		if err := server.Serve(); err != nil && !errors.Is(err, gohttp.ErrServerClosed) {
			select {
			case n.apiErr <- err:
			default:
			}
		}
	}()
	n.handler, n.server, n.APIURL = handler, server, server.Address()
	return nil
}

// Close stops the API and closes the database.
func (n *Node) Close(ctx context.Context) error {
	var err error
	if n.server != nil {
		err = n.server.Shutdown(ctx)
	}
	if n.handler != nil {
		n.handler.Close()
	}
	if n.DB != nil {
		n.DB.Close()
	}
	n.freeHandles()
	return err
}

func (n *Node) freeHandles() {
	for _, h := range n.handles {
		h.Delete()
	}
	n.handles = nil
}

// p2pOptions puts the P2P options into c: the first listen address as
// pinc's `ip:port`, the bootstrap peers and pinc hubs comma-joined, the
// Ed25519 peer key and Go's GossipSub and relay switches.
func (n *Node) p2pOptions(c *C.struct_DefraNodeInitOptions, a *cargs) {
	o := n.opts.P2P
	c.listening_addresses = a.s(listenAddress(o.ListenAddresses[0]))
	if len(o.BootstrapPeers) > 0 {
		c.peers = a.list(o.BootstrapPeers)
	}
	if len(n.PincHubs) > 0 {
		c.pinc_hubs = a.list(n.PincHubs)
	}
	if key := o.PrivateKey; len(key) > 0 {
		c.p2p_private_key = a.bytes(key)
		c.p2p_private_key_len = C.int(len(key))
	}
	if o.EnablePubSub {
		c.enable_pub_sub = 1
	}
	if o.EnableRelay {
		c.enable_relay = 1
	}
	if n.P2PResources != (P2PResources{}) {
		resourcesIgnored.Do(func() {
			slog.Warn("defra: P2PResources is ignored: the pinc node has no resource manager")
		})
	}
}

// resourcesIgnored logs the P2PResources warning once per process.
var resourcesIgnored sync.Once

// listenAddress is a Go DefraDB multiaddr such as /ip4/<ip>/tcp/<port> as
// pinc's `ip:port`; anything else passes through.
func listenAddress(addr string) string {
	parts := strings.Split(addr, "/")
	if len(parts) < 5 || parts[0] != "" || (parts[3] != "tcp" && parts[3] != "udp") {
		return addr
	}
	switch parts[1] {
	case "ip4", "ip6", "dns", "dns4", "dns6":
		return net.JoinHostPort(parts[2], parts[4])
	default:
		return addr
	}
}
