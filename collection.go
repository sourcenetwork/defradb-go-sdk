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

import "github.com/sourcenetwork/defradb-go-sdk/internal/capi"

// Collection is a collection of a node or a transaction, as
// [Node.GetCollectionByName] or [Transaction.GetCollectionByName] returns it.
//
// Its document and index methods work on this collection, through the store
// it came from: the node's, or the transaction's.
type Collection struct {
	store        *store
	name         string
	collectionID string
	versionID    string
}

// Name returns the collection's name.
func (c *Collection) Name() string {
	return c.name
}

// VersionID returns the collection version's ID.
func (c *Collection) VersionID() string {
	return c.versionID
}

// CollectionID returns the collection's ID.
func (c *Collection) CollectionID() string {
	return c.collectionID
}

// Pointer returns the handle of the node or transaction the collection
// belongs to.
func (c *Collection) Pointer() uintptr {
	if c == nil || c.store == nil {
		return 0
	}
	return c.store.handle
}

// handle is the store handle, or 0 for a Collection not made by
// GetCollectionByName. DefraDB answers 0 with an invalid-handle error.
func (c *Collection) handle() uintptr {
	return c.Pointer()
}

func (c *Collection) options() capi.CollectionOptions {
	return capi.CollectionOptions{
		Version:      c.versionID,
		CollectionID: c.collectionID,
		Name:         c.name,
	}
}

// AddDocument adds a JSON document to this collection.
func (c *Collection) AddDocument(jsonDocument string, isEncrypted bool, encryptedFields string, identity *Identity) (string, error) {
	return capi.DocumentAdd(c.handle(), jsonDocument, isEncrypted, encryptedFields, c.options(), identityPointer(identity))
}

// DeleteDocument deletes the document matching an ID and optional filter.
func (c *Collection) DeleteDocument(docID, filter string, identity *Identity) (string, error) {
	return capi.DocumentDelete(c.handle(), docID, filter, c.options(), identityPointer(identity))
}

// GetDocument returns a document by ID as JSON.
func (c *Collection) GetDocument(docID string, showDeleted bool, identity *Identity) (string, error) {
	return capi.DocumentGet(c.handle(), docID, showDeleted, c.options(), identityPointer(identity))
}

// UpdateDocument updates the document matching an ID and optional filter.
func (c *Collection) UpdateDocument(docID, filter, updater string, identity *Identity) (string, error) {
	return capi.DocumentUpdate(c.handle(), docID, filter, updater, c.options(), identityPointer(identity))
}

// SaveDocuments saves each document of a JSON array into this collection:
// added if new, updated if it exists.
func (c *Collection) SaveDocuments(jsonDocuments string, isEncrypted bool, encryptedFields string, identity *Identity) (string, error) {
	return capi.DocumentSaveMany(c.handle(), jsonDocuments, isEncrypted, encryptedFields, c.options(), identityPointer(identity))
}

// PurgeDocuments permanently removes documents of this collection and their
// history from this node only; nothing is replicated.
func (c *Collection) PurgeDocuments(docIDs []string, identity *Identity) (string, error) {
	return capi.DocumentPurge(c.handle(), docIDs, c.options(), identityPointer(identity))
}

// NewEncryptedIndex creates an encrypted index on a collection field.
func (c *Collection) NewEncryptedIndex(collectionName, fieldName string, identity *Identity) (string, error) {
	return capi.EncryptedIndexNew(c.handle(), collectionName, fieldName, "", identityPointer(identity))
}

// NewEncryptedIndexWithType creates an encrypted index of the given type
// (empty for the default, "equality").
func (c *Collection) NewEncryptedIndexWithType(collectionName, fieldName, indexType string, identity *Identity) (string, error) {
	return capi.EncryptedIndexNew(c.handle(), collectionName, fieldName, indexType, identityPointer(identity))
}

// DeleteEncryptedIndex deletes an encrypted index from a collection field.
func (c *Collection) DeleteEncryptedIndex(collectionName, fieldName string, identity *Identity) (string, error) {
	return capi.EncryptedIndexDelete(c.handle(), collectionName, fieldName, identityPointer(identity))
}

// ListEncryptedIndexes returns encrypted-index descriptions as JSON.
func (c *Collection) ListEncryptedIndexes(collectionName string, identity *Identity) (string, error) {
	return capi.EncryptedIndexList(c.handle(), collectionName, identityPointer(identity))
}

// NewIndex creates an index on this collection.
func (c *Collection) NewIndex(indexName, fields string, isUnique bool, identity *Identity) (string, error) {
	return capi.IndexNew(c.handle(), indexName, fields, isUnique, "", c.options(), identityPointer(identity))
}

// NewVectorIndex creates a vector index from its JSON description on this
// collection. An empty vectorJSON creates an ordered index, as NewIndex does.
func (c *Collection) NewVectorIndex(indexName, fields string, isUnique bool, vectorJSON string, identity *Identity) (string, error) {
	return capi.IndexNew(c.handle(), indexName, fields, isUnique, vectorJSON, c.options(), identityPointer(identity))
}

// DeleteIndex deletes an index from this collection.
func (c *Collection) DeleteIndex(indexName string, identity *Identity) (string, error) {
	return capi.IndexDelete(c.handle(), indexName, c.options(), identityPointer(identity))
}

// ListIndexes returns this collection's index descriptions as JSON.
func (c *Collection) ListIndexes(identity *Identity) (string, error) {
	return capi.IndexList(c.handle(), c.options(), identityPointer(identity))
}
