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

// This file is the SDK's only direct caller of the DefraDB C API. It holds
// what the Python SDK's _ops.py and _native.py hold: string and byte-buffer
// conversion, result conversion, and one Go function per C call. The public
// API in the other files never sees a C type.
//
// Every call that takes options is exported by the library as
// defra_<name>_sized(..., opts, opts_size). This file calls the _sized form
// with a pointer to the options and its size, so a newer library reads only
// the fields this SDK knows, and a newer SDK's extra fields are refused
// rather than ignored.

/*
#cgo CFLAGS: -I${SRCDIR}
#cgo LDFLAGS: -L${SRCDIR}/lib -ldefradb
#cgo linux LDFLAGS: -Wl,-rpath,${SRCDIR}/lib -ldl
#cgo darwin LDFLAGS: -Wl,-rpath,${SRCDIR}/lib
#include <stdint.h>
#include <stdlib.h>
#include "bridge.h"
*/
import "C"

import (
	"encoding/json"
	"strings"
	"time"
	"unsafe"

	"github.com/sourcenetwork/defradb-go-sdk/defraerr"
)

// -----------------------------------------------------------------------------
// Buffers and strings one call owns
// -----------------------------------------------------------------------------

type secretBuffer struct {
	ptr  unsafe.Pointer
	size int
}

// cPool keeps alive every C buffer one call passes to DefraDB, and wipes the
// ones holding key material before freeing them. A call must keep its
// C.CString and C.CBytes results alive until the native function returns.
type cPool struct {
	pointers []unsafe.Pointer
	secrets  []secretBuffer
}

// str returns s as a C string the call owns; nil for the empty string.
// An embedded NUL is replaced with U+FFFD, as the native library does, since
// a C string cannot carry it.
func (p *cPool) str(s string) *C.char {
	if s == "" {
		return nil
	}
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "\uFFFD")
	}
	cs := C.CString(s)
	p.pointers = append(p.pointers, unsafe.Pointer(cs))
	return cs
}

// secretStr is str for key material: the buffer is wiped before it is freed.
func (p *cPool) secretStr(s string) *C.char {
	if s == "" {
		return nil
	}
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "\uFFFD")
	}
	cs := C.CString(s)
	ptr := unsafe.Pointer(cs)
	p.pointers = append(p.pointers, ptr)
	p.secrets = append(p.secrets, secretBuffer{ptr: ptr, size: len(s) + 1})
	return cs
}

// bytes copies b into a C buffer the call owns; nil and 0 for an empty
// slice.
func (p *cPool) bytes(b []byte) (*C.uchar, C.int) {
	if len(b) == 0 {
		return nil, 0
	}
	buf := C.CBytes(b)
	p.pointers = append(p.pointers, buf)
	return (*C.uchar)(buf), C.int(len(b))
}

// secretBytes is bytes for key material: the buffer is wiped before it is
// freed.
func (p *cPool) secretBytes(b []byte) (*C.uchar, C.int) {
	if len(b) == 0 {
		return nil, 0
	}
	buf := C.CBytes(b)
	p.pointers = append(p.pointers, buf)
	p.secrets = append(p.secrets, secretBuffer{ptr: buf, size: len(b)})
	return (*C.uchar)(buf), C.int(len(b))
}

func (p *cPool) free() {
	for _, secret := range p.secrets {
		memory := unsafe.Slice((*byte)(secret.ptr), secret.size)
		for i := range memory {
			memory[i] = 0
		}
	}
	for _, pointer := range p.pointers {
		C.free(pointer)
	}
	p.pointers = nil
	p.secrets = nil
}

func cBool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

func millis(d time.Duration) C.int64_t {
	return C.int64_t(durationMillis(d))
}

// syncTimeout converts a P2P sync timeout, refusing a negative one instead of
// treating it as "no limit".
func syncTimeout(d time.Duration) (C.int64_t, error) {
	if d < 0 {
		return 0, defraerr.New("timeout must not be negative: " + d.String())
	}
	return millis(d), nil
}

// -----------------------------------------------------------------------------
// Results
// -----------------------------------------------------------------------------

type callResult struct {
	status int
	value  string
	errMsg string
}

// takeResult copies a result's strings and frees it with the C API's own
// free function.
func takeResult(result C.DefraResult) callResult {
	converted := callResult{
		status: int(result.status),
		value:  C.GoString(result.value),
		errMsg: C.GoString(result.error),
	}
	C.defra_result_free(&result)
	return converted
}

