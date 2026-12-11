package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"strings"

	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/client/options"
)

// Disconnect drops the connections to the peers at addresses.
func (s *store) Disconnect(ctx context.Context, addresses []string, opts ...options.Enumerable[options.DisconnectOptions]) error {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_disconnect(s.target(), a.list(addresses), C.DefraP2POptions{identity: id}), "disconnect")
	return err
}

// DeleteReplicator stops pushing the collections the options name (every
// collection when none) to the peer id names.
func (s *store) DeleteReplicator(ctx context.Context, id string, opts ...options.Enumerable[options.DeleteReplicatorOptions]) error {
	if err := s.outsideTxn("DeleteReplicator"); err != nil {
		return err
	}
	o := newOptions(opts...)
	ident, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	del := C.DefraReplicatorDeleteOptions{identity: ident, collections: a.opt(strings.Join(o.CollectionNames, ","))}
	_, err = result(C.defra_p2p_replicator_delete(s.target(), a.s(id), del), "delete_replicator")
	return err
}

// ListReplicators is every replicator with the collections it pushes.
func (s *store) ListReplicators(ctx context.Context, opts ...options.Enumerable[options.ListReplicatorsOptions]) ([]client.Replicator, error) {
	if err := s.outsideTxn("ListReplicators"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[[]client.Replicator](C.defra_p2p_replicator_list(s.target(), C.DefraP2POptions{identity: id}), "list_replicators")
}

// ListP2PCollections is the collections the node subscribes to.
func (s *store) ListP2PCollections(ctx context.Context, opts ...options.Enumerable[options.ListP2PCollectionsOptions]) ([]string, error) {
	if err := s.outsideTxn("ListP2PCollections"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[[]string](C.defra_p2p_collection_list(s.target(), C.DefraP2POptions{identity: id}), "list_p2p_collections")
}

// AddP2PDocuments subscribes the node to the documents docIDs names.
func (s *store) AddP2PDocuments(ctx context.Context, docIDs []string, opts ...options.Enumerable[options.AddP2PDocumentsOptions]) error {
	if err := s.outsideTxn("AddP2PDocuments"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_document_add(s.target(), a.list(docIDs), C.DefraP2POptions{identity: id}), "add_p2p_documents")
	return err
}

// DeleteP2PDocuments unsubscribes the node from the documents docIDs names.
func (s *store) DeleteP2PDocuments(ctx context.Context, docIDs []string, opts ...options.Enumerable[options.DeleteP2PDocumentsOptions]) error {
	if err := s.outsideTxn("DeleteP2PDocuments"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_document_delete(s.target(), a.list(docIDs), C.DefraP2POptions{identity: id}), "delete_p2p_documents")
	return err
}

// ListP2PDocuments is the documents the node subscribes to.
func (s *store) ListP2PDocuments(ctx context.Context, opts ...options.Enumerable[options.ListP2PDocumentsOptions]) ([]string, error) {
	if err := s.outsideTxn("ListP2PDocuments"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[[]string](C.defra_p2p_document_list(s.target(), C.DefraP2POptions{identity: id}), "list_p2p_documents")
}

// SyncDocuments fetches the documents docIDs names from the node's peers.
func (s *store) SyncDocuments(
	ctx context.Context,
	collectionName string,
	docIDs []string,
	opts ...options.Enumerable[options.SyncDocumentsOptions],
) error {
	o := newOptions(opts...)
	if o.BlockSyncTimeout.HasValue() {
		return errNotSupported("SyncDocuments with a BlockSyncTimeout")
	}
	if err := s.outsideTxn("SyncDocuments"); err != nil {
		return err
	}
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_document_sync(
		s.target(), a.s(collectionName), a.list(docIDs), C.DefraP2PSyncOptions{identity: id},
	), "sync_documents")
	return err
}

// SyncCollectionVersions fetches the collection versions versionIDs names
// from the node's peers.
func (s *store) SyncCollectionVersions(
	ctx context.Context,
	versionIDs []string,
	opts ...options.Enumerable[options.SyncCollectionVersionsOptions],
) error {
	if err := s.outsideTxn("SyncCollectionVersions"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_collection_sync_versions(
		s.target(), a.list(versionIDs), C.DefraP2PSyncOptions{identity: id},
	), "sync_collection_versions")
	return err
}

// SyncBranchableCollection fetches the branchable collection collectionID
// names from the node's peers.
func (s *store) SyncBranchableCollection(
	ctx context.Context,
	collectionID string,
	opts ...options.Enumerable[options.SyncBranchableCollectionOptions],
) error {
	if err := s.outsideTxn("SyncBranchableCollection"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	_, err = result(C.defra_p2p_collection_sync_branchable(
		s.target(), a.s(collectionID), C.DefraP2PSyncOptions{identity: id},
	), "sync_branchable_collection")
	return err
}

// nonNil is v, or an empty slice for nil, so it marshals as [] and not null.
func nonNil[T any](v []T) []T {
	if v == nil {
		return []T{}
	}
	return v
}
