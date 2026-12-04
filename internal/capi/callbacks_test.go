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

import (
	"errors"
	"testing"
	"time"
)

type testFilter func(collectionID, collectionName, docID, fieldsJSON string) bool

func (f testFilter) Keep(collectionID, collectionName, docID, fieldsJSON string) bool {
	return f(collectionID, collectionName, docID, fieldsJSON)
}

type testSigner func(did, keyType string, payload []byte) ([]byte, error)

func (f testSigner) Sign(did, keyType string, payload []byte) ([]byte, error) {
	return f(did, keyType, payload)
}

func TestReplicationFilterCallback(t *testing.T) {
	handle := RegisterReplicationFilter(testFilter(
		func(collectionID, collectionName, docID, fieldsJSON string) bool {
			return collectionID == "collection" &&
				collectionName == "Item" &&
				docID == "doc" &&
				fieldsJSON == `{"name":"keep"}`
		},
	))
	defer ReleaseReplicationFilter(handle)

	if !replicationFilter(handle, "collection", "Item", "doc", `{"name":"keep"}`) {
		t.Fatal("the filter refused a matching document")
	}
	if replicationFilter(handle, "collection", "Item", "other", `{"name":"keep"}`) {
		t.Fatal("the filter kept a non-matching document")
	}

	// A filter that panics refuses the document.
	panicking := RegisterReplicationFilter(testFilter(
		func(string, string, string, string) bool { panic("filter failure") },
	))
	defer ReleaseReplicationFilter(panicking)
	if replicationFilter(panicking, "collection", "Item", "doc", "{}") {
		t.Fatal("a panicking filter kept the document")
	}

	// A released handle refuses too.
	ReleaseReplicationFilter(handle)
	if replicationFilter(handle, "collection", "Item", "doc", "{}") {
		t.Fatal("a released filter kept the document")
	}
}

func TestQueryResultCallback(t *testing.T) {
	type result struct {
		value string
		err   error
	}
	completed := make(chan result, 1)
	handle := registerQueryFuture(func(value string, err error) {
		completed <- result{value: value, err: err}
	})
	completeQueryResult(handle, 0, `{"data":[]}`, "")
	first := <-completed
	if first.err != nil {
		t.Fatalf("first result error: %v", first.err)
	}
	if first.value != `{"data":[]}` {
		t.Fatalf("first result = %q", first.value)
	}

	secondCompleted := make(chan result, 1)
	secondHandle := registerQueryFuture(func(value string, err error) {
		secondCompleted <- result{value: value, err: err}
	})
	completeQueryResult(secondHandle, 1, "", "an error")
	second := <-secondCompleted
	if second.err == nil {
		t.Fatal("an error result completed without an error")
	}
	if second.err.Error() != "an error" {
		t.Fatalf("error = %q", second.err)
	}

	// A result for a handle no callback registered is ignored, not a panic.
	completeQueryResult(999999, 0, "ignored", "")
}

func TestRemoteSignCallback(t *testing.T) {
	// An unknown signer handle cannot start a signature.
	if status := startRemoteSign(999999, "did:key:test", "secp256r1", []byte("payload"), 12345); status == 0 {
		t.Fatal("an unknown signer handle started a signature")
	}

	signed := make(chan struct{})
	handle := RegisterRemoteSigner(testSigner(
		func(gotDID, gotKeyType string, gotPayload []byte) ([]byte, error) {
			defer close(signed)
			if gotDID != "did:key:test" || gotKeyType != "secp256r1" || string(gotPayload) != "payload" {
				t.Errorf("signer got (%q, %q, %q)", gotDID, gotKeyType, gotPayload)
			}
			return []byte("signature"), nil
		},
	))
	defer remoteSigners.Delete(handle)

	// The completion token is not one DefraDB is waiting for, so
	// defra_remote_sign_complete reports it as undeliverable; that is fine
	// here: this test only checks that the callback copied its arguments and
	// started the signer.
	if status := startRemoteSign(handle, "did:key:test", "secp256r1", []byte("payload"), 12345); status != 0 {
		t.Fatalf("remote sign callback answered %d, want 0", status)
	}
	select {
	case <-signed:
	case <-time.After(5 * time.Second):
		t.Fatal("the signer was never called")
	}

	// Func-shaped signers are deliberately not deduplicated: two closures can
	// share a code pointer.
	funcSigner := testSigner(func(string, string, []byte) ([]byte, error) { return []byte("x"), nil })
	first := RegisterRemoteSigner(funcSigner)
	second := RegisterRemoteSigner(funcSigner)
	if first == second {
		t.Fatal("func-shaped signers were deduplicated")
	}
	remoteSigners.Delete(first)
	remoteSigners.Delete(second)
}

func TestDurationMillis(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want int64
	}{
		{0, 0},
		{-time.Second, 0},
		{500 * time.Microsecond, 1},
		{time.Millisecond, 1},
		{1500 * time.Microsecond, 1},
		{1500 * time.Millisecond, 1500},
		{90 * time.Minute, 5_400_000},
	}
	for _, c := range cases {
		if got := durationMillis(c.in); got != c.want {
			t.Errorf("durationMillis(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}

type unitKeyring struct {
	keys    map[string][]byte
	failGet bool
	failSet bool
}

func (k *unitKeyring) Get(name string) ([]byte, bool, error) {
	if k.failGet {
		return nil, false, errors.New("keyring unavailable")
	}
	key, ok := k.keys[name]
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), key...), true, nil
}

func (k *unitKeyring) Set(name string, key []byte) error {
	if k.failSet {
		return errors.New("keyring unavailable")
	}
	if k.keys == nil {
		k.keys = map[string][]byte{}
	}
	k.keys[name] = append([]byte(nil), key...)
	return nil
}

func TestPeerKeyringCallbacks(t *testing.T) {
	keyring := &unitKeyring{keys: map[string][]byte{}}
	handle := RegisterPeerKeyring(keyring)
	defer ReleasePeerKeyring(handle)

	if _, found, err := keyringGet(handle, "peer-key"); err != nil || found {
		t.Fatalf("keyringGet on an empty keyring = (found %v, err %v)", found, err)
	}
	if err := keyringSet(handle, "peer-key", []byte("secret")); err != nil {
		t.Fatalf("keyringSet: %v", err)
	}
	key, found, err := keyringGet(handle, "peer-key")
	if err != nil || !found || string(key) != "secret" {
		t.Fatalf("keyringGet = (%q, %v, %v)", key, found, err)
	}

	// A released handle reports a failure, so a node that outlives its
	// keyring does not fall back to an empty key.
	ReleasePeerKeyring(handle)
	if _, _, err := keyringGet(handle, "peer-key"); err == nil {
		t.Fatal("keyringGet on a released handle succeeded")
	}
	if err := keyringSet(handle, "peer-key", []byte("x")); err == nil {
		t.Fatal("keyringSet on a released handle succeeded")
	}
}

func TestDurationSeconds(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want int64
	}{
		{0, 0},
		{-time.Second, -1},
		{500 * time.Millisecond, 1},
		{time.Second, 1},
		{1500 * time.Millisecond, 2},
		{5 * time.Second, 5},
	}
	for _, c := range cases {
		if got := durationSeconds(c.in); got != c.want {
			t.Errorf("durationSeconds(%v) = %d, want %d", c.in, got, c.want)
		}
	}
}
