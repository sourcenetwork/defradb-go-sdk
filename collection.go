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
	"slices"
	"strings"

	"github.com/sourcenetwork/defradb/acp/identity"
	"github.com/sourcenetwork/defradb/client"
	"github.com/sourcenetwork/defradb/client/options"
	"github.com/sourcenetwork/immutable"
)

// Collection is one version of a collection, read and written through the
// store it came from: Go's `client.Collection`. Methods the Rust SDK does
// not offer return ErrNotSupported.
type Collection struct {
	st      store
	version client.CollectionVersion
}

var _ client.Collection = (*Collection)(nil)

// Name is the collection's name.
func (c *Collection) Name() string { return c.version.Name }

// Version is the collection version this handle reads and writes.
func (c *Collection) Version() client.CollectionVersion { return c.version }

// VersionID is the collection version's ID.
func (c *Collection) VersionID() string { return c.version.VersionID }

// CollectionID is the ID every version of the collection shares.
func (c *Collection) CollectionID() string { return c.version.CollectionID }

// AddDocument adds doc, which must not exist yet, and sets its saved DocID.
func (c *Collection) AddDocument(
	ctx context.Context,
	doc *client.Document,
	opts ...options.Enumerable[options.AddDocumentOptions],
) error {
	return c.AddManyDocuments(ctx, []*client.Document{doc}, opts...)
}

// AddManyDocuments adds docs in one request, none of which may exist yet.
func (c *Collection) AddManyDocuments(
	ctx context.Context,
	docs []*client.Document,
	opts ...options.Enumerable[options.AddDocumentOptions],
) error {
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return err
	}
	inputs := make([]json.RawMessage, len(docs))
	for i, doc := range docs {
		raw, err := doc.ToJSONPatch()
		if err != nil {
			return err
		}
		inputs[i] = raw
	}
	var a cargs
	defer a.free()
	docsJSON, err := a.json(inputs)
	if err != nil {
		return err
	}
	add := C.DefraDocumentAddOptions{
		identity:         id,
		collection_name:  a.s(c.Name()),
		encrypted_fields: a.opt(strings.Join(o.EncryptedFields, ",")),
		signing:          signing(o.EnableSigning),
	}
	if o.EncryptDoc {
		add.encrypt = 1
	}
	ids, err := call[[]string](C.defra_document_add(c.st.target(), docsJSON, add), "add_"+c.Name())
	if err != nil {
		return err
	}
	if len(ids) != len(docs) {
		return fmt.Errorf("defra: add_%s: %d documents added, %d returned", c.Name(), len(docs), len(ids))
	}
	for i, raw := range ids {
		docID, err := client.NewDocIDFromString(raw)
		if err != nil {
			return err
		}
		client.ApplySavedDocumentID(docs[i], docID)
		docs[i].Clean()
	}
	return nil
}

// signing is the library's block signing choice for an option: 0 keeps the
// node's own, 1 signs, -1 does not.
func signing(enable immutable.Option[bool]) C.int {
	switch {
	case !enable.HasValue():
		return 0
	case enable.Value():
		return 1
	default:
		return -1
	}
}

// UpdateDocument writes doc's changed values over the document its DocID
// names. A DocID that names no document is client.ErrDocumentNotFoundOrNotAuthorized,
// as Go DefraDB returns: an update never adds a document.
func (c *Collection) UpdateDocument(
	ctx context.Context,
	doc *client.Document,
	opts ...options.Enumerable[options.UpdateDocumentOptions],
) error {
	o := newOptions(opts...)
	input, err := doc.ToJSONPatch()
	if err != nil {
		return err
	}
	if o.EnableSigning.HasValue() {
		if err := c.updateSigned(doc.ID().String(), string(input), o.Identity, o.EnableSigning); err != nil {
			return err
		}
		doc.Clean()
		return nil
	}
	name := c.Name()
	request := fmt.Sprintf(
		`mutation($input: %sMutationInputArg) { update_%s(docID: %q, input: $input) { _docID } }`,
		name, name, doc.ID().String(),
	)
	res := c.st.exec(ctx, request, o.Identity, map[string]any{"input": json.RawMessage(input)})
	if len(res.GQL.Errors) > 0 {
		return res.GQL.Errors[0]
	}
	if len(docIDs(res.GQL.Data, "update_"+name)) == 0 {
		return client.ErrDocumentNotFoundOrNotAuthorized
	}
	doc.Clean()
	return nil
}

