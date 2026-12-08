# Development

This guide covers building and testing the SDK itself. For application usage, start with the [README](README.md).

## Prerequisites

Building requires Linux or macOS, Go 1.21 or newer with cgo enabled, a C compiler, and a local [defradb.rs](https://github.com/sourcenetwork/defradb.rs) checkout. The SDK and CI target the latest defradb.rs default branch. Build against `main` (or newer): the current C API removed the pre-pinc option fields, so an older checkout will not compile. Keep your local checkout up to date; upstream C API changes should be reflected in the Go bindings rather than worked around by pinning an older revision.

Every build needs [rustup](https://rustup.rs), which installs the Rust toolchain pinned in the checkout's `rust-toolchain.toml` the first time Cargo runs there, and `cbindgen` (`cargo install cbindgen`). defradb.rs also needs `protoc` (`brew install protobuf`, or `protobuf-compiler` on Debian and Ubuntu) and `pkg-config`.

## Automated build

```shell
./build.sh --defra-dir /path/to/defradb.rs
```

The script:

1. Generates `internal/capi/defra.h` from the checkout's `crates/entry-points/ffi` crate with `cbindgen`, using that crate's `cbindgen.toml`.
2. Builds the crate's shared library with `cargo rustc --profile release -p ffi --lib --crate-type cdylib`. Cargo names the library `libffi`; the script stages it as `libdefradb`, the name cgo links, and on Linux links it with that name as its `DT_SONAME`. `CARGO_TARGET_DIR` is respected.
3. Copies the library to `internal/capi/lib/libdefradb.so` or `.dylib`.
4. Runs `go build ./...`.

Options:

- `--features <list>` replaces the `ffi` crate's default features. The default is `native,wasmtime-runtime,p2p`: P2P over pinc. Use `--features native,p2p` for a smaller build without the lens runtime. The optional `vera` feature is not in the default and needs OpenSSL development headers.
- `--debug` builds the native library with Cargo's dev profile. It is much faster than release and much larger; use it while iterating. The Go package is built the same way either way.
- `--test` runs `go test ./...` after building.
- `--cleanup` removes the generated header and the staged library after a successful build.
- `--help` displays usage.

The script can be invoked from any directory. Relative `--defra-dir` paths resolve from the caller's working directory.

A defradb.rs build stamps the build time from its git state. Running Cargo there from two different Git installations (for example Windows Git and WSL's git on the same checkout) rewrites the git index each time and forces a full rebuild; use one.

## Building without the script

The script is a thin wrapper around four commands:

```shell
cd /path/to/defradb.rs
cbindgen --quiet --config crates/entry-points/ffi/cbindgen.toml --crate ffi \
    --output /path/to/defradb-go-sdk/internal/capi/defra.h .
cargo rustc --profile release -p ffi --lib --crate-type cdylib -- \
    -C link-arg=-Wl,-soname,libdefradb.so
cp target/release/libffi.so /path/to/defradb-go-sdk/internal/capi/lib/libdefradb.so
cd /path/to/defradb-go-sdk && go build ./...
```

On macOS, use `libffi.dylib` and `libdefradb.dylib`, and omit the `-soname` argument.

## How cgo finds the header and the library

`internal/capi/capi.go` carries the cgo directives:

```go
#cgo CFLAGS: -I${SRCDIR}
#cgo LDFLAGS: -L${SRCDIR}/lib -ldefradb
#cgo linux LDFLAGS: -Wl,-rpath,${SRCDIR}/lib -ldl
#cgo darwin LDFLAGS: -Wl,-rpath,${SRCDIR}/lib
```

`${SRCDIR}` is `internal/capi` at build time. The generated header is therefore visible to cgo, and every binary built from a local checkout carries an absolute runtime search path to the staged library. A binary moved to another machine needs `libdefradb` installed and discoverable, for example with `LD_LIBRARY_PATH` on Linux or `DYLD_LIBRARY_PATH` on macOS.

`cbindgen` regenerates the header on every build. Do not edit `internal/capi/defra.h` by hand; change the Rust FFI or its `cbindgen.toml` and rebuild. A header newer than the library is safe: the SDK reads only the fields it passes to the `_sized` calls.

## Tests

```shell
./build.sh --defra-dir ../defradb.rs --features native,p2p --test
```

or, with the header and library already staged:

```shell
go test ./...
```

`TestNodeSmoke` creates and closes an in-memory node. `TestDocumentsAndQueries` exercises collections, documents, queries, indexes, transactions, subscriptions, backup and restore. `TestAddCollectionIfMissing` covers the idempotent schema add, and `TestQueryTimeout` covers the native query timeout. `TestIdentities` covers local identities and DID/private-key round trips. `TestRemoteSigner` registers a P-256 remote identity and signs blocks through Go's `crypto/ecdsa`. defradb.rs refuses ES256 block signing unless `DEFRA_ALLOW_NON_GO_VERIFIABLE_SIGNING=1` is set, because Go peers cannot verify those signatures; the test sets it for itself before creating its node.

`TestP2P` skips itself when the native library was built without P2P. It binds a loopback pinc address and exercises the peer, collection, document and replicator calls that do not need a second node. `TestPeerKeyring` starts a P2P node with a host keyring and checks that the node reads and stores its peer key there. `callbacks_test.go` also tests the Go side of the keyring callbacks without a node.

`callbacks_test.go` tests the Go side of the callbacks without C strings: query futures, replication filter decisions (including a panic, which fails closed), and the asynchronous remote-signer dispatch.

## Troubleshooting

### `internal/capi/defra.h` is missing

Run `./build.sh` first; it generates the header with `cbindgen`. cgo cannot compile the package without it, and `go doc` will fail until it exists.

### `cbindgen: command not found`

```shell
cargo install cbindgen
```

### Cargo cannot find OpenSSL

The default features do not need OpenSSL. The optional `vera` feature does, because it pulls `native-tls` and `openssl-sys`. Install the development headers (`libssl-dev` on Debian and Ubuntu, `brew install openssl pkg-config` on macOS), or build without Vera (the default):

```shell
./build.sh --defra-dir ../defradb.rs --features native,p2p
```

### `protoc` is missing

Install the protobuf compiler (`protobuf-compiler` on Debian and Ubuntu, `brew install protobuf` on macOS). Some defradb.rs code generation needs it.

### cgo is disabled

The package cannot build with `CGO_ENABLED=0`. Set `CGO_ENABLED=1` and ensure a C compiler is on `PATH` (`gcc` or `clang`, or Xcode Command Line Tools on macOS).

### A native library fails to load at run time

Check that `internal/capi/lib/libdefradb.so` (or `.dylib`) exists and was built for the same operating system and architecture. On Linux, `ldd ./your-binary` lists the library and any missing system dependency; `readelf -d ./your-binary | grep -i path` shows its runtime search path. On macOS, use `otool -L ./your-binary` and `otool -l ./your-binary | grep -A2 LC_RPATH`. If the binary was moved, install `libdefradb` and set `LD_LIBRARY_PATH`/`DYLD_LIBRARY_PATH`.

### `undefined reference to defra_...`

The staged library is older than the generated header, or the header is newer than the library because only one of them was regenerated. Rebuild both with `./build.sh`. The profiling calls are resolved at run time and are intentionally not required to be present.

### The test binary cannot find `libdefradb`

The rpath is embedded at link time and points at the SDK checkout's `internal/capi/lib`. If the checkout was moved after building, rebuild; the path is not relative.