// valueResult converts a call's result to the JSON value it answers with, or
// DefraDB's error.
func valueResult(result C.DefraResult) (string, error) {
	converted := takeResult(result)
	if converted.status != 0 {
		return "", defraerr.New(converted.errMsg)
	}
	return converted.value, nil
}

// statusResult converts a result that may also report a started
// subscription (status 2) without treating that as a failure.
func statusResult(result C.DefraResult) (int, string, string) {
	converted := takeResult(result)
	return converted.status, converted.value, converted.errMsg
}

func takeNodeResult(result C.DefraNewNodeResult) (uintptr, error) {
	status := int(result.status)
	handle := uintptr(result.node_ptr)
	errMsg := C.GoString(result.error)
	C.defra_new_node_result_free(&result)
	if status != 0 {
		return 0, defraerr.New(errMsg)
	}
	return handle, nil
}

func takeTxnResult(result C.DefraNewTxnResult) (uintptr, error) {
	status := int(result.status)
	handle := uintptr(result.txn_ptr)
	errMsg := C.GoString(result.error)
	C.defra_new_txn_result_free(&result)
	if status != 0 {
		return 0, defraerr.New(errMsg)
	}
	return handle, nil
}

func takeIdentityResult(result C.DefraNewIdentityResult) (uintptr, error) {
	status := int(result.status)
	handle := uintptr(result.identity_ptr)
	errMsg := C.GoString(result.error)
	C.defra_new_identity_result_free(&result)
	if status != 0 {
		return 0, defraerr.New(errMsg)
	}
	return handle, nil
}

// completeRemoteSign reports an asynchronous signature's result to DefraDB.
// It may be called from any goroutine.
func completeRemoteSign(completion uintptr, status int, signature []byte) {
	if len(signature) == 0 {
		C.defra_remote_sign_complete(C.uintptr_t(completion), C.int(status), nil, 0)
		return
	}
	buffer := C.CBytes(signature)
	defer C.free(buffer)
	C.defra_remote_sign_complete(
		C.uintptr_t(completion),
		C.int(status),
		(*C.uchar)(buffer),
		C.uintptr_t(len(signature)),
	)
}

// -----------------------------------------------------------------------------
// Options shared by several calls
// -----------------------------------------------------------------------------

func collectionSigning(options CollectionOptions) C.int {
	if options.EnableSigning == nil {
		return 0
	}
	if *options.EnableSigning {
		return 1
	}
	return -1
}

// -----------------------------------------------------------------------------
// Access control, actions and batch signing
// -----------------------------------------------------------------------------

