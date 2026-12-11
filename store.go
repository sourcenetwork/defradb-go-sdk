package defra

/*
#include <stdlib.h>
#include "defradb.h"
*/
import "C"

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/sourcenetwork/defradb/acp/identity"
	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/client/options"
	"github.com/sourcenetwork/immutable"
	lensmodel "github.com/sourcenetwork/lens/host-go/config/model"
)

// store is what a database and a transaction both offer, Go's `client.Store`,
// in the transaction txn names when it is set. Methods the Rust SDK does not
// offer return ErrNotSupported.
type store struct {
	ptr C.uintptr_t
	// txn is the transaction handle, 0 for none.
	txn C.uintptr_t
	// self is the node's own identity, nil when it has none.
	self identity.Identity
	ids  *identities
}

// target is the handle calls take: the transaction, or else the node.
func (s *store) target() C.uintptr_t {
	if s.txn != 0 {
		return s.txn
	}
	return s.ptr
}

// identity is the library handle of an option's identity, 0 for none.
func (s *store) identity(id immutable.Option[identity.Identity]) (C.uintptr_t, error) {
	return s.ids.handle(id)
}

// AddCollection adds the collections the GraphQL SDL describes.
func (s *store) AddCollection(
	ctx context.Context,
	sdl string,
	opts ...options.Enumerable[options.AddCollectionOptions],
) ([]client.CollectionVersion, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	var a cargs
	defer a.free()
	raw, err := result(C.defra_collection_add(s.target(), a.s(stripComments(sdl)), C.DefraCollectionAddOptions{identity: id}), "add_collection")
	if err != nil {
		return nil, err
	}
	return decode[[]client.CollectionVersion](raw, "add_collection")
}

// ExecRequest runs a GraphQL request. A subscription's results arrive on
// the result's Subscription channel until ctx ends.
func (s *store) ExecRequest(
	ctx context.Context,
	request string,
	opts ...options.Enumerable[options.ExecRequestOptions],
) *client.RequestResult {
	o := newOptions(opts...)
	operation := ""
	if o.OperationName.HasValue() {
		operation = o.OperationName.Value()
	}
	return s.execOperation(ctx, request, operation, o.Identity, o.Variables)
}

// exec runs request as id with variables.
func (s *store) exec(
	ctx context.Context,
	request string,
	id immutable.Option[identity.Identity],
	variables map[string]any,
) *client.RequestResult {
	return s.execOperation(ctx, request, "", id, variables)
}

func (s *store) execOperation(
	ctx context.Context,
	request string,
	operation string,
	id immutable.Option[identity.Identity],
	variables map[string]any,
) *client.RequestResult {
	ident, err := s.identity(id)
	if err != nil {
		return errResult(err)
	}
	var a cargs
	defer a.free()
	opts := C.DefraQueryOptions{identity: ident, operation_name: a.opt(operation)}
	if len(variables) > 0 {
		if opts.variables, err = a.json(variables); err != nil {
			return errResult(err)
		}
	}
	r := C.defra_query_execute(s.target(), a.s(request), opts)
	if r.status == 2 {
		subID := C.GoString(r.value)
		C.defra_result_free(&r)
		return &client.RequestResult{Subscription: subscribe(ctx, subID)}
	}
	raw, err := result(r, "exec_request")
	if err != nil {
		return errResult(err)
	}
	return &client.RequestResult{GQL: gqlResult(raw)}
}

