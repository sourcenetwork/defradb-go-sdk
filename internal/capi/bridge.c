// Copyright 2026 Democratized Data Foundation
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

// The C side of the Go callbacks. cgo exported the Go functions into
// _cgo_export.h; this file gives them the exact signatures defra.h declares,
// so their addresses can be stored in the options structs, and reduces a
// result to the scalar fields a Go export can take.

#include "_cgo_export.h"
#include "bridge.h"

#include <dlfcn.h>

// -----------------------------------------------------------------------------
// Asynchronous queries
// -----------------------------------------------------------------------------

static void defra_go_query_result(uintptr_t context, DefraResult result) {
    defraGoQueryResult(context, result.status, result.error, result.value);
    // The Go side copied the strings before returning; the result is ours.
    defra_result_free(&result);
}

DefraResultCallback defra_go_query_callback(void) {
    return defra_go_query_result;
}

// -----------------------------------------------------------------------------
// Replication filters
// -----------------------------------------------------------------------------

static int defra_go_replication_filter(
    uintptr_t context,
    const char *collection_id,
    const char *collection_name,
    const char *doc_id,
    const char *fields_json
) {
    return defraGoReplicationFilter(
        context,
        (char *)collection_id,
        (char *)collection_name,
        (char *)doc_id,
        (char *)fields_json
    );
}

void defra_go_set_replication_filter(DefraNodeInitOptions *opts, uintptr_t context) {
    opts->replication_filter = defra_go_replication_filter;
    opts->replication_filter_context = context;
}

// -----------------------------------------------------------------------------
// Peer keyrings
// -----------------------------------------------------------------------------

static int defra_go_keyring_get(
    uintptr_t context,
    const char *name,
    uint8_t *out_key,
    uintptr_t out_key_capacity,
    uintptr_t *out_key_len
) {
    return defraGoKeyringGet(context, (char *)name, out_key, out_key_capacity, out_key_len);
}

static int defra_go_keyring_set(
    uintptr_t context,
    const char *name,
    const uint8_t *key,
    uintptr_t key_len
) {
    return defraGoKeyringSet(context, (char *)name, (uint8_t *)key, key_len);
}

void defra_go_set_peer_keyring(DefraNodeInitOptions *opts, uintptr_t context) {
    opts->peer_keyring_get = defra_go_keyring_get;
    opts->peer_keyring_set = defra_go_keyring_set;
    opts->peer_keyring_context = context;
}

// -----------------------------------------------------------------------------
// Remote signers
// -----------------------------------------------------------------------------

static int defra_go_remote_sign_async(
    uintptr_t signer_handle,
    const char *did,
    const char *key_type,
    const uint8_t *payload_ptr,
    uintptr_t payload_len,
    uintptr_t completion
) {
    return defraGoRemoteSignAsync(
        signer_handle,
        (char *)did,
        (char *)key_type,
        (uint8_t *)payload_ptr,
        payload_len,
        completion
    );
}

void defra_go_set_remote_sign_async(DefraRemoteIdentityOptions *opts, uintptr_t signer_handle) {
    opts->signer_handle = signer_handle;
    // Only sign_async is set: the two callback fields are exclusive, and the
    // asynchronous form never holds a DefraDB thread while the signer runs.
    opts->sign_async = defra_go_remote_sign_async;
}

// -----------------------------------------------------------------------------
// Profiling, which may be absent from the library
// -----------------------------------------------------------------------------

int defra_go_profiling_start(const char *output_path, DefraResult *out) {
    typedef DefraResult (*start_fn)(const char *);
    start_fn start = (start_fn)dlsym(RTLD_DEFAULT, "defra_profiling_start");
    if (start == NULL) {
        return 0;
    }
    *out = start(output_path);
    return 1;
}

int defra_go_profiling_stop(DefraResult *out) {
    typedef DefraResult (*stop_fn)(void);
    stop_fn stop = (stop_fn)dlsym(RTLD_DEFAULT, "defra_profiling_stop");
    if (stop == NULL) {
        return 0;
    }
    *out = stop();
    return 1;
}
