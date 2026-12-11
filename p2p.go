package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"fmt"
	"strings"

	"github.com/sourcenetwork/defradb/client/options"
)

// PeerInfo is the addresses the node's pinc endpoint listens on, bare
// `ip:port` strings; nil when P2P is off. Node.PeerID gives the peer id that
// makes one a `<id>@<ip:port>` address.
func (s *store) PeerInfo(ctx context.Context, opts ...options.Enumerable[options.PeerInfoOptions]) ([]string, error) {
	full, err := s.peerAddresses(opts...)
	if err != nil {
		return nil, err
	}
	for i, addr := range full {
		if _, bare, ok := strings.Cut(addr, "@"); ok {
			full[i] = bare
		}
	}
	return full, nil
}

// peerAddresses is the library's peer info: `<id>@<ip:port>` strings.
func (s *store) peerAddresses(opts ...options.Enumerable[options.PeerInfoOptions]) ([]string, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[[]string](C.defra_p2p_info(s.target(), C.DefraP2POptions{identity: id}), "peer_info")
}

// ActivePeers is the peers the node is connected to.
func (s *store) ActivePeers(ctx context.Context, opts ...options.Enumerable[options.ActivePeersOptions]) ([]string, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[[]string](C.defra_p2p_peer_list(s.target(), C.DefraP2POptions{identity: id}), "active_peers")
}

// Connect connects to the peers at addresses, pinc `<id>@<ip:port>`
// strings passed through untouched.
func (s *store) Connect(ctx context.Context, addresses []string, opts ...options.Enumerable[options.ConnectOptions]) error {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_connect(s.target(), a.list(addresses), C.DefraP2POptions{identity: id}), "connect")
	return err
}

// AddReplicator pushes the collections the options name (every collection
// when none) to the peers at addresses.
func (s *store) AddReplicator(
	ctx context.Context,
	addresses []string,
	opts ...options.Enumerable[options.AddReplicatorOptions],
) error {
	if err := s.outsideTxn("AddReplicator"); err != nil {
		return err
	}
	if len(addresses) == 0 {
		return fmt.Errorf("defra: add_replicator: at least one address is required")
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_replicator_add(
		s.target(), a.list(o.CollectionNames), a.list(addresses), C.DefraReplicatorAddOptions{identity: id},
	), "add_replicator")
	return err
}

// AddP2PCollections subscribes the node to the named collections' topics.
func (s *store) AddP2PCollections(
	ctx context.Context,
	collectionNames []string,
	opts ...options.Enumerable[options.AddP2PCollectionsOptions],
) error {
	if err := s.outsideTxn("AddP2PCollections"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_collection_add(s.target(), a.list(collectionNames), C.DefraP2POptions{identity: id}), "add_p2p_collections")
	return err
}

// DeleteP2PCollections unsubscribes the node from the named collections'
// topics.
func (s *store) DeleteP2PCollections(
	ctx context.Context,
	collectionNames []string,
	opts ...options.Enumerable[options.DeleteP2PCollectionsOptions],
) error {
	if err := s.outsideTxn("DeleteP2PCollections"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_collection_delete(s.target(), a.list(collectionNames), C.DefraP2POptions{identity: id}), "delete_p2p_collections")
	return err
}
