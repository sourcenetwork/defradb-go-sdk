// Copyright 2026 Democratized Data Foundation
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

#ifndef DEFRA_GO_BRIDGE_H
#define DEFRA_GO_BRIDGE_H

#include "defra.h"

// Installs the Go trampolines into the options DefraDB reads. Defined in
// bridge.c, which can see the Go exports declared in cgo's _cgo_export.h.
void defra_go_set_replication_filter(DefraNodeInitOptions *opts, uintptr_t context);
void defra_go_set_peer_keyring(DefraNodeInitOptions *opts, uintptr_t context);
void defra_go_set_remote_sign_async(DefraRemoteIdentityOptions *opts, uintptr_t signer_handle);

// The result callback an asynchronous query receives.
DefraResultCallback defra_go_query_callback(void);

// The profiling calls exist only in a library built with DefraDB's
// `profiling` feature. They are resolved at run time, so the SDK links
// against either library; the functions return 0 when the library does not
// export them.
int defra_go_profiling_start(const char *output_path, DefraResult *out);
int defra_go_profiling_stop(DefraResult *out);

#endif
