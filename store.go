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
	"encoding/json"
	"strings"

	"github.com/sourcenetwork/defradb-go-sdk/internal/capi"
)

// store holds the methods a Node and a Transaction share. The C API takes a
// node's or a transaction's handle alike, so the methods are written once
// here and promoted to both types. The field is unexported: callers see the
// methods, never the embedding.
type store struct {
	handle uintptr
}

// Pointer returns the underlying node or transaction handle.
func (s *store) Pointer() uintptr {
	if s == nil {
		return 0
	}
	return s.handle
}

// -----------------------------------------------------------------------------
// Access control
// -----------------------------------------------------------------------------

// ACPAddDACPolicy adds a document access-control policy, YAML or JSON.
func (s *store) ACPAddDACPolicy(policy string, identity *Identity) (string, error) {
	return capi.ACPDACPolicyAdd(s.handle, identityPointer(identity), policy)
}

// ACPAddDACActorRelationship gives actor relation on document docID of
// collection.
func (s *store) ACPAddDACActorRelationship(collection, docID, relation, actor string, identity *Identity) (string, error) {
	return capi.ACPDACRelationshipAdd(s.handle, identityPointer(identity), collection, docID, relation, actor)
}

// ACPDeleteDACActorRelationship takes relation on document docID of
// collection from actor.
func (s *store) ACPDeleteDACActorRelationship(collection, docID, relation, actor string, identity *Identity) (string, error) {
	return capi.ACPDACRelationshipDelete(s.handle, identityPointer(identity), collection, docID, relation, actor)
}

// ACPDisableNAC turns node access control off for now.
func (s *store) ACPDisableNAC(identity *Identity) (string, error) {
	return capi.ACPNACDisable(s.handle, identityPointer(identity))
}

// ACPReEnableNAC turns node access control back on.
func (s *store) ACPReEnableNAC(identity *Identity) (string, error) {
	return capi.ACPNACReEnable(s.handle, identityPointer(identity))
}

// ACPAddNACActorRelationship adds an actor relationship to the node
// access-control policy.
func (s *store) ACPAddNACActorRelationship(relation, actor string, identity *Identity) (string, error) {
	return capi.ACPNACRelationshipAdd(s.handle, identityPointer(identity), relation, actor)
}

// ACPDeleteNACActorRelationship deletes an actor relationship from the node
// access-control policy.
func (s *store) ACPDeleteNACActorRelationship(relation, actor string, identity *Identity) (string, error) {
	return capi.ACPNACRelationshipDelete(s.handle, identityPointer(identity), relation, actor)
}

// ACPGetNACStatus returns the node access-control status as JSON.
func (s *store) ACPGetNACStatus(identity *Identity) (string, error) {
	return capi.ACPNACStatus(s.handle, identityPointer(identity))
}

// -----------------------------------------------------------------------------
// Backup, blocks and the store dump
// -----------------------------------------------------------------------------

// BasicExport exports the current data, or a subset of it, to a file.
//
// Collections names the collections to export; nil or empty exports every
// collection. Format is the export format, or empty for JSON. Pretty indents
// the output. The node must run in development mode (see
// [NodeInitOptions.EnableDevelopment]).
func (s *store) BasicExport(filepath string, collections []string, format string, pretty bool) error {
	_, err := capi.BackupExport(s.handle, filepath, strings.Join(collections, ","), format, pretty)
	return err
}

// BasicImport imports a JSON dataset from a file. The node must run in
// development mode (see [NodeInitOptions.EnableDevelopment]).
func (s *store) BasicImport(filepath string) error {
	_, err := capi.BackupImport(s.handle, filepath)
	return err
}

// VerifyBlockSignature verifies the signature of a block.
func (s *store) VerifyBlockSignature(keyType, publicKey, cid string, identity *Identity) (string, error) {
	return capi.BlockVerify(s.handle, keyType, publicKey, cid, identityPointer(identity))
}

// PrintDump logs the entire contents of the node's store. It is likely
// unwise to call this on a large database. The node must run in development
// mode (see [NodeInitOptions.EnableDevelopment]).
func (s *store) PrintDump() error {
	_, err := capi.PrintDump(s.handle)
	return err
}

// -----------------------------------------------------------------------------
// Collections
// -----------------------------------------------------------------------------

// AddCollection adds collection definitions from Schema Definition Language
// (SDL).
func (s *store) AddCollection(sdl string, identity *Identity) (string, error) {
	return capi.CollectionAdd(s.handle, sdl, false, identityPointer(identity))
}

// AddCollectionIfMissing adds collection definitions from SDL. It keeps a
// collection that already exists with the same definition and answers with it
// as if added, and fails on one that exists with a different definition.
func (s *store) AddCollectionIfMissing(sdl string, identity *Identity) (string, error) {
	return capi.CollectionAdd(s.handle, sdl, true, identityPointer(identity))
}

