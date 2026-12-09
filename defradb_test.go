// Copyright 2026 Democratized Data Foundation
//
// Use of this software is governed by the Business Source License
// included in the file licenses/BSL.txt.
//
// As of the Change Date specified in that file, in accordance with
// the Business Source License, use of this software will be governed
// by the Apache License, Version 2.0, included in the file
// licenses/APL.txt.

package defradb_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sourcenetwork/defradb-go-sdk"
)

func newTestNode(t *testing.T) *defradb.Node {
	t.Helper()
	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	return newTestNodeWithOptions(t, options)
}

func newTestNodeWithOptions(t *testing.T, options defradb.NodeInitOptions) *defradb.Node {
	t.Helper()
	node, err := defradb.NewNode(&options)
	if err != nil {
		t.Fatalf("NewNode: %v", err)
	}
	t.Cleanup(func() {
		if err := node.Close(); err != nil {
			t.Errorf("Node.Close: %v", err)
		}
	})
	return node
}

// value runs a call and fails the test when it reports an error.
func value(t *testing.T, name string, call func() (string, error)) string {
	t.Helper()
	result, err := call()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return result
}

// run runs a call and fails the test when it reports an error.
func run(t *testing.T, name string, call func() (string, error)) {
	t.Helper()
	if _, err := call(); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}

func users() defradb.CollectionOptions {
	return defradb.CollectionOptions{Name: "User"}
}

func named(name string) defradb.CollectionOptions {
	return defradb.CollectionOptions{Name: name}
}

var docIDPattern = regexp.MustCompile(`(bae-[0-9a-f-]+)`)

func docIDOf(t *testing.T, added string) string {
	t.Helper()
	match := docIDPattern.FindStringSubmatch(added)
	if match == nil {
		t.Fatalf("no DocID in %q", added)
	}
	return match[1]
}

func contains(value string, parts ...string) bool {
	for _, part := range parts {
		if !strings.Contains(value, part) {
			return false
		}
	}
	return true
}