func ACPDACPolicyAdd(target uintptr, identity uintptr, policy string) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraDacPolicyAddOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_acp_dac_policy_add_sized(
		C.uintptr_t(target), p.str(policy), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func ACPDACRelationshipAdd(target uintptr, identity uintptr, collection, docID, relation, actor string) (string, error) {
	return acpDACRelationship(
		func(target C.uintptr_t, collection, docID, relation, actor *C.char, options *C.DefraDacRelationshipOptions, size C.uint32_t) C.DefraResult {
			return C.defra_acp_dac_relationship_add_sized(target, collection, docID, relation, actor, options, size)
		},
		target, identity, collection, docID, relation, actor,
	)
}

func ACPDACRelationshipDelete(target uintptr, identity uintptr, collection, docID, relation, actor string) (string, error) {
	return acpDACRelationship(
		func(target C.uintptr_t, collection, docID, relation, actor *C.char, options *C.DefraDacRelationshipOptions, size C.uint32_t) C.DefraResult {
			return C.defra_acp_dac_relationship_delete_sized(target, collection, docID, relation, actor, options, size)
		},
		target, identity, collection, docID, relation, actor,
	)
}

func acpDACRelationship(
	call func(C.uintptr_t, *C.char, *C.char, *C.char, *C.char, *C.DefraDacRelationshipOptions, C.uint32_t) C.DefraResult,
	target uintptr, identity uintptr, collection, docID, relation, actor string,
) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraDacRelationshipOptions
	options.identity = C.uintptr_t(identity)
	collectionC := p.str(collection)
	docIDC := p.str(docID)
	relationC := p.str(relation)
	actorC := p.str(actor)
	return valueResult(call(
		C.uintptr_t(target), collectionC, docIDC, relationC, actorC, &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func acpNAC(target uintptr, identity uintptr, call func(C.uintptr_t, *C.DefraNacOptions, C.uint32_t) C.DefraResult) (string, error) {
	var options C.DefraNacOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(call(C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options))))
}

func ACPNACStatus(target uintptr, identity uintptr) (string, error) {
	return acpNAC(target, identity, func(target C.uintptr_t, options *C.DefraNacOptions, size C.uint32_t) C.DefraResult {
		return C.defra_acp_nac_status_sized(target, options, size)
	})
}

func ACPNACDisable(target uintptr, identity uintptr) (string, error) {
	return acpNAC(target, identity, func(target C.uintptr_t, options *C.DefraNacOptions, size C.uint32_t) C.DefraResult {
		return C.defra_acp_nac_disable_sized(target, options, size)
	})
}

func ACPNACReEnable(target uintptr, identity uintptr) (string, error) {
	return acpNAC(target, identity, func(target C.uintptr_t, options *C.DefraNacOptions, size C.uint32_t) C.DefraResult {
		return C.defra_acp_nac_re_enable_sized(target, options, size)
	})
}

func ACPNACPurge(target uintptr, identity uintptr) (string, error) {
	return acpNAC(target, identity, func(target C.uintptr_t, options *C.DefraNacOptions, size C.uint32_t) C.DefraResult {
		return C.defra_acp_nac_purge_sized(target, options, size)
	})
}

func ACPNACRelationshipAdd(target uintptr, identity uintptr, relation, actor string) (string, error) {
	return acpNACRelationship(
		func(target C.uintptr_t, relation, actor *C.char, options *C.DefraNacRelationshipOptions, size C.uint32_t) C.DefraResult {
			return C.defra_acp_nac_relationship_add_sized(target, relation, actor, options, size)
		},
		target, identity, relation, actor,
	)
}

func ACPNACRelationshipDelete(target uintptr, identity uintptr, relation, actor string) (string, error) {
	return acpNACRelationship(
		func(target C.uintptr_t, relation, actor *C.char, options *C.DefraNacRelationshipOptions, size C.uint32_t) C.DefraResult {
			return C.defra_acp_nac_relationship_delete_sized(target, relation, actor, options, size)
		},
		target, identity, relation, actor,
	)
}

func acpNACRelationship(
	call func(C.uintptr_t, *C.char, *C.char, *C.DefraNacRelationshipOptions, C.uint32_t) C.DefraResult,
	target uintptr, identity uintptr, relation, actor string,
) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraNacRelationshipOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(call(
		C.uintptr_t(target), p.str(relation), p.str(actor), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func ActionList(target uintptr, identity uintptr) (string, error) {
	var options C.DefraActionListOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_action_list_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func BatchStart(target uintptr, identity uintptr) (string, error) {
	var options C.DefraBatchOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_batch_start_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func BatchSign(target uintptr, identity uintptr) (string, error) {
	var options C.DefraBatchOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_batch_sign_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func BlockVerify(target uintptr, keyType, publicKey, cid string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraBlockVerifyOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_block_verify_sized(
		C.uintptr_t(target), p.str(cid), p.str(keyType), p.str(publicKey),
		&options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

// -----------------------------------------------------------------------------
// Backup and the store dump
// -----------------------------------------------------------------------------

func BackupExport(target uintptr, filepath, collections, format string, pretty bool) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraBackupExportOptions
	options.collections = p.str(collections)
	options.format = p.str(format)
	options.pretty = cBool(pretty)
	return valueResult(C.defra_backup_export_sized(
		C.uintptr_t(target), p.str(filepath), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func BackupImport(target uintptr, filepath string) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraBackupImportOptions
	return valueResult(C.defra_backup_import_sized(
		C.uintptr_t(target), p.str(filepath), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func PrintDump(target uintptr) (string, error) {
	var options C.DefraPrintDumpOptions
	return valueResult(C.defra_print_dump_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

// -----------------------------------------------------------------------------
// Collections
// -----------------------------------------------------------------------------

func CollectionAdd(target uintptr, sdl string, ifMissing bool, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraCollectionAddOptions
	options.identity = C.uintptr_t(identity)
	options.if_missing = cBool(ifMissing)
	return valueResult(C.defra_collection_add_sized(
		C.uintptr_t(target), p.str(sdl), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func CollectionDelete(target uintptr, names string, activeOnly bool, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraCollectionDeleteOptions
	options.identity = C.uintptr_t(identity)
	options.active_only = cBool(activeOnly)
	return valueResult(C.defra_collection_delete_sized(
		C.uintptr_t(target), p.str(names), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func CollectionDescribe(target uintptr, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraCollectionDescribeOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	return valueResult(C.defra_collection_describe_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func CollectionPatch(target uintptr, patch, lensConfig string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraCollectionPatchOptions
	options.identity = C.uintptr_t(identity)
	options.lens_config = p.str(lensConfig)
	return valueResult(C.defra_collection_patch_sized(
		C.uintptr_t(target), p.str(patch), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func CollectionSetActive(target uintptr, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraCollectionSetActiveOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_collection_set_active_sized(
		C.uintptr_t(target), p.str(selected.Version), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func CollectionTruncate(target uintptr, filter string, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraCollectionTruncateOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	options.filter_json = p.str(filter)
	return valueResult(C.defra_collection_truncate_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

// -----------------------------------------------------------------------------
// Documents
// -----------------------------------------------------------------------------

func fillDocumentAddOptions(p *cPool, options *C.DefraDocumentAddOptions, identity uintptr, encrypt bool, encryptedFields string, selected CollectionOptions) {
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	options.encrypt = cBool(encrypt)
	options.encrypted_fields = p.str(encryptedFields)
	options.signing = collectionSigning(selected)
}

func DocumentAdd(target uintptr, jsonDocument string, encrypt bool, encryptedFields string, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraDocumentAddOptions
	fillDocumentAddOptions(p, &options, identity, encrypt, encryptedFields, selected)
	return valueResult(C.defra_document_add_sized(
		C.uintptr_t(target), p.str(jsonDocument), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func DocumentSaveMany(target uintptr, jsonDocuments string, encrypt bool, encryptedFields string, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraDocumentAddOptions
	fillDocumentAddOptions(p, &options, identity, encrypt, encryptedFields, selected)
	return valueResult(C.defra_document_save_many_sized(
		C.uintptr_t(target), p.str(jsonDocuments), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func DocumentGet(target uintptr, docID string, showDeleted bool, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraDocumentGetOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	options.show_deleted = cBool(showDeleted)
	return valueResult(C.defra_document_get_sized(
		C.uintptr_t(target), p.str(docID), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func DocumentUpdate(target uintptr, docID, filter, updater string, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraDocumentUpdateOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	options.doc_id = p.str(docID)
	options.filter_json = p.str(filter)
	options.signing = collectionSigning(selected)
	return valueResult(C.defra_document_update_sized(
		C.uintptr_t(target), p.str(updater), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func DocumentDelete(target uintptr, docID, filter string, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraDocumentDeleteOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	options.doc_id = p.str(docID)
	options.filter_json = p.str(filter)
	options.signing = collectionSigning(selected)
	return valueResult(C.defra_document_delete_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func DocumentPurge(target uintptr, docIDs []string, selected CollectionOptions, identity uintptr) (string, error) {
	if docIDs == nil {
		docIDs = []string{}
	}
	encoded, err := json.Marshal(docIDs)
	if err != nil {
		return "", err
	}
	p := &cPool{}
	defer p.free()
	var options C.DefraDocumentPurgeOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	return valueResult(C.defra_document_purge_sized(
		C.uintptr_t(target), p.str(string(encoded)), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

// -----------------------------------------------------------------------------
// Indexes
// -----------------------------------------------------------------------------

func IndexNew(target uintptr, name, fields string, unique bool, vectorJSON string, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraIndexNewOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	options.name = p.str(name)
	options.unique = cBool(unique)
	options.vector_json = p.str(vectorJSON)
	return valueResult(C.defra_index_new_sized(
		C.uintptr_t(target), p.str(fields), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func IndexDelete(target uintptr, name string, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraIndexDeleteOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	return valueResult(C.defra_index_delete_sized(
		C.uintptr_t(target), p.str(name), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func IndexList(target uintptr, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraIndexListOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	return valueResult(C.defra_index_list_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func EncryptedIndexNew(target uintptr, collectionName, fieldName, indexType string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraEncryptedIndexNewOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(collectionName)
	options.index_type = p.str(indexType)
	return valueResult(C.defra_encrypted_index_new_sized(
		C.uintptr_t(target), p.str(fieldName), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func EncryptedIndexDelete(target uintptr, collectionName, fieldName string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraEncryptedIndexDeleteOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(collectionName)
	return valueResult(C.defra_encrypted_index_delete_sized(
		C.uintptr_t(target), p.str(fieldName), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func EncryptedIndexList(target uintptr, collectionName string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraEncryptedIndexListOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(collectionName)
	return valueResult(C.defra_encrypted_index_list_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

// -----------------------------------------------------------------------------
// Nodes, transactions and the library version
// -----------------------------------------------------------------------------

func NodeNew(selected NodeOptions) (uintptr, uintptr, uintptr, error) {
	for _, timeout := range []struct {
		name  string
		value time.Duration
	}{
		{"P2PBlockSyncTimeout", selected.P2PBlockSyncTimeout},
		{"HTTPReadTimeout", selected.HTTPReadTimeout},
		{"HTTPWriteTimeout", selected.HTTPWriteTimeout},
		{"HTTPIdleTimeout", selected.HTTPIdleTimeout},
	} {
		if timeout.value < 0 {
			return 0, 0, 0, defraerr.New(timeout.name + " must not be negative: " + timeout.value.String())
		}
	}
	p := &cPool{}
	defer p.free()
	var options C.DefraNodeInitOptions
	options.db_path = p.str(selected.DBPath)
	options.listening_addresses = p.str(selected.ListeningAddresses)
	options.replicator_retry_intervals = p.str(selected.ReplicatorRetryIntervals)
	options.peers = p.str(selected.Peers)
	options.identity_ptr = C.uintptr_t(selected.Identity)
	options.in_memory = cBool(selected.InMemory)
	options.disable_p2p = cBool(selected.DisableP2P)
	options.enable_node_acp = cBool(selected.EnableNodeACP)
	options.node_acp_owner = p.str(selected.NodeACPOwner)
	options.enable_development = cBool(selected.EnableDevelopment)
	options.max_transaction_retries = C.int(selected.MaxTransactionRetries)
	options.store_type = p.str(selected.StoreType)
	options.store_file_size = C.int64_t(selected.StoreFileSize)
	options.store_encryption_key, options.store_encryption_key_len = p.secretBytes(selected.StoreEncryptionKey)
	options.disable_signing = cBool(selected.DisableSigning)
	options.searchable_encryption_key, options.searchable_encryption_key_len = p.secretBytes(selected.SearchableEncryptionKey)
	options.p2p_block_sync_timeout_ms = millis(selected.P2PBlockSyncTimeout)
	options.lens_pool_size = C.int(selected.LensPoolSize)
	options.chunk_size = C.int(selected.ChunkSize)
	options.enable_pub_sub = cBool(selected.EnablePubSub)
	options.enable_relay = cBool(selected.EnableRelay)
	options.enable_clear_backoff_on_retry = cBool(selected.EnableClearBackoffOnRetry)
	options.p2p_private_key, options.p2p_private_key_len = p.secretBytes(selected.P2PPrivateKey)
	options.http_address = p.str(selected.HTTPAddress)
	options.http_allowed_origins = p.str(selected.HTTPAllowedOrigins)
	options.tls_cert_path = p.str(selected.TLSCertPath)
	options.tls_key_path = p.str(selected.TLSKeyPath)
	options.http_read_timeout_ms = millis(selected.HTTPReadTimeout)
	options.http_write_timeout_ms = millis(selected.HTTPWriteTimeout)
	options.http_idle_timeout_ms = millis(selected.HTTPIdleTimeout)
	options.document_acp_type = p.str(selected.DocumentACPType)
	options.document_acp_path = p.str(selected.DocumentACPPath)
	options.remote_dac_log_id = p.str(selected.RemoteDACLogID)
	options.remote_dac_grpc_address = p.str(selected.RemoteDACGRPCAddress)
	options.remote_dac_comet_rpc_address = p.str(selected.RemoteDACCometRPCAddress)
	options.node_acp_path = p.str(selected.NodeACPPath)
	options.vera_chain_id = p.str(selected.VeraChainID)
	options.vera_signer_key, options.vera_signer_key_len = p.secretBytes(selected.VeraSignerKey)
	options.pinc_hubs = p.str(selected.PincHubs)
	options.pinc_allowed_peers = p.str(selected.PincAllowedPeers)
	options.max_concurrent_dag_fetches = C.uintptr_t(selected.MaxConcurrentDAGFetches)
	options.max_concurrent_push_tasks = C.uintptr_t(selected.MaxConcurrentPushTasks)
	options.max_doc_sync_request_doc_ids = C.uintptr_t(selected.MaxDocSyncRequestDocIDs)
	options.rate_limit_burst = C.uint32_t(selected.RateLimitBurst)
	options.rate_limit_rate = C.double(selected.RateLimitRate)
	options.query_timeout_secs = C.int64_t(durationSeconds(selected.QueryTimeout))

	var filterHandle uintptr
	if selected.ReplicationFilter != nil {
		filterHandle = RegisterReplicationFilter(selected.ReplicationFilter)
		C.defra_go_set_replication_filter(&options, C.uintptr_t(filterHandle))
	}
	var keyringHandle uintptr
	if selected.PeerKeyring != nil {
		keyringHandle = RegisterPeerKeyring(selected.PeerKeyring)
		C.defra_go_set_peer_keyring(&options, C.uintptr_t(keyringHandle))
	}

	handle, err := takeNodeResult(C.defra_node_new_sized(
		&options, C.uint32_t(unsafe.Sizeof(options)),
	))
	if err != nil {
		ReleaseReplicationFilter(filterHandle)
		ReleasePeerKeyring(keyringHandle)
		return 0, 0, 0, err
	}
	return handle, filterHandle, keyringHandle, nil
}

func NodeClose(node uintptr) (string, error) {
	return valueResult(C.defra_node_close(C.uintptr_t(node)))
}

func NodeOptionsJSON(node uintptr) (string, error) {
	return valueResult(C.defra_node_options(C.uintptr_t(node)))
}

func NodeIdentity(node uintptr) (string, error) {
	return valueResult(C.defra_node_identity(C.uintptr_t(node)))
}

func NodeSetIdentity(node, identity uintptr) (string, error) {
	return valueResult(C.defra_node_set_identity(C.uintptr_t(node), C.uintptr_t(identity)))
}

func TransactionCreate(node uintptr, readOnly bool) (uintptr, error) {
	var options C.DefraTransactionOptions
	options.read_only = cBool(readOnly)
	return takeTxnResult(C.defra_transaction_create_sized(
		C.uintptr_t(node), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func TransactionCommit(txn uintptr) (string, error) {
	return valueResult(C.defra_transaction_commit(C.uintptr_t(txn)))
}

func TransactionDiscard(txn uintptr) {
	C.defra_transaction_discard(C.uintptr_t(txn))
}

func VersionGet(full, asJSON bool) (string, error) {
	var options C.DefraVersionOptions
	options.full = cBool(full)
	options.json = cBool(asJSON)
	return valueResult(C.defra_version_get_sized(
		&options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

// -----------------------------------------------------------------------------
// Identities
// -----------------------------------------------------------------------------

func IdentityNew(keyType string) (uintptr, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraIdentityNewOptions
	options.key_type = p.str(keyType)
	return takeIdentityResult(C.defra_identity_new_sized(
		&options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func IdentityFromPrivateKey(privateKeyHex string) (uintptr, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraIdentityNewOptions
	return takeIdentityResult(C.defra_identity_new_from_private_key_sized(
		p.secretStr(privateKeyHex), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func IdentityFromBearerToken(did, bearerToken string) (uintptr, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraIdentityBearerOptions
	return takeIdentityResult(C.defra_identity_new_from_bearer_token_sized(
		p.str(did), p.secretStr(bearerToken), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func IdentityRemote(did, keyType, publicKeyHex string, signerHandle uintptr) (uintptr, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraRemoteIdentityOptions
	options.key_type = p.str(keyType)
	options.public_key_hex = p.str(publicKeyHex)
	C.defra_go_set_remote_sign_async(&options, C.uintptr_t(signerHandle))
	return takeIdentityResult(C.defra_identity_new_remote_sized(
		p.str(did), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func IdentityDID(identity uintptr) (string, error) {
	return valueResult(C.defra_identity_did(C.uintptr_t(identity)))
}

func IdentityExportPrivateKey(identity uintptr) (string, error) {
	return valueResult(C.defra_identity_export_private_key(C.uintptr_t(identity)))
}

func IdentityFree(identity uintptr) {
	C.defra_identity_free(C.uintptr_t(identity))
}

// -----------------------------------------------------------------------------
// Lenses and views
// -----------------------------------------------------------------------------

func LensAdd(target uintptr, config string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraLensOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_lens_add_sized(
		C.uintptr_t(target), p.str(config), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func LensList(target uintptr, identity uintptr) (string, error) {
	var options C.DefraLensOptions
	options.identity = C.uintptr_t(identity)
	return valueResult(C.defra_lens_list_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func LensSet(target uintptr, src, dst, config string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraLensOptions
	options.identity = C.uintptr_t(identity)
	srcC := p.str(src)
	dstC := p.str(dst)
	return valueResult(C.defra_lens_set_sized(
		C.uintptr_t(target), srcC, dstC, p.str(config), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func ViewAdd(target uintptr, query, sdl, transformCID string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraViewAddOptions
	options.identity = C.uintptr_t(identity)
	options.transform_cid = p.str(transformCID)
	return valueResult(C.defra_view_add_sized(
		C.uintptr_t(target), p.str(query), p.str(sdl), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func ViewRefresh(target uintptr, selected CollectionOptions, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraViewRefreshOptions
	options.identity = C.uintptr_t(identity)
	options.collection_name = p.str(selected.Name)
	options.collection_version_id = p.str(selected.Version)
	options.collection_id = p.str(selected.CollectionID)
	options.collection_get_inactive = cBool(selected.GetInactive)
	return valueResult(C.defra_view_refresh_sized(
		C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

// -----------------------------------------------------------------------------
// Queries and subscriptions
// -----------------------------------------------------------------------------

func QueryExecute(target uintptr, query string, identity uintptr, operationName, variables string) (int, string, string) {
	p := &cPool{}
	defer p.free()
	var options C.DefraQueryOptions
	options.identity = C.uintptr_t(identity)
	options.operation_name = p.str(operationName)
	options.variables = p.str(variables)
	return statusResult(C.defra_query_execute_sized(
		C.uintptr_t(target), p.str(query), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func QueryExecuteAsync(target uintptr, query string, identity uintptr, operationName, variables string, complete func(value string, err error)) {
	p := &cPool{}
	defer p.free()
	var options C.DefraQueryOptions
	options.identity = C.uintptr_t(identity)
	options.operation_name = p.str(operationName)
	options.variables = p.str(variables)
	handle := registerQueryFuture(complete)
	C.defra_query_execute_async_sized(
		C.uintptr_t(target),
		p.str(query),
		C.defra_go_query_callback(),
		C.uintptr_t(handle),
		&options,
		C.uint32_t(unsafe.Sizeof(options)),
	)
}

func EventSubscribe(target uintptr, names string, identity uintptr) (int, string, string) {
	p := &cPool{}
	defer p.free()
	var options C.DefraEventSubscribeOptions
	options.identity = C.uintptr_t(identity)
	return statusResult(C.defra_event_subscribe_sized(
		C.uintptr_t(target), p.str(names), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func SubscriptionPoll(id string) (int, string, string) {
	p := &cPool{}
	defer p.free()
	return statusResult(C.defra_subscription_poll(p.str(id)))
}

func SubscriptionClose(id string) (string, error) {
	p := &cPool{}
	defer p.free()
	return valueResult(C.defra_subscription_close(p.str(id)))
}

// -----------------------------------------------------------------------------
// Peer-to-peer
// -----------------------------------------------------------------------------

func p2pCall(target uintptr, identity uintptr, call func(C.uintptr_t, *C.DefraP2POptions, C.uint32_t) C.DefraResult) (string, error) {
	var options C.DefraP2POptions
	options.identity = C.uintptr_t(identity)
	return valueResult(call(C.uintptr_t(target), &options, C.uint32_t(unsafe.Sizeof(options))))
}

func p2pNamesCall(
	target uintptr, names string, identity uintptr,
	call func(C.uintptr_t, *C.char, *C.DefraP2POptions, C.uint32_t) C.DefraResult,
) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraP2POptions
	options.identity = C.uintptr_t(identity)
	return valueResult(call(C.uintptr_t(target), p.str(names), &options, C.uint32_t(unsafe.Sizeof(options))))
}

func P2PConnect(target uintptr, addresses string, identity uintptr) (string, error) {
	return p2pNamesCall(target, addresses, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_connect_sized(target, names, options, size)
	})
}

func P2PDisconnect(target uintptr, addresses string, identity uintptr) (string, error) {
	return p2pNamesCall(target, addresses, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_disconnect_sized(target, names, options, size)
	})
}

func P2PInfo(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_info_sized(target, options, size)
	})
}

func P2PPeerList(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_peer_list_sized(target, options, size)
	})
}

func P2PCollectionAdd(target uintptr, collections string, identity uintptr) (string, error) {
	return p2pNamesCall(target, collections, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_collection_add_sized(target, names, options, size)
	})
}

func P2PCollectionDelete(target uintptr, collections string, identity uintptr) (string, error) {
	return p2pNamesCall(target, collections, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_collection_delete_sized(target, names, options, size)
	})
}

func P2PCollectionList(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_collection_list_sized(target, options, size)
	})
}

func P2PDocumentAdd(target uintptr, docIDs string, identity uintptr) (string, error) {
	return p2pNamesCall(target, docIDs, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_document_add_sized(target, names, options, size)
	})
}

func P2PDocumentDelete(target uintptr, docIDs string, identity uintptr) (string, error) {
	return p2pNamesCall(target, docIDs, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_document_delete_sized(target, names, options, size)
	})
}

func P2PDocumentList(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_document_list_sized(target, options, size)
	})
}

func P2PReplicatorRetry(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_replicator_retry_sized(target, options, size)
	})
}

func P2PReplicatorList(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_replicator_list_sized(target, options, size)
	})
}

func P2PReplicatorAdd(target uintptr, collections, addresses, filtersJSON string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraReplicatorAddOptions
	options.identity = C.uintptr_t(identity)
	options.filters_json = p.str(filtersJSON)
	return valueResult(C.defra_p2p_replicator_add_sized(
		C.uintptr_t(target), p.str(collections), p.str(addresses), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func P2PReplicatorDelete(target uintptr, collections, id string, identity uintptr) (string, error) {
	p := &cPool{}
	defer p.free()
	var options C.DefraReplicatorDeleteOptions
	options.identity = C.uintptr_t(identity)
	options.collections = p.str(collections)
	return valueResult(C.defra_p2p_replicator_delete_sized(
		C.uintptr_t(target), p.str(id), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func p2pSync(target uintptr, names string, timeout time.Duration, identity uintptr, call func(C.uintptr_t, *C.char, *C.DefraP2PSyncOptions, C.uint32_t) C.DefraResult) (string, error) {
	timeoutMS, err := syncTimeout(timeout)
	if err != nil {
		return "", err
	}
	p := &cPool{}
	defer p.free()
	var options C.DefraP2PSyncOptions
	options.identity = C.uintptr_t(identity)
	options.timeout_ms = timeoutMS
	return valueResult(call(C.uintptr_t(target), p.str(names), &options, C.uint32_t(unsafe.Sizeof(options))))
}

func P2PSyncBranchable(target uintptr, collectionID string, timeout time.Duration, identity uintptr) (string, error) {
	return p2pSync(target, collectionID, timeout, identity, func(target C.uintptr_t, name *C.char, options *C.DefraP2PSyncOptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_collection_sync_branchable_sized(target, name, options, size)
	})
}

func P2PSyncVersions(target uintptr, versionIDs string, timeout time.Duration, identity uintptr) (string, error) {
	return p2pSync(target, versionIDs, timeout, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2PSyncOptions, size C.uint32_t) C.DefraResult {
		return C.defra_p2p_collection_sync_versions_sized(target, names, options, size)
	})
}

func P2PDocumentSync(target uintptr, collection, docIDs string, timeout time.Duration, identity uintptr) (string, error) {
	timeoutMS, err := syncTimeout(timeout)
	if err != nil {
		return "", err
	}
	p := &cPool{}
	defer p.free()
	var options C.DefraP2PSyncOptions
	options.identity = C.uintptr_t(identity)
	options.timeout_ms = timeoutMS
	return valueResult(C.defra_p2p_document_sync_sized(
		C.uintptr_t(target), p.str(collection), p.str(docIDs), &options, C.uint32_t(unsafe.Sizeof(options)),
	))
}

func MobileShareableAddress(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_mobile_shareable_address_sized(target, options, size)
	})
}

func MobileSyncStatus(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_mobile_sync_status_sized(target, options, size)
	})
}

func MobileNotifyNetworkChange(target uintptr, identity uintptr) (string, error) {
	return p2pCall(target, identity, func(target C.uintptr_t, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_mobile_notify_network_change_sized(target, options, size)
	})
}

func MobilePeerDetails(target uintptr, peerID string, identity uintptr) (string, error) {
	return p2pNamesCall(target, peerID, identity, func(target C.uintptr_t, names *C.char, options *C.DefraP2POptions, size C.uint32_t) C.DefraResult {
		return C.defra_mobile_peer_details_sized(target, names, options, size)
	})
}

// -----------------------------------------------------------------------------
// Profiling
// -----------------------------------------------------------------------------

const profilingUnavailable = "profiling is not available: build DefraDB with its profiling feature"

func ProfilingStart(outputPath string) (string, error) {
	p := &cPool{}
	defer p.free()
	var result C.DefraResult
	if C.defra_go_profiling_start(p.str(outputPath), &result) == 0 {
		return "", defraerr.New(profilingUnavailable)
	}
	return valueResult(result)
}

func ProfilingStop() (string, error) {
	var result C.DefraResult
	if C.defra_go_profiling_stop(&result) == 0 {
		return "", defraerr.New(profilingUnavailable)
	}
	return valueResult(result)
}