// DescribeCollection returns matching collection descriptions as JSON.
func (s *store) DescribeCollection(options CollectionOptions, identity *Identity) (string, error) {
	return capi.CollectionDescribe(s.handle, capiCollectionOptions(options), identityPointer(identity))
}

// PatchCollection applies a schema patch and an optional migration lens
// configuration.
func (s *store) PatchCollection(patch, lensConfig string, identity *Identity) (string, error) {
	return capi.CollectionPatch(s.handle, patch, lensConfig, identityPointer(identity))
}

// SetActiveCollection makes the selected collection version active.
func (s *store) SetActiveCollection(options CollectionOptions, identity *Identity) (string, error) {
	return capi.CollectionSetActive(s.handle, capiCollectionOptions(options), identityPointer(identity))
}

// TruncateCollection deletes every document in the selected collection.
//
// Truncation is not transactional: through a transaction it applies at once
// and stands if the transaction is discarded.
func (s *store) TruncateCollection(options CollectionOptions, identity *Identity) (string, error) {
	return capi.CollectionTruncate(s.handle, "", capiCollectionOptions(options), identityPointer(identity))
}

// TruncateCollectionFilter deletes the documents the selected collection's
// filter matches. An empty filter removes every document.
func (s *store) TruncateCollectionFilter(filter string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.CollectionTruncate(s.handle, filter, capiCollectionOptions(options), identityPointer(identity))
}

type collectionDescription struct {
	Name         string
	CollectionID string
	VersionID    string
}

// GetCollectionByName returns a handle for the active collection with the
// given name.
func (s *store) GetCollectionByName(name string, identity *Identity) (*Collection, error) {
	described, err := s.DescribeCollection(CollectionOptions{Name: name}, identity)
	if err != nil {
		return nil, err
	}
	var collections []collectionDescription
	if err := json.Unmarshal([]byte(described), &collections); err != nil {
		return nil, newError(err.Error())
	}
	if len(collections) == 0 {
		return nil, &Error{Message: "collection with name '" + name + "' not found"}
	}
	first := collections[0]
	collectionName := first.Name
	if collectionName == "" {
		collectionName = name
	}
	return &Collection{
		store:        s,
		name:         collectionName,
		collectionID: first.CollectionID,
		versionID:    first.VersionID,
	}, nil
}

// -----------------------------------------------------------------------------
// Documents
// -----------------------------------------------------------------------------

// AddDocument adds a JSON document to the selected collection.
//
// isEncrypted encrypts the document; encryptedFields is a comma-separated
// list of field names to encrypt.
func (s *store) AddDocument(jsonDocument string, isEncrypted bool, encryptedFields string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.DocumentAdd(s.handle, jsonDocument, isEncrypted, encryptedFields, capiCollectionOptions(options), identityPointer(identity))
}

// DeleteDocument deletes the document matching an ID and optional filter.
func (s *store) DeleteDocument(docID, filter string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.DocumentDelete(s.handle, docID, filter, capiCollectionOptions(options), identityPointer(identity))
}

// GetDocument returns a document by ID as JSON.
func (s *store) GetDocument(docID string, showDeleted bool, options CollectionOptions, identity *Identity) (string, error) {
	return capi.DocumentGet(s.handle, docID, showDeleted, capiCollectionOptions(options), identityPointer(identity))
}

// UpdateDocument updates the document matching an ID and optional filter.
func (s *store) UpdateDocument(docID, filter, updater string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.DocumentUpdate(s.handle, docID, filter, updater, capiCollectionOptions(options), identityPointer(identity))
}

// SaveDocuments saves each document of a JSON array: added if new, updated if
// it exists.
func (s *store) SaveDocuments(jsonDocuments string, isEncrypted bool, encryptedFields string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.DocumentSaveMany(s.handle, jsonDocuments, isEncrypted, encryptedFields, capiCollectionOptions(options), identityPointer(identity))
}

// PurgeDocuments permanently removes documents and their history from this
// node only; nothing is replicated. A document ID that names no document is
// skipped.
//
// It answers with the native JSON result, {"Count": n}.
func (s *store) PurgeDocuments(docIDs []string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.DocumentPurge(s.handle, docIDs, capiCollectionOptions(options), identityPointer(identity))
}

// -----------------------------------------------------------------------------
// Indexes
// -----------------------------------------------------------------------------

// NewEncryptedIndex creates an encrypted index on a collection field.
func (s *store) NewEncryptedIndex(collectionName, fieldName string, identity *Identity) (string, error) {
	return capi.EncryptedIndexNew(s.handle, collectionName, fieldName, "", identityPointer(identity))
}

// NewEncryptedIndexWithType creates an encrypted index of the given type
// (empty for the default, "equality").
func (s *store) NewEncryptedIndexWithType(collectionName, fieldName, indexType string, identity *Identity) (string, error) {
	return capi.EncryptedIndexNew(s.handle, collectionName, fieldName, indexType, identityPointer(identity))
}