func TestNodeSmoke(t *testing.T) {
	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	node, err := defradb.NewNode(&options)
	if err != nil {
		t.Fatalf("NewNode: %v", err)
	}
	if err := node.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Close is idempotent.
	if err := node.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

// TestNodeACPOwnerOwnsNodeAccessControl starts a node whose node access control
// is owned by a DID it holds no key for. The owner is an identity minted on
// another node, which is the point: an administrator's DID owns a node that
// cannot sign for it.
func TestNodeACPOwnerOwnsNodeAccessControl(t *testing.T) {
	// The identity registry is process-wide, so the owner identity outlives the
	// node it was minted on.
	ownerNode := newTestNode(t)
	owner, err := ownerNode.IdentityNew("secp256k1")
	if err != nil {
		t.Fatalf("IdentityNew owner: %v", err)
	}
	defer owner.Free()
	stranger, err := ownerNode.IdentityNew("secp256k1")
	if err != nil {
		t.Fatalf("IdentityNew stranger: %v", err)
	}
	defer stranger.Free()

	ownerDID := value(t, "IdentityDID", func() (string, error) {
		return ownerNode.IdentityDID(owner)
	})

	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	// The owner alone enables node access control; EnableNodeACP stays off.
	options.NodeACPOwner = ownerDID
	node := newTestNodeWithOptions(t, options)

	status := value(t, "ACPGetNACStatus", func() (string, error) {
		return node.ACPGetNACStatus(owner)
	})
	if !strings.Contains(status, `"status":"enabled"`) {
		t.Fatalf("node access control is not enabled for the owner: %s", status)
	}
	if _, err := node.ACPGetNACStatus(stranger); err == nil {
		t.Fatal("a stranger read node access control status")
	}

	nodeOptions := value(t, "GetNodeOptions", node.GetNodeOptions)
	if !strings.Contains(nodeOptions, `"IsEnabled":true`) {
		t.Fatalf("node access control is not reported enabled: %s", nodeOptions)
	}
}

// TestIdentityBeforeNode covers the identity-first order a node started with a
// persisted identity needs: the identity exists before the node does.
func TestIdentityBeforeNode(t *testing.T) {
	for _, keyType := range []string{"", "secp256k1", "secp256r1", "ed25519"} {
		identity, err := defradb.NewIdentity(keyType)
		if err != nil {
			t.Fatalf("NewIdentity(%q): %v", keyType, err)
		}
		if identity.Pointer() == 0 {
			t.Fatalf("NewIdentity(%q) returned no handle", keyType)
		}
		identity.Free()
	}

	// The C API imports secp256k1 keys from their hexadecimal form; that is the
	// key type a node's own signing identity is restored from.
	identity, err := defradb.NewIdentity("secp256k1")
	if err != nil {
		t.Fatalf("NewIdentity: %v", err)
	}
	wantDID := value(t, "DID", identity.DID)
	privateKey := value(t, "ExportPrivateKey", identity.ExportPrivateKey)
	identity.Free()

	restored, err := defradb.IdentityFromPrivateKey(privateKey)
	if err != nil {
		t.Fatalf("IdentityFromPrivateKey: %v", err)
	}
	defer restored.Free()
	if got := value(t, "DID", restored.DID); got != wantDID {
		t.Fatalf("restored identity is %s, want %s", got, wantDID)
	}
}

// TestNodeStartsWithAPersistedIdentity starts a node with an identity created
// before it, which is how a node keeps one DID across restarts.
func TestNodeStartsWithAPersistedIdentity(t *testing.T) {
	identity, err := defradb.NewIdentity("secp256k1")
	if err != nil {
		t.Fatalf("NewIdentity: %v", err)
	}
	defer identity.Free()

	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	options.Identity = identity
	node := newTestNodeWithOptions(t, options)

	var nodeIdentity struct {
		DID string
	}
	if err := json.Unmarshal([]byte(value(t, "GetNodeIdentity", node.GetNodeIdentity)), &nodeIdentity); err != nil {
		t.Fatalf("GetNodeIdentity: %v", err)
	}
	if want := value(t, "DID", identity.DID); nodeIdentity.DID != want {
		t.Fatalf("the node's identity is %s, want %s", nodeIdentity.DID, want)
	}
	nodeOptions := value(t, "GetNodeOptions", node.GetNodeOptions)
	if !strings.Contains(nodeOptions, `"Identity":"<redacted>"`) {
		t.Fatalf("the node does not report the identity it was given: %s", nodeOptions)
	}
}

func TestDocumentsAndQueries(t *testing.T) {
	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	// Backup export and import, and the store dump, are available only in
	// development mode.
	options.EnableDevelopment = true
	node := newTestNodeWithOptions(t, options)

	version := value(t, "GetVersion", func() (string, error) { return node.GetVersion(false, false) })
	if version == "" {
		t.Fatal("GetVersion answered nothing")
	}
	run(t, "GetVersion full JSON", func() (string, error) { return node.GetVersion(true, true) })
	nodeOptions := value(t, "GetNodeOptions", node.GetNodeOptions)
	if !strings.Contains(nodeOptions, `"EnableDevelopment":true`) {
		t.Fatalf("development mode is not enabled: %s", nodeOptions)
	}
	run(t, "GetNodeIdentity", node.GetNodeIdentity)
	run(t, "AddCollection", func() (string, error) {
		return node.AddCollection("type User { name: String age: Int }", nil)
	})

	described := value(t, "DescribeCollection", func() (string, error) {
		return node.DescribeCollection(users(), nil)
	})
	if !strings.Contains(described, "User") {
		t.Fatalf("DescribeCollection does not name User: %s", described)
	}
	collection, err := node.GetCollectionByName("User", nil)
	if err != nil {
		t.Fatalf("GetCollectionByName: %v", err)
	}
	if collection.Name() != "User" || collection.CollectionID() == "" || collection.VersionID() == "" {
		t.Fatalf("incomplete collection: %#v", collection)
	}

	added := value(t, "AddDocument", func() (string, error) {
		return node.AddDocument(`{"name":"Alice","age":30}`, false, "", users(), nil)
	})
	alice := docIDOf(t, added)
	if !strings.HasPrefix(alice, "bae-") {
		t.Fatalf("AddDocument did not answer a DocID: %s", added)
	}

	got := value(t, "GetDocument", func() (string, error) {
		return node.GetDocument(alice, false, users(), nil)
	})
	if !contains(got, "Alice") {
		t.Fatalf("GetDocument does not return Alice: %s", got)
	}
	run(t, "UpdateDocument", func() (string, error) {
		return node.UpdateDocument(alice, "", `{"age":31}`, users(), nil)
	})
	updated := value(t, "GetDocument after update", func() (string, error) {
		return node.GetDocument(alice, false, users(), nil)
	})
	if !contains(updated, "31") {
		t.Fatalf("UpdateDocument did not change age: %s", updated)
	}

	// A collection handle routes the same calls through its store.
	bob := docIDOf(t, value(t, "collection AddDocument", func() (string, error) {
		return collection.AddDocument(`{"name":"Bob","age":5}`, false, "", nil)
	}))
	run(t, "collection GetDocument", func() (string, error) { return collection.GetDocument(bob, false, nil) })
	run(t, "collection UpdateDocument", func() (string, error) {
		return collection.UpdateDocument(bob, "", `{"age":6}`, nil)
	})
	run(t, "collection DeleteDocument", func() (string, error) { return collection.DeleteDocument(bob, "", nil) })

	// Save many and purge.
	run(t, "SaveDocuments", func() (string, error) {
		return node.SaveDocuments(`[{"name":"S1"},{"name":"S2"}]`, false, "", users(), nil)
	})
	saved := value(t, "query saved", func() (string, error) {
		return node.ExecuteQuery("{ User { name } }", "", "", nil)
	})
	if !contains(saved, "S1", "S2") {
		t.Fatalf("SaveDocuments did not add both: %s", saved)
	}
	toPurge := docIDOf(t, value(t, "AddDocument to purge", func() (string, error) {
		return node.AddDocument(`{"name":"Purged"}`, false, "", users(), nil)
	}))
	purged := value(t, "PurgeDocuments", func() (string, error) {
		return node.PurgeDocuments([]string{toPurge}, users(), nil)
	})
	if !strings.Contains(strings.ReplaceAll(purged, " ", ""), `"Count":1`) {
		t.Fatalf("PurgeDocuments did not count one: %s", purged)
	}
	afterPurge := value(t, "query after purge", func() (string, error) {
		return node.ExecuteQuery("{ User { name } }", "", "", nil)
	})
	if strings.Contains(afterPurge, "Purged") {
		t.Fatalf("the purged document is still there: %s", afterPurge)
	}

	// Queries: variables and operation name.
	filtered := value(t, "ExecuteQuery with variables", func() (string, error) {
		return node.ExecuteQuery(
			`query Q($n: String) { User(filter: {name: {_eq: $n}}) { name } }`,
			"Q", `{"n":"Alice"}`, nil,
		)
	})
	if !contains(filtered, "Alice") || strings.Contains(filtered, "S1") {
		t.Fatalf("variables did not reach the query: %s", filtered)
	}
	picked := value(t, "ExecuteQuery picks the operation", func() (string, error) {
		return node.ExecuteQuery(
			`query A { User(filter: {name: {_eq: "Alice"}}) { name } } `+
				`query S { User(filter: {name: {_eq: "S1"}}) { name } }`, "S", "", nil,
		)
	})
	if !contains(picked, "S1") || strings.Contains(picked, "Alice") {
		t.Fatalf("operation name did not pick the operation: %s", picked)
	}

	// Asynchronous queries.
	answer, err := node.ExecuteQueryAsync("{ User { name } }", "", "", nil).Await()
	if err != nil {
		t.Fatalf("ExecuteQueryAsync: %v", err)
	}
	if !contains(answer, "Alice") {
		t.Fatalf("ExecuteQueryAsync answer: %s", answer)
	}
	bad, err := node.ExecuteQueryAsync("{ User { name } }", "", "not json", nil).Await()
	if err == nil {
		t.Fatalf("malformed variables were accepted: %s", bad)
	}

	// Indexes.
	run(t, "NewIndex", func() (string, error) {
		return node.NewIndex("by_name", "name", false, users(), nil)
	})
	indexes := value(t, "ListIndexes", func() (string, error) { return node.ListIndexes(users(), nil) })
	if !contains(indexes, "by_name") {
		t.Fatalf("ListIndexes does not name by_name: %s", indexes)
	}
	run(t, "DeleteIndex", func() (string, error) { return node.DeleteIndex("by_name", users(), nil) })
	run(t, "collection NewIndex", func() (string, error) {
		return collection.NewIndex("by_age", "age", false, nil)
	})
	run(t, "collection ListIndexes", func() (string, error) { return collection.ListIndexes(nil) })
	run(t, "collection DeleteIndex", func() (string, error) {
		return collection.DeleteIndex("by_age", nil)
	})

	// Transactions.
	transaction, err := node.TransactionCreate(false)
	if err != nil {
		t.Fatalf("TransactionCreate: %v", err)
	}
	run(t, "txn AddDocument", func() (string, error) {
		return transaction.AddDocument(`{"name":"Dave"}`, false, "", users(), nil)
	})
	inside := value(t, "txn ExecuteQuery", func() (string, error) {
		return transaction.ExecuteQuery("{ User { name } }", "", "", nil)
	})
	outside := value(t, "ExecuteQuery beside txn", func() (string, error) {
		return node.ExecuteQuery("{ User { name } }", "", "", nil)
	})
	if !contains(inside, "Dave") {
		t.Fatalf("transaction does not see its write: %s", inside)
	}
	if strings.Contains(outside, "Dave") {
		t.Fatalf("node sees the uncommitted write: %s", outside)
	}
	txnCollection, err := transaction.GetCollectionByName("User", nil)
	if err != nil {
		t.Fatalf("txn GetCollectionByName: %v", err)
	}
	run(t, "txn collection AddDocument", func() (string, error) {
		return txnCollection.AddDocument(`{"name":"Erin"}`, false, "", nil)
	})
	run(t, "txn Commit", transaction.Commit)
	committed := value(t, "query after commit", func() (string, error) {
		return node.ExecuteQuery("{ User { name } }", "", "", nil)
	})
	if !contains(committed, "Dave", "Erin", "Alice") {
		t.Fatalf("commit did not make the writes visible: %s", committed)
	}

	readOnly, err := node.TransactionCreate(true)
	if err != nil {
		t.Fatalf("read-only TransactionCreate: %v", err)
	}
	run(t, "read-only txn ExecuteQuery", func() (string, error) {
		return readOnly.ExecuteQuery("{ User { name } }", "", "", nil)
	})
	readOnly.Discard()

	discarded, err := node.TransactionCreate(false)
	if err != nil {
		t.Fatalf("TransactionCreate for discard: %v", err)
	}
	run(t, "txn to discard AddDocument", func() (string, error) {
		return discarded.AddDocument(`{"name":"Frank"}`, false, "", users(), nil)
	})
	discarded.Discard()
	afterDiscard := value(t, "query after discard", func() (string, error) {
		return node.ExecuteQuery("{ User { name } }", "", "", nil)
	})
	if strings.Contains(afterDiscard, "Frank") {
		t.Fatalf("a discarded transaction changed the node: %s", afterDiscard)
	}

	// Subscriptions.
	events := make(chan string, 8)
	subscription, err := node.Subscribe("subscription { User { name } }", func(event string) {
		events <- event
	})
	if err != nil {
		t.Fatalf("Subscribe: %v", err)
	}
	run(t, "mutation for the subscription", func() (string, error) {
		return node.ExecuteQuery(`mutation { add_User(input: {name: "Carol"}) { _docID } }`, "", "", nil)
	})
	select {
	case event := <-events:
		if !contains(event, "Carol") {
			t.Fatalf("subscription event: %s", event)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no subscription event within 10s")
	}
	if err := node.Unsubscribe(subscription); err != nil {
		t.Fatalf("Unsubscribe: %v", err)
	}
	if _, err := node.Subscribe("{ User { name } }", func(string) {}); err == nil {
		t.Fatal("Subscribe accepted an ordinary query")
	}

	// Node events.
	event := make(chan string, 8)
	eventsID, err := node.SubscribeEvents("update", func(value string) { event <- value }, nil)
	if err != nil {
		t.Fatalf("SubscribeEvents: %v", err)
	}
	run(t, "write for SubscribeEvents", func() (string, error) {
		return node.AddDocument(`{"name":"Evented"}`, false, "", users(), nil)
	})
	select {
	case received := <-event:
		if received == "" {
			t.Fatal("empty event")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no node event within 10s")
	}
	if err := node.Unsubscribe(eventsID); err != nil {
		t.Fatalf("unsubscribe events: %v", err)
	}

	// Backup and restore.
	directory := t.TempDir()
	backup := filepath.Join(directory, "backup.json")
	run(t, "BasicExport", func() (string, error) {
		err := node.BasicExport(backup, nil, "", false)
		return "", err
	})
	if info, err := os.Stat(backup); err != nil || info.Size() == 0 {
		t.Fatalf("BasicExport did not write a file: %v", err)
	}
	run(t, "BasicExport some collections", func() (string, error) {
		err := node.BasicExport(backup, []string{"User"}, "json", true)
		return "", err
	})

	run(t, "AddCollection Imported", func() (string, error) {
		return node.AddCollection("type Imported { name: String }", nil)
	})
	importFile := filepath.Join(directory, "import.json")
	if err := os.WriteFile(importFile, []byte(`{"Imported": [{"name": "Zed"}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	run(t, "BasicImport", func() (string, error) { return "", node.BasicImport(importFile) })
	imported := value(t, "query imported", func() (string, error) {
		return node.ExecuteQuery("{ Imported { name } }", "", "", nil)
	})
	if !contains(imported, "Zed") {
		t.Fatalf("BasicImport did not land the document: %s", imported)
	}

	// Lenses, views and the dump.
	run(t, "ListLenses", func() (string, error) { return node.ListLenses(nil) })
	run(t, "AddView", func() (string, error) {
		return node.AddView("User { name }", "type UserView { name: String }", "", nil)
	})
	if _, err := node.RefreshView(named("UserView"), nil); err == nil {
		t.Log("RefreshView succeeded")
	}
	if err := node.PrintDump(); err != nil {
		t.Logf("PrintDump: %v", err)
	}

	// Truncate and delete collections.
	run(t, "AddCollection Gone", func() (string, error) {
		return node.AddCollection("type Gone { x: Int }", nil)
	})
	run(t, "TruncateCollection", func() (string, error) {
		return node.TruncateCollection(named("Gone"), nil)
	})
	if err := node.DeleteCollection([]string{"Gone"}, false, nil); err != nil {
		t.Fatalf("DeleteCollection: %v", err)
	}
}

func TestIdentities(t *testing.T) {
	node := newTestNode(t)

	owner, err := node.IdentityNew("secp256k1")
	if err != nil {
		t.Fatalf("IdentityNew secp256k1: %v", err)
	}
	defer owner.Free()
	ed25519Identity, err := node.IdentityNew("ed25519")
	if err != nil {
		t.Fatalf("IdentityNew ed25519: %v", err)
	}
	defer ed25519Identity.Free()

	did := value(t, "IdentityDID", func() (string, error) { return node.IdentityDID(owner) })
	if !strings.HasPrefix(did, "did:key:") {
		t.Fatalf("IdentityDID is not a did:key: %s", did)
	}
	privateKey := value(t, "ExportIdentityPrivateKey", func() (string, error) {
		return node.ExportIdentityPrivateKey(owner)
	})
	imported, err := node.IdentityFromPrivateKey(privateKey)
	if err != nil {
		t.Fatalf("IdentityFromPrivateKey: %v", err)
	}
	imported.Free()
	if _, err := node.IdentityFromPrivateKey("not hex"); err == nil {
		t.Fatal("IdentityFromPrivateKey accepted malformed hex")
	}

	run(t, "SetNodeIdentity", func() (string, error) { return node.SetNodeIdentity(owner) })
	identity := value(t, "GetNodeIdentity after set", node.GetNodeIdentity)
	if !contains(identity, did) {
		t.Fatalf("the node did not take the identity: %s", identity)
	}
	run(t, "SetNodeIdentity nil", func() (string, error) { return node.SetNodeIdentity(nil) })
	run(t, "ListActions", func() (string, error) { return node.ListActions(owner) })
}

type p256Signer struct {
	t          *testing.T
	key        *ecdsa.PrivateKey
	did        string
	signatures int
}

func (s *p256Signer) Sign(signerDID, keyType string, payload []byte) ([]byte, error) {
	if signerDID != s.did {
		s.t.Errorf("signer DID = %q, want %q", signerDID, s.did)
	}
	if keyType != "secp256r1" {
		s.t.Errorf("key type = %q, want secp256r1", keyType)
	}
	digest := sha256.Sum256(payload)
	signature, err := ecdsa.SignASN1(rand.Reader, s.key, digest[:])
	if err != nil {
		return nil, err
	}
	s.signatures++
	return signature, nil
}

func TestRemoteSigner(t *testing.T) {
	// defradb.rs refuses ES256 block signing unless this is set, because Go
	// peers cannot verify those signatures. The test is about the signer
	// callback, not about interoperability with Go peers.
	t.Setenv("DEFRA_ALLOW_NON_GO_VERIFIABLE_SIGNING", "1")
	node := newTestNode(t)
	key, publicHex, did := p256Identity(t)
	signer := &p256Signer{t: t, key: key, did: did}

	remote, err := node.IdentityRemote(did, "secp256r1", publicHex, signer)
	if err != nil {
		t.Fatalf("IdentityRemote: %v", err)
	}
	defer remote.Free()
	// A pointer-shaped signer reuses its handle, so the same DID can be
	// registered again while the identity is live.
	if _, err := node.IdentityRemote(did, "secp256r1", publicHex, signer); err != nil {
		t.Fatalf("IdentityRemote again with the same signer: %v", err)
	}
	if _, err := node.IdentityRemote(did, "secp256r1", publicHex, nil); err == nil {
		t.Fatal("IdentityRemote accepted a nil signer")
	}

	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	options.Identity = remote
	signingNode, err := defradb.NewNode(&options)
	if err != nil {
		t.Fatalf("NewNode with a remote identity: %v", err)
	}
	defer signingNode.Close()
	run(t, "remote node AddCollection", func() (string, error) {
		return signingNode.AddCollection("type Note { text: String }", nil)
	})
	run(t, "remote node AddDocument", func() (string, error) {
		return signingNode.AddDocument(`{"text":"signed"}`, false, "", named("Note"), nil)
	})
	if signer.signatures == 0 {
		t.Fatal("the remote signer was never asked to sign")
	}
}

// p256Identity returns a P-256 key, its compressed public key in hex (the
// form the FFI accepts) and the did:key DefraDB derives from it.
func p256Identity(t *testing.T) (*ecdsa.PrivateKey, string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key, compressedPublicKey(key), p256DID(key)
}

func compressedPublicKey(key *ecdsa.PrivateKey) string {
	x := key.PublicKey.X.FillBytes(make([]byte, 32))
	prefix := byte(0x02)
	if key.PublicKey.Y.Bit(0) == 1 {
		prefix = 0x03
	}
	return hex.EncodeToString(append([]byte{prefix}, x...))
}

// p256DID builds DefraDB's did:key for a P-256 key: multicodec 0x1200 as a
// varint, then the uncompressed point (0x04 || X || Y), base58-encoded.
func p256DID(key *ecdsa.PrivateKey) string {
	x := key.PublicKey.X.FillBytes(make([]byte, 32))
	y := key.PublicKey.Y.FillBytes(make([]byte, 32))
	payload := append([]byte{0x80, 0x24, 0x04}, x...)
	payload = append(payload, y...)
	return "did:key:z" + base58(payload)
}

const base58Alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

func base58(data []byte) string {
	value := new(big.Int).SetBytes(data)
	base := big.NewInt(58)
	zero := big.NewInt(0)
	mod := new(big.Int)
	var out []byte
	for value.Cmp(zero) > 0 {
		value.DivMod(value, base, mod)
		out = append(out, base58Alphabet[mod.Int64()])
	}
	for _, b := range data {
		if b != 0 {
			break
		}
		out = append(out, base58Alphabet[0])
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

func TestP2P(t *testing.T) {
	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	options.DisableP2P = false
	options.ListeningAddresses = "127.0.0.1:0"
	node, err := defradb.NewNode(&options)
	if err != nil {
		t.Skipf("the library has no P2P transport: %v", err)
	}
	defer node.Close()

	run(t, "GetP2PInfo", func() (string, error) { return node.GetP2PInfo(nil) })
	run(t, "ListP2PActivePeers", func() (string, error) { return node.ListP2PActivePeers(nil) })
	run(t, "AddCollection", func() (string, error) {
		return node.AddCollection("type User { name: String }", nil)
	})
	run(t, "AddP2PCollection", func() (string, error) { return node.AddP2PCollection("User", nil) })
	run(t, "ListP2PCollections", func() (string, error) { return node.ListP2PCollections(nil) })
	run(t, "ListP2PDocuments", func() (string, error) { return node.ListP2PDocuments(nil) })
	run(t, "ListP2PReplicators", func() (string, error) { return node.ListP2PReplicators(nil) })
	run(t, "GetShareableAddress", func() (string, error) { return node.GetShareableAddress(nil) })
	run(t, "GetSyncStatus", func() (string, error) { return node.GetSyncStatus(nil) })
	run(t, "NotifyNetworkChange", func() (string, error) { return node.NotifyNetworkChange(nil) })
	peerID := strings.Repeat("ab", 32)
	if _, err := node.GetPeerDetails(peerID, nil); err != nil {
		t.Logf("GetPeerDetails: %v", err)
	}

	// These reach DefraDB but may refuse the bogus peer or timeout.
	peer := peerID + "@127.0.0.1:1"
	if _, err := node.ConnectP2PPeers(peer, nil); err != nil {
		t.Logf("ConnectP2PPeers: %v", err)
	}
	if _, err := node.DisconnectP2PPeers(peer, nil); err != nil {
		t.Logf("DisconnectP2PPeers: %v", err)
	}
	if _, err := node.AddP2PReplicator("User", "", "", nil); err != nil {
		t.Logf("AddP2PReplicator: %v", err)
	}
	if _, err := node.RetryP2PReplicators(nil); err != nil {
		t.Logf("RetryP2PReplicators: %v", err)
	}
	// A sync with a short timeout ends at the timeout; the call itself must
	// reach DefraDB.
	if _, err := node.SyncP2PDocuments("User", "bae-00000000-0000-0000-0000-000000000000", 50*time.Millisecond, nil); err != nil {
		t.Logf("SyncP2PDocuments: %v", err)
	}
	if _, err := node.SyncP2PCollectionVersions("", 50*time.Millisecond, nil); err != nil {
		t.Logf("SyncP2PCollectionVersions: %v", err)
	}
	if _, err := node.SyncP2PBranchableCollection("", 50*time.Millisecond, nil); err != nil {
		t.Logf("SyncP2PBranchableCollection: %v", err)
	}
	if _, err := node.SyncP2PDocuments("User", "x", -time.Second, nil); err == nil {
		t.Fatal("SyncP2PDocuments accepted a negative timeout")
	}
}

func TestAddCollectionIfMissing(t *testing.T) {
	node := newTestNode(t)
	sdl := "type User { name: String }"
	run(t, "AddCollectionIfMissing first", func() (string, error) {
		return node.AddCollectionIfMissing(sdl, nil)
	})
	run(t, "AddCollectionIfMissing same definition", func() (string, error) {
		return node.AddCollectionIfMissing(sdl, nil)
	})
	if _, err := node.AddCollectionIfMissing("type User { name: String age: Int }", nil); err == nil {
		t.Fatal("AddCollectionIfMissing accepted a different definition")
	}
	if _, err := node.AddCollection(sdl, nil); err == nil {
		t.Fatal("AddCollection accepted an existing collection")
	}
}

func TestQueryTimeout(t *testing.T) {
	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	options.QueryTimeout = 5 * time.Second
	node, err := defradb.NewNode(&options)
	if err != nil {
		t.Fatalf("NewNode with QueryTimeout: %v", err)
	}
	defer node.Close()
	run(t, "AddCollection", func() (string, error) {
		return node.AddCollection("type User { name: String }", nil)
	})
	run(t, "ExecuteQuery", func() (string, error) {
		return node.ExecuteQuery("{ User { name } }", "", "", nil)
	})
}

type testKeyring struct {
	mu      sync.Mutex
	keys    map[string][]byte
	get     int
	set     int
	failGet bool
}

func (k *testKeyring) Get(name string) ([]byte, bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.get++
	if k.failGet {
		return nil, false, errors.New("keyring unavailable")
	}
	key, ok := k.keys[name]
	if !ok {
		return nil, false, nil
	}
	return append([]byte(nil), key...), true, nil
}

func (k *testKeyring) Set(name string, key []byte) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.set++
	if k.keys == nil {
		k.keys = map[string][]byte{}
	}
	k.keys[name] = append([]byte(nil), key...)
	return nil
}

func TestPeerKeyring(t *testing.T) {
	keyring := &testKeyring{keys: map[string][]byte{}}
	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true
	options.DisableP2P = false
	options.ListeningAddresses = "127.0.0.1:0"
	options.PeerKeyring = keyring
	node, err := defradb.NewNode(&options)
	if err != nil {
		t.Skipf("the library has no P2P transport: %v", err)
	}
	defer node.Close()

	keyring.mu.Lock()
	defer keyring.mu.Unlock()
	if keyring.get == 0 {
		t.Fatal("the node never read its peer key from the keyring")
	}
	if keyring.set == 0 {
		t.Fatal("the node never stored its new peer key in the keyring")
	}
	stored := keyring.keys["peer-key"]
	if len(stored) == 0 {
		t.Fatal("the keyring holds no peer-key")
	}
}

func TestProfilingUnavailable(t *testing.T) {
	if _, err := defradb.ProfilingStart(filepath.Join(t.TempDir(), "trace.json")); err == nil {
		t.Log("profiling is available in this library")
	} else if !strings.Contains(err.Error(), "profiling") {
		t.Fatalf("ProfilingStart error does not mention profiling: %v", err)
	}
	if _, err := defradb.ProfilingStop(); err != nil && !strings.Contains(err.Error(), "profiling") {
		t.Fatalf("ProfilingStop error does not mention profiling: %v", err)
	}
}

// TestJSONRoundTrip guards the shape GetCollectionByName relies on.
func TestJSONRoundTrip(t *testing.T) {
	var descriptions []struct {
		Name         string
		CollectionID string
		VersionID    string
	}
	if err := json.Unmarshal([]byte(`[{"Name":"User","CollectionID":"c","VersionID":"v"}]`), &descriptions); err != nil {
		t.Fatal(err)
	}
	if descriptions[0].CollectionID != "c" || descriptions[0].VersionID != "v" {
		t.Fatalf("unexpected descriptions: %#v", descriptions)
	}
}