// gqlResult is the GraphQL response JSON raw holds.
func gqlResult(raw string) client.GQLResult {
	var response struct {
		Data   any `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
		Extensions *client.GQLExtensions `json:"extensions"`
	}
	decoder := json.NewDecoder(strings.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&response); err != nil {
		return client.GQLResult{Errors: []error{err}}
	}
	out := client.GQLResult{Data: goShaped(response.Data), Extensions: response.Extensions}
	for _, e := range response.Errors {
		out.Errors = append(out.Errors, fmt.Errorf("%s", e.Message))
	}
	return out
}

// stripComments drops whole-line `#` comments from sdl. The library's parser
// can read a comment ending in `word:` as a field.
func stripComments(sdl string) string {
	lines := strings.Split(sdl, "\n")
	kept := lines[:0]
	for _, line := range lines {
		if !strings.HasPrefix(strings.TrimSpace(line), "#") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "\n")
}

// goShaped gives decoded GraphQL data the types Go defra returns, so callers
// written against it keep working: object lists as []map[string]any, an
// integer as int64 (uint64 past its range) and any other number as float64.
func goShaped(v any) any {
	switch v := v.(type) {
	case map[string]any:
		for k, e := range v {
			v[k] = goShaped(e)
		}
		return v
	case []any:
		rows := make([]map[string]any, 0, len(v))
		for i, e := range v {
			v[i] = goShaped(e)
			if row, ok := v[i].(map[string]any); ok {
				rows = append(rows, row)
			}
		}
		if len(rows) != len(v) {
			return v
		}
		return rows
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return n
		}
		if n, err := strconv.ParseUint(v.String(), 10, 64); err == nil {
			return n
		}
		f, _ := v.Float64()
		return f
	}
	return v
}

func errResult(err error) *client.RequestResult {
	return &client.RequestResult{GQL: client.GQLResult{Errors: []error{err}}}
}

// GetCollectionByName is the active collection named name.
func (s *store) GetCollectionByName(
	ctx context.Context,
	name client.CollectionName,
	opts ...options.Enumerable[options.GetCollectionByNameOptions],
) (client.Collection, error) {
	o := newOptions(opts...)
	selector := options.GetCollections().SetCollectionName(string(name))
	if o.Identity.HasValue() {
		selector.SetIdentity(o.Identity.Value())
	}
	found, err := s.GetCollections(ctx, selector)
	if err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return nil, client.NewErrCollectionNotFoundForName(string(name))
	}
	return found[0], nil
}

// GetCollections is the collections the options select: active ones unless
// GetInactive, narrowed by name, collection ID, version ID and set ID.
func (s *store) GetCollections(
	ctx context.Context,
	opts ...options.Enumerable[options.GetCollectionsOptions],
) ([]client.Collection, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	describe := C.DefraCollectionDescribeOptions{identity: id, collection_get_inactive: 1}
	raw, err := result(C.defra_collection_describe(s.target(), describe), "get_collections")
	if err != nil {
		return nil, err
	}
	versions, err := decode[[]client.CollectionVersion](raw, "get_collections")
	if err != nil {
		return nil, err
	}
	inactive := o.GetInactive.HasValue() && o.GetInactive.Value()
	var out []client.Collection
	for _, v := range versions {
		switch {
		case !inactive && !v.IsActive && !o.VersionID.HasValue(),
			o.CollectionName.HasValue() && v.Name != o.CollectionName.Value(),
			o.CollectionID.HasValue() && v.CollectionID != o.CollectionID.Value(),
			o.VersionID.HasValue() && v.VersionID != o.VersionID.Value(),
			o.CollectionSetID.HasValue() &&
				(!v.CollectionSet.HasValue() || v.CollectionSet.Value().CollectionSetID != o.CollectionSetID.Value()):
			continue
		}
		out = append(out, &Collection{st: *s, version: v})
	}
	return out, nil
}

// AddView adds a view: the collection sdl describes, filled by gqlQuery and
// the lens the options' TransformCID names.
func (s *store) AddView(
	ctx context.Context,
	gqlQuery string,
	sdl string,
	opts ...options.Enumerable[options.AddViewOptions],
) ([]client.CollectionVersion, error) {
	if s.txn != 0 {
		return nil, errNotSupported("AddView in a transaction")
	}
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return nil, err
	}
	var a cargs
	defer a.free()
	view := C.DefraViewAddOptions{identity: id}
	if o.TransformCID.HasValue() {
		view.transform_cid = a.s(o.TransformCID.Value())
	}
	raw, err := result(C.defra_view_add(s.target(), a.s(gqlQuery), a.s(sdl), view), "add_view")
	if err != nil {
		return nil, err
	}
	return decode[[]client.CollectionVersion](raw, "add_view")
}

// AddLens stores lens and returns its CID.
func (s *store) AddLens(
	ctx context.Context,
	lens lensmodel.Lens,
	opts ...options.Enumerable[options.AddLensOptions],
) (string, error) {
	o := newOptions(opts...)
	id, err := s.identity(o.Identity)
	if err != nil {
		return "", err
	}
	var a cargs
	defer a.free()
	lensJSON, err := a.json(lens)
	if err != nil {
		return "", err
	}
	raw, err := result(C.defra_lens_add(s.target(), lensJSON, C.DefraLensOptions{identity: id}), "add_lens")
	if err != nil {
		return "", err
	}
	if id, err := decode[string](raw, "add_lens"); err == nil {
		return id, nil
	}
	return raw, nil
}

// decode is raw unmarshalled as T.
func decode[T any](raw string, op string) (T, error) {
	var v T
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return v, fmt.Errorf("defra: %s: %w", op, err)
	}
	return v, nil
}