// SaveDocument adds doc, or updates it when it exists.
func (c *Collection) SaveDocument(
	ctx context.Context,
	doc *client.Document,
	opts ...options.Enumerable[options.SaveDocumentOptions],
) error {
	return c.SaveManyDocuments(ctx, []*client.Document{doc}, opts...)
}

// SaveManyDocuments saves docs in order in one transaction: every document
// is stored or none is.
func (c *Collection) SaveManyDocuments(
	ctx context.Context,
	docs []*client.Document,
	opts ...options.Enumerable[options.SaveDocumentOptions],
) error {
	o := newOptions(opts...)
	if o.EnableSigning.HasValue() {
		return errNotSupported("SaveManyDocuments with EnableSigning")
	}
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return err
	}
	values := make([]map[string]any, 0, len(docs))
	for _, doc := range docs {
		value, err := doc.ToMap()
		if err != nil {
			return err
		}
		if doc.ID().IsValid() {
			value["_docID"] = doc.ID().String()
		} else {
			delete(value, "_docID")
		}
		values = append(values, value)
	}
	var a cargs
	defer a.free()
	docsJSON, err := a.json(values)
	if err != nil {
		return err
	}
	save := C.DefraDocumentAddOptions{
		identity:         id,
		collection_name:  a.s(c.Name()),
		encrypted_fields: a.opt(strings.Join(o.EncryptedFields, ",")),
	}
	if o.EncryptDoc {
		save.encrypt = 1
	}
	saved, err := call[[]string](C.defra_document_save_many(c.st.target(), docsJSON, save), "save_many_documents")
	if err != nil {
		return err
	}
	for i, id := range saved {
		if i >= len(docs) {
			break
		}
		docID, err := client.NewDocIDFromString(id)
		if err != nil {
			return err
		}
		client.ApplySavedDocumentID(docs[i], docID)
		docs[i].Clean()
	}
	return nil
}

// GetDocument is the document docID names, with its scalar fields.
func (c *Collection) GetDocument(
	ctx context.Context,
	docID client.DocID,
	opts ...options.Enumerable[options.GetDocumentOptions],
) (*client.Document, error) {
	o := newOptions(opts...)
	var fields []string
	for _, field := range c.version.Fields {
		if field.Kind.IsObject() || strings.HasPrefix(field.Name, "_") {
			continue
		}
		fields = append(fields, field.Name)
	}
	args := fmt.Sprintf(`docID: %q`, docID.String())
	if o.ShowDeleted {
		args += ", showDeleted: true"
	}
	request := fmt.Sprintf(`query { %s(%s) { _docID %s } }`, c.Name(), args, strings.Join(fields, " "))
	res := c.st.exec(ctx, request, o.Identity, nil)
	if len(res.GQL.Errors) > 0 {
		return nil, res.GQL.Errors[0]
	}
	data, _ := res.GQL.Data.(map[string]any)
	rows, _ := data[c.Name()].([]map[string]any)
	if len(rows) == 0 {
		return nil, client.ErrDocumentNotFoundOrNotAuthorized
	}
	row := rows[0]
	delete(row, "_docID")
	raw, err := json.Marshal(row)
	if err != nil {
		return nil, err
	}
	doc, err := client.NewDocWithID(ctx, docID, c.version)
	if err != nil {
		return nil, err
	}
	if err := doc.SetWithJSON(ctx, raw); err != nil {
		return nil, err
	}
	doc.Clean()
	return doc, nil
}

// DeleteDocumentsWithFilter deletes the documents filter matches.
func (c *Collection) DeleteDocumentsWithFilter(
	ctx context.Context,
	filter any,
	opts ...options.Enumerable[options.DeleteDocumentsWithFilterOptions],
) (*client.DeleteResult, error) {
	o := newOptions(opts...)
	if text, ok := filter.(string); ok {
		if err := json.Unmarshal([]byte(text), &filter); err != nil {
			return nil, fmt.Errorf("defra: delete filter: %w", err)
		}
	}
	if o.EnableSigning.HasValue() {
		return c.deleteSigned("", filter, o.Identity, o.EnableSigning)
	}
	name := c.Name()
	request := fmt.Sprintf(`mutation($filter: %sFilterArg) { delete_%s(filter: $filter) { _docID } }`, name, name)
	res := c.st.exec(ctx, request, o.Identity, map[string]any{"filter": filter})
	if len(res.GQL.Errors) > 0 {
		return nil, res.GQL.Errors[0]
	}
	ids := docIDs(res.GQL.Data, "delete_"+name)
	return &client.DeleteResult{Count: int64(len(ids)), DocIDs: ids}, nil
}

