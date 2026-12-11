package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"

	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/client/options"
)

// ListIndexes is every collection's indexes, by collection name.
func (s *store) ListIndexes(
	ctx context.Context,
	opts ...options.Enumerable[options.ListIndexesOptions],
) (map[client.CollectionName][]client.ListIndexesResult, error) {
	if err := s.outsideTxn("ListIndexes"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[map[client.CollectionName][]client.ListIndexesResult](
		C.defra_index_list(s.target(), C.DefraIndexListOptions{identity: id}), "list_indexes",
	)
}

// ListAllEncryptedIndexes is every collection's encrypted indexes, by
// collection name.
func (s *store) ListAllEncryptedIndexes(
	ctx context.Context,
	opts ...options.Enumerable[options.ListAllEncryptedIndexesOptions],
) (map[client.CollectionName][]client.EncryptedIndexDescription, error) {
	if err := s.outsideTxn("ListAllEncryptedIndexes"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	return call[map[client.CollectionName][]client.EncryptedIndexDescription](
		C.defra_encrypted_index_list(s.target(), C.DefraEncryptedIndexListOptions{identity: id}), "list_all_encrypted_indexes",
	)
}

// NewIndex adds the ordered index req describes. The library builds ordered
// indexes only, so a vector index is not supported.
func (c *Collection) NewIndex(
	ctx context.Context,
	req client.NewIndexRequest,
	opts ...options.Enumerable[options.NewCollectionIndexOptions],
) (client.IndexDescription, error) {
	if req.Vector != nil {
		return client.IndexDescription{}, errNotSupported("NewIndex of a vector index")
	}
	if err := c.st.outsideTxn("NewIndex"); err != nil {
		return client.IndexDescription{}, err
	}
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return client.IndexDescription{}, err
	}
	var a cargs
	defer a.free()
	fields := make([]string, len(req.Fields))
	for i, f := range req.Fields {
		fields[i] = f.Name
		if f.Descending {
			fields[i] += ":DESC"
		}
	}
	index := C.DefraIndexNewOptions{identity: id, collection_name: a.s(c.Name()), name: a.opt(req.Name)}
	if req.Unique {
		index.unique = 1
	}
	return call[client.IndexDescription](C.defra_index_new(c.st.target(), a.list(fields), index), "new_index")
}

// DeleteIndex drops the index named indexName.
func (c *Collection) DeleteIndex(
	ctx context.Context,
	indexName string,
	opts ...options.Enumerable[options.DeleteCollectionIndexOptions],
) error {
	if err := c.st.outsideTxn("DeleteIndex"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	del := C.DefraIndexDeleteOptions{identity: id, collection_name: a.s(c.Name())}
	_, err = result(C.defra_index_delete(c.st.target(), a.s(indexName), del), "delete_index")
	return err
}

// ListIndexes is the collection's indexes.
func (c *Collection) ListIndexes(
	ctx context.Context,
	opts ...options.Enumerable[options.ListCollectionIndexesOptions],
) ([]client.ListIndexesResult, error) {
	if err := c.st.outsideTxn("ListIndexes"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	var a cargs
	defer a.free()
	list := C.DefraIndexListOptions{identity: id, collection_name: a.s(c.Name())}
	return call[[]client.ListIndexesResult](C.defra_index_list(c.st.target(), list), "list_indexes")
}

// NewEncryptedIndex adds the encrypted index desc describes.
func (c *Collection) NewEncryptedIndex(
	ctx context.Context,
	desc client.EncryptedIndexDescription,
	opts ...options.Enumerable[options.NewEncryptedIndexOptions],
) (client.EncryptedIndexDescription, error) {
	if err := c.st.outsideTxn("NewEncryptedIndex"); err != nil {
		return client.EncryptedIndexDescription{}, err
	}
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return client.EncryptedIndexDescription{}, err
	}
	var a cargs
	defer a.free()
	index := C.DefraEncryptedIndexNewOptions{identity: id, collection_name: a.s(c.Name())}
	return call[client.EncryptedIndexDescription](
		C.defra_encrypted_index_new(c.st.target(), a.s(desc.FieldName), index), "new_encrypted_index",
	)
}

// DeleteEncryptedIndex drops the encrypted index on fieldName.
func (c *Collection) DeleteEncryptedIndex(
	ctx context.Context,
	fieldName string,
	opts ...options.Enumerable[options.DeleteEncryptedIndexOptions],
) error {
	if err := c.st.outsideTxn("DeleteEncryptedIndex"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	del := C.DefraEncryptedIndexDeleteOptions{identity: id, collection_name: a.s(c.Name())}
	_, err = result(C.defra_encrypted_index_delete(c.st.target(), a.s(fieldName), del), "delete_encrypted_index")
	return err
}

// ListEncryptedIndexes is the collection's encrypted indexes.
func (c *Collection) ListEncryptedIndexes(
	ctx context.Context,
	opts ...options.Enumerable[options.ListCollectionEncryptedIndexesOptions],
) ([]client.EncryptedIndexDescription, error) {
	if err := c.st.outsideTxn("ListEncryptedIndexes"); err != nil {
		return nil, err
	}
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	var a cargs
	defer a.free()
	list := C.DefraEncryptedIndexListOptions{identity: id, collection_name: a.s(c.Name())}
	return call[[]client.EncryptedIndexDescription](
		C.defra_encrypted_index_list(c.st.target(), list), "list_encrypted_indexes",
	)
}