// DeleteEncryptedIndex deletes an encrypted index from a collection field.
func (s *store) DeleteEncryptedIndex(collectionName, fieldName string, identity *Identity) (string, error) {
	return capi.EncryptedIndexDelete(s.handle, collectionName, fieldName, identityPointer(identity))
}

// ListEncryptedIndexes returns encrypted-index descriptions as JSON.
func (s *store) ListEncryptedIndexes(collectionName string, identity *Identity) (string, error) {
	return capi.EncryptedIndexList(s.handle, collectionName, identityPointer(identity))
}

// NewIndex creates an index on the selected collection.
//
// indexName may be empty to generate one. fields holds comma-separated field
// names with optional ASC or DESC order. isUnique requires indexed values to
// be unique.
func (s *store) NewIndex(indexName, fields string, isUnique bool, options CollectionOptions, identity *Identity) (string, error) {
	return capi.IndexNew(s.handle, indexName, fields, isUnique, "", capiCollectionOptions(options), identityPointer(identity))
}

// NewVectorIndex creates a vector index from its JSON description on the
// selected collection. An empty vectorJSON creates an ordered index, as
// NewIndex does.
func (s *store) NewVectorIndex(indexName, fields string, isUnique bool, vectorJSON string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.IndexNew(s.handle, indexName, fields, isUnique, vectorJSON, capiCollectionOptions(options), identityPointer(identity))
}

// DeleteIndex deletes an index from the selected collection.
func (s *store) DeleteIndex(indexName string, options CollectionOptions, identity *Identity) (string, error) {
	return capi.IndexDelete(s.handle, indexName, capiCollectionOptions(options), identityPointer(identity))
}

// ListIndexes returns index descriptions for the selected collection as
// JSON. With no collection chosen, every collection's indexes are listed.
func (s *store) ListIndexes(options CollectionOptions, identity *Identity) (string, error) {
	return capi.IndexList(s.handle, capiCollectionOptions(options), identityPointer(identity))
}

// -----------------------------------------------------------------------------
// Identity, lenses and views
// -----------------------------------------------------------------------------

// GetNodeIdentity returns the public identity of the node as JSON.
func (s *store) GetNodeIdentity() (string, error) {
	return capi.NodeIdentity(s.handle)
}

// AddLens adds a lens from its configuration and answers with its CID.
func (s *store) AddLens(config string, identity *Identity) (string, error) {
	return capi.LensAdd(s.handle, config, identityPointer(identity))
}

// ListLenses returns registered lens descriptions as JSON.
func (s *store) ListLenses(identity *Identity) (string, error) {
	return capi.LensList(s.handle, identityPointer(identity))
}

// SetLens sets a migration lens between collection versions.
func (s *store) SetLens(src, dst, config string, identity *Identity) (string, error) {
	return capi.LensSet(s.handle, src, dst, config, identityPointer(identity))
}

// AddView creates a view from a query, an SDL definition and an optional
// transform CID.
func (s *store) AddView(query, sdl, transformCID string, identity *Identity) (string, error) {
	return capi.ViewAdd(s.handle, query, sdl, transformCID, identityPointer(identity))
}

// RefreshView refreshes the selected view.
func (s *store) RefreshView(options CollectionOptions, identity *Identity) (string, error) {
	return capi.ViewRefresh(s.handle, capiCollectionOptions(options), identityPointer(identity))
}

// -----------------------------------------------------------------------------
// Queries and batch signing
// -----------------------------------------------------------------------------

// ExecuteQuery executes a GraphQL request and returns its result as JSON.
//
// operationName selects the operation when the request has several; variables
// is the variables object as JSON. Both may be empty.
func (s *store) ExecuteQuery(query, operationName, variables string, identity *Identity) (string, error) {
	status, value, errMsg := capi.QueryExecute(s.handle, query, identityPointer(identity), operationName, variables)
	switch status {
	case 0:
		return value, nil
	case 2:
		return "", &Error{Message: "the request is a subscription: use Subscribe or SubscribeEvents"}
	default:
		return "", newError(errMsg)
	}
}

// ExecuteQueryAsync executes a GraphQL request without blocking the calling
// goroutine. Await the returned future for the response, or for DefraDB's
// error.
func (s *store) ExecuteQueryAsync(query, operationName, variables string, identity *Identity) *QueryFuture {
	future := newQueryFuture()
	capi.QueryExecuteAsync(
		s.handle, query, identityPointer(identity), operationName, variables, future.complete,
	)
	return future
}

// BatchStart starts collecting the blocks the caller's writes create, so
// that BatchSign signs them together.
func (s *store) BatchStart(identity *Identity) (string, error) {
	return capi.BatchStart(s.handle, identityPointer(identity))
}

// BatchSign signs the blocks collected since BatchStart.
func (s *store) BatchSign(identity *Identity) (string, error) {
	return capi.BatchSign(s.handle, identityPointer(identity))
}