// purgeChunkSize is how many documents one purge transaction removes. A larger
// one holds its ownership scans open longer and keeps losing to concurrent
// writes.
const purgeChunkSize = 128

// PurgeByDocIDs removes docIDs from the node; nothing is replicated. Like Go
// DefraDB it commits a chunk at a time, so an error can leave earlier chunks
// purged and a retry skips them. Inside an explicit transaction it is all one
// commit. The Rust node always removes their history too, unless the
// collection is branchable, so pruneHistory has no effect.
func (c *Collection) PurgeByDocIDs(
	ctx context.Context,
	docIDs []client.DocID,
	pruneHistory bool,
	opts ...options.Enumerable[options.TruncateCollectionOptions],
) error {
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return err
	}
	if c.st.txn != 0 {
		return c.purgeChunk(id, docIDs)
	}
	for chunk := range slices.Chunk(docIDs, purgeChunkSize) {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := c.purgeChunk(id, chunk); err != nil {
			return err
		}
	}
	return nil
}

func (c *Collection) purgeChunk(id C.uintptr_t, docIDs []client.DocID) error {
	ids := make([]string, len(docIDs))
	for i, docID := range docIDs {
		ids[i] = docID.String()
	}
	var a cargs
	defer a.free()
	idsJSON, err := a.json(ids)
	if err != nil {
		return err
	}
	purge := C.DefraDocumentPurgeOptions{identity: id, collection_name: a.s(c.Name())}
	_, err = result(C.defra_document_purge(c.st.target(), idsJSON, purge), "purge_documents")
	return err
}

// Truncate removes every document of the collection from the node, or with
// a Filter only the documents it matches.
func (c *Collection) Truncate(ctx context.Context, opts ...options.Enumerable[options.TruncateCollectionOptions]) error {
	if err := c.st.outsideTxn("Truncate"); err != nil {
		return err
	}
	o := newOptions(opts...)
	id, err := c.st.identity(o.Identity)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	truncate := C.DefraCollectionTruncateOptions{identity: id, collection_name: a.s(c.Name())}
	if o.Filter != nil {
		filter := o.Filter
		if text, ok := filter.(string); ok {
			filter = json.RawMessage(text)
		}
		if truncate.filter_json, err = a.json(filter); err != nil {
			return err
		}
	}
	_, err = result(C.defra_collection_truncate(c.st.target(), truncate), "truncate")
	return err
}

// DeleteDocument deletes the document docID names, replicating the
// deletion. A DocID that names no document is false and
// client.ErrDocumentNotFoundOrNotAuthorized.
func (c *Collection) DeleteDocument(
	ctx context.Context,
	docID client.DocID,
	opts ...options.Enumerable[options.DeleteDocumentOptions],
) (bool, error) {
	o := newOptions(opts...)
	if o.EnableSigning.HasValue() {
		if _, err := c.deleteSigned(docID.String(), nil, o.Identity, o.EnableSigning); err != nil {
			return false, err
		}
		return true, nil
	}
	name := c.Name()
	request := fmt.Sprintf(`mutation { delete_%s(docID: %q) { _docID } }`, name, docID.String())
	res := c.st.exec(ctx, request, o.Identity, nil)
	if len(res.GQL.Errors) > 0 {
		return false, res.GQL.Errors[0]
	}
	if len(docIDs(res.GQL.Data, "delete_"+name)) == 0 {
		return false, client.ErrDocumentNotFoundOrNotAuthorized
	}
	return true, nil
}

// ExistsDocument is whether the document docID names exists and is not
// deleted.
func (c *Collection) ExistsDocument(
	ctx context.Context,
	docID client.DocID,
	opts ...options.Enumerable[options.ExistsDocumentOptions],
) (bool, error) {
	o := newOptions(opts...)
	name := c.Name()
	request := fmt.Sprintf(`query { %s(docID: %q) { _docID } }`, name, docID.String())
	res := c.st.exec(ctx, request, o.Identity, nil)
	if len(res.GQL.Errors) > 0 {
		return false, res.GQL.Errors[0]
	}
	return len(docIDs(res.GQL.Data, name)) > 0, nil
}

