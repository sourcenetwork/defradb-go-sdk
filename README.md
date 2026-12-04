# DefraDB Go SDK

Embed [DefraDB](https://github.com/sourcenetwork/defradb.rs) in Go applications on Linux and macOS. The SDK exposes DefraDB's collections, documents, queries, transactions, identities, access control, peer-to-peer networking, subscriptions and other node APIs through a Go interface over the C API of defradb.rs, the Rust implementation of DefraDB.

The SDK mirrors the [DefraDB Java SDK](https://github.com/sourcenetwork/defradb-java-sdk) and the [DefraDB Python SDK](https://github.com/sourcenetwork/defradb-python-sdk): the same classes (`Node`, `Transaction`, `Collection`, `NodeInitOptions` and the rest), with the same methods named in Go's exported form. Java's `node.addDocument(json, false, "", options)` is `node.AddDocument(json, false, "", options, nil)`.

The public package is pure Go. All cgo and C API code lives in `internal/capi`, which applications cannot import.

Read the DefraDB documentation at [docs.source.network](https://docs.source.network/defradb).

> [!WARNING]
> This SDK is experimental and under active development. It aims to track DefraDB's client APIs, but is not yet recommended for production use. Thoroughly test your integration and keep the SDK and DefraDB source revisions aligned.

## Contents

- [Build](#build)
- [Install](#install)
- [Start a node](#start-a-node)
- [From the Java SDK](#from-the-java-sdk)
- [Peer-to-peer networking](#peer-to-peer-networking)
- [Documentation](#documentation)
- [Community](#community)

## Build

The SDK targets the latest defradb.rs default branch and builds from source together with a local checkout of it. Published modules are not yet available.

The SDK tracks the current C API. Build against a checkout of `main` (or a newer revision); a checkout from before the pinc/keyring C API will not compile, because the option fields it uses were removed.

### Requirements

- Linux or macOS
- Go 1.21 or newer, with cgo enabled (`CGO_ENABLED=1`) and a C compiler
- Git
- [rustup](https://rustup.rs), which installs the Rust toolchain defradb.rs pins
- `cbindgen` (`cargo install cbindgen`), which generates the C header
- The system packages defradb.rs builds with: `protoc`, `pkg-config` and a C toolchain
- Optional: the `vera` Cargo feature needs OpenSSL development headers. It is not in the SDK's default native features.

Clone both repositories, then build for the host:

```shell
git clone https://github.com/sourcenetwork/defradb.rs.git
git clone https://github.com/sourcenetwork/defradb-go-sdk.git
cd defradb-go-sdk

./build.sh --defra-dir ../defradb.rs
```

The default native features are `native,wasmtime-runtime,p2p`: P2P over pinc. The script generates `internal/capi/defra.h`, builds `libdefradb` from the `ffi` crate, copies it to `internal/capi/lib`, and runs `go build ./...`. Add `--test` to run the tests, and `--cleanup` to remove the generated header and library afterwards. `--features` chooses the Cargo features of the native library; see [DEVELOPMENT.md](DEVELOPMENT.md).

The cgo link line embeds the absolute path to `internal/capi/lib` as a runtime search path, so a binary built against a local checkout finds the library there. Applications that ship a binary elsewhere must install `libdefradb` and point the dynamic loader at it, for example with `LD_LIBRARY_PATH` on Linux.

## Install

The SDK is a normal Go module, but it needs the native library the build script produces. Use a local checkout with a `replace` directive while there is no published module:

```shell
go mod init example.com/app
go mod edit -require=github.com/sourcenetwork/defradb-go-sdk@v0.0.0
go mod edit -replace=github.com/sourcenetwork/defradb-go-sdk=../defradb-go-sdk
go mod tidy
```

The module must be built for the same operating system and architecture as the native library.

## Start a node

The following creates an in-memory node. The embedded node never starts an HTTP API server, and `DefaultNodeInitOptions()` turns peer-to-peer networking off, as the Java SDK does; set `DisableP2P` to `false` to start it:

```go
package main

import (
	"fmt"
	"log"

	defradb "github.com/sourcenetwork/defradb-go-sdk"
)

func main() {
	options := defradb.DefaultNodeInitOptions()
	options.InMemory = true

	node, err := defradb.NewNode(&options)
	if err != nil {
		log.Fatal(err)
	}
	defer node.Close()

	if _, err := node.AddCollection("type User { name: String age: Int }", nil); err != nil {
		log.Fatal(err)
	}

	users := defradb.CollectionOptions{Name: "User"}
	if _, err := node.AddDocument(`{"name": "Ada", "age": 36}`, false, "", users, nil); err != nil {
		log.Fatal(err)
	}

	result, err := node.ExecuteQuery("{ User { name age } }", "", "", nil)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Println(result)
}
```

`NewNode` is the main SDK entry point. Its methods return the JSON strings DefraDB answers with and a non-nil `error` when a native operation fails. Close every node with `Close()`; a node and its methods are safe for concurrent use. `NewNode(nil)` uses `DefaultNodeInitOptions()`.

The zero `NodeInitOptions` leaves P2P on, because the native library's zero value is every native default. Use `DefaultNodeInitOptions()` or set `DisableP2P: true` for an embedded, offline node.

## From the Java SDK

Every Java class has a Go type of the same name, and every Java method a Go method with the same parameters in the same order. Java overloads become one Go method with a nil-able `*Identity` last parameter:

| Java | Go |
| --- | --- |
| `new DefraNode(options)` | `defradb.NewNode(&options)` |
| `node.addDocument(json, false, "", options)` | `node.AddDocument(json, false, "", options, nil)` |
| `node.addDocument(json, false, "", options, identity)` | `node.AddDocument(json, false, "", options, identity)` |
| `node.ACPGetNACStatus()` | `node.ACPGetNACStatus(nil)` |
| `node.close()` | `node.Close()` |
| `options.inMemory = true` | `options.InMemory = true` |
| `collection.VersionID()` | `collection.VersionID()` |
| `CompletableFuture<String> executeQueryAsync(...)` | `*QueryFuture` from `node.ExecuteQueryAsync(...)`, then `future.Await()` |
| `String[] docIDs` | `[]string` |
| a lambda for `DefraRemoteSigner` | `defradb.RemoteSignerFunc` (or any `RemoteSigner`) |
| a lambda for `DefraReplicationFilter` | `defradb.ReplicationFilterFunc` (or any `ReplicationFilter`) |
| `DefraPeerKeyring` | `defradb.PeerKeyring` |
| `throws DefraException` | a non-nil `error`; DefraDB's own message is an `*Error` |

Java's timeout parameters are `long timeoutMillis`; Go methods take a `time.Duration`, with zero meaning no limit. Java's `String` duration overloads are not needed. `DefraSignRetryableException` is `defradb.ErrSignRetryable`, to return from a `RemoteSigner` when the request did not reach the signer or its answer did not come back.

The local defradb.rs C API names the store's Badger-derived options after the store: `badgerFileSize` and `badgerEncryptionKey` are `StoreFileSize` and `StoreEncryptionKey` in Go. It also exposes `AddCollectionIfMissing` for an idempotent schema add, and `QueryTimeout` for the native query timeout.

## Peer-to-peer networking

P2P runs over pinc, DefraDB's transport, as in the Java and Python SDKs:

- `ListeningAddresses` is the UDP address the pinc endpoint binds, one `ip:port` such as `"127.0.0.1:0"`. Empty binds loopback on a port the OS picks, so only this host can connect; `"0.0.0.0:<port>"` listens on every interface.
- Peers are named `<peer id>@<udp address>`, the form `GetP2PInfo` lists. `Peers`, `ConnectP2PPeers`, `AddP2PReplicator` and the sync calls take those addresses.
- `PincHubs` names the comma-separated hubs topics run through, each `<peer id>@<udp address>`, at most four. Topic broadcasts and the KMS key exchange reach peers only through a hub.
- `PincAllowedPeers` is a comma-separated list of peer IDs allowed to open an inbound connection; empty admits every peer.

A node can keep its peer key in a platform keystore instead of its store by setting `PeerKeyring`. The node reads the key from `Get("peer-key")` at start and stores a new one with `Set("peer-key", key)` on its first start.

## Documentation

- [Architecture](ARCHITECTURE.md): how Go, cgo, and the defradb.rs C API fit together
- [Development](DEVELOPMENT.md): build internals, tests, and troubleshooting
- [DefraDB documentation](https://docs.source.network/defradb): database concepts and DQL
- Go API sources: the doc comments in the package are the SDK API reference (`go doc github.com/sourcenetwork/defradb-go-sdk`)

## Community

Ask questions and share feedback in [Discord](https://source.network/discord) or [GitHub Discussions](https://github.com/sourcenetwork/defradb/discussions). Please report SDK-specific bugs in this repository's issue tracker.

DefraDB and this SDK are part of the [Source](https://source.network) ecosystem.