// UpdateDocumentsWithFilter applies updater, a JSON merge patch, to every
// document filter matches. A JSON Patch updater is not supported.
func (c *Collection) UpdateDocumentsWithFilter(
	ctx context.Context,
	filter any,
	updater string,
	opts ...options.Enumerable[options.UpdateDocumentsWithFilterOptions],
) (*client.UpdateResult, error) {
	o := newOptions(opts...)
	var input map[string]any
	if err := json.Unmarshal([]byte(updater), &input); err != nil {
		if strings.HasPrefix(strings.TrimSpace(updater), "[") {
			return nil, errNotSupported("UpdateDocumentsWithFilter with a JSON Patch updater")
		}
		return nil, fmt.Errorf("defra: update filter: %w", err)
	}
	if text, ok := filter.(string); ok {
		if err := json.Unmarshal([]byte(text), &filter); err != nil {
			return nil, fmt.Errorf("defra: update filter: %w", err)
		}
	}
	if o.EnableSigning.HasValue() {
		return c.updateWithFilterSigned(filter, updater, o.Identity, o.EnableSigning)
	}
	name := c.Name()
	request := fmt.Sprintf(
		`mutation($filter: %sFilterArg, $input: %sMutationInputArg) { update_%s(filter: $filter, input: $input) { _docID } }`,
		name, name, name,
	)
	res := c.st.exec(ctx, request, o.Identity, map[string]any{"filter": filter, "input": input})
	if len(res.GQL.Errors) > 0 {
		return nil, res.GQL.Errors[0]
	}
	ids := docIDs(res.GQL.Data, "update_"+name)
	return &client.UpdateResult{Count: int64(len(ids)), DocIDs: ids}, nil
}

// docIDs is the `_docID` of each row data[key] holds.
func docIDs(data any, key string) []string {
	m, _ := data.(map[string]any)
	rows, _ := m[key].([]map[string]any)
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if id, ok := row["_docID"].(string); ok {
			ids = append(ids, id)
		}
	}
	return ids
}

// updateSigned updates the document docID names through the library's
// document call, which takes a signing choice where GraphQL does not.
func (c *Collection) updateSigned(
	docID string,
	updater string,
	ident immutable.Option[identity.Identity],
	enable immutable.Option[bool],
) error {
	id, err := c.st.identity(ident)
	if err != nil {
		return err
	}
	var a cargs
	defer a.free()
	update := C.DefraDocumentUpdateOptions{
		identity:        id,
		collection_name: a.s(c.Name()),
		doc_id:          a.s(docID),
		signing:         signing(enable),
	}
	_, err = result(C.defra_document_update(c.st.target(), a.s(updater), update), "update_"+c.Name())
	return err
}

// updateWithFilterSigned is UpdateDocumentsWithFilter with a signing choice.
func (c *Collection) updateWithFilterSigned(
	filter any,
	updater string,
	ident immutable.Option[identity.Identity],
	enable immutable.Option[bool],
) (*client.UpdateResult, error) {
	id, err := c.st.identity(ident)
	if err != nil {
		return nil, err
	}
	var a cargs
	defer a.free()
	update := C.DefraDocumentUpdateOptions{
		identity:        id,
		collection_name: a.s(c.Name()),
		signing:         signing(enable),
	}
	if update.filter_json, err = a.json(filter); err != nil {
		return nil, err
	}
	return call[*client.UpdateResult](C.defra_document_update(c.st.target(), a.s(updater), update), "update_"+c.Name())
}

// deleteSigned deletes the document docID names, or else those filter
// matches, with a signing choice.
func (c *Collection) deleteSigned(
	docID string,
	filter any,
	ident immutable.Option[identity.Identity],
	enable immutable.Option[bool],
) (*client.DeleteResult, error) {
	id, err := c.st.identity(ident)
	if err != nil {
		return nil, err
	}
	var a cargs
	defer a.free()
	del := C.DefraDocumentDeleteOptions{
		identity:        id,
		collection_name: a.s(c.Name()),
		doc_id:          a.opt(docID),
		signing:         signing(enable),
	}
	if docID == "" {
		if del.filter_json, err = a.json(filter); err != nil {
			return nil, err
		}
	}
	raw, err := result(C.defra_document_delete(c.st.target(), del), "delete_"+c.Name())
	if err != nil || raw == "" {
		return &client.DeleteResult{}, err
	}
	return decode[*client.DeleteResult](raw, "delete_"+c.Name())
}
