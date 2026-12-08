#!/usr/bin/env bash
# Copyright 2026 Democratized Data Foundation
#
# Use of this software is governed by the Business Source License
# included in the file licenses/BSL.txt.
#
# As of the Change Date specified in that file, in accordance with
# the Business Source License, use of this software will be governed
# by the Apache License, Version 2.0, included in the file
# licenses/APL.txt.

# Builds the SDK against a defradb.rs checkout: the Rust C API library
# (crates/entry-points/ffi) with Cargo, its header defra.h with cbindgen,
# and the Go package that links them. Run ./build.sh --help for usage.
set -euo pipefail

defra_dir=""
features=""
profile="release"
run_tests=false
cleanup=false
script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

usage() {
    cat <<'EOF'
Usage: ./build.sh --defra-dir <defradb.rs> [options]

  --defra-dir <path>  The defradb.rs checkout to build against (required).
  --features <list>   Replaces the ffi crate's default features, for example
                      "native,p2p" to leave the lens runtime out.
  --debug             Build the native library with Cargo's dev profile
                      instead of release. Faster, and much larger.
  --test              Run `go test ./...` after building.
  --cleanup           Remove the generated header and native library after a
                      successful build.
  -h, --help          Show this help.

The version of `libdefradb` and the version of `defra.h` both come from the
checkout named. Keep the SDK and the defradb.rs revision an application runs
aligned.
EOF
}

while [[ $# -gt 0 ]]; do
    case "$1" in
        --defra-dir|--features)
            if [[ $# -lt 2 || -z "$2" || "$2" = --* ]]; then
                echo "Error: $1 requires a value" >&2
                exit 1
            fi
            case "$1" in
                --defra-dir) defra_dir="$2" ;;
                --features) features="$2" ;;
            esac
            shift 2
            ;;
        --debug) profile="dev"; shift ;;
        --test) run_tests=true; shift ;;
        --cleanup) cleanup=true; shift ;;
        --help|-h) usage; exit 0 ;;
        *) echo "Unknown argument: $1" >&2; usage >&2; exit 1 ;;
    esac
done

if [ -z "$defra_dir" ]; then
    echo "Error: --defra-dir is required" >&2
    usage >&2
    exit 1
fi
if [ ! -d "$defra_dir" ]; then
    echo "Error: --defra-dir $defra_dir is not a directory (relative paths start from $(pwd))" >&2
    exit 1
fi
defra_dir_abs="$(cd "$defra_dir" && pwd)"
if [ ! -f "$defra_dir_abs/crates/entry-points/ffi/cbindgen.toml" ]; then
    echo "Error: $defra_dir_abs is not a defradb.rs checkout (no crates/entry-points/ffi/cbindgen.toml)" >&2
    exit 1
fi

for tool in cargo cbindgen go; do
    if ! command -v "$tool" >/dev/null; then
        echo "Error: $tool not found on PATH" >&2
        if [ "$tool" = cbindgen ]; then
            echo "Install it with: cargo install cbindgen" >&2
        fi
        exit 1
    fi
done

host="$(uname -s)"
case "$host" in
    Linux)
        library="libdefradb.so"
        built="libffi.so"
        ;;
    Darwin)
        library="libdefradb.dylib"
        built="libffi.dylib"
        ;;
    *)
        echo "Error: unsupported host $host (the SDK builds on Linux and macOS)" >&2
        exit 1
        ;;
esac

# Cargo resolves a relative CARGO_TARGET_DIR from the directory it runs in,
# which is the defradb.rs checkout; do the same here.
if [ -n "${CARGO_TARGET_DIR:-}" ]; then
    case "$CARGO_TARGET_DIR" in
        /*) target_dir="$CARGO_TARGET_DIR" ;;
        *) target_dir="$defra_dir_abs/$CARGO_TARGET_DIR" ;;
    esac
else
    target_dir="$defra_dir_abs/target"
fi
if [ "$profile" = "dev" ]; then
    profile_dir="debug"
else
    profile_dir="release"
fi
header_dir="$script_dir/internal/capi"
header="$header_dir/defra.h"
library_dir="$header_dir/lib"

mkdir -p "$header_dir" "$library_dir"

echo "Generating defra.h..."
cbindgen --quiet \
    --config "$defra_dir_abs/crates/entry-points/ffi/cbindgen.toml" \
    --crate ffi \
    --output "$header" \
    "$defra_dir_abs"

echo "Building libdefradb ($profile)..."
feature_args=()
if [ -n "$features" ]; then
    feature_args=(--no-default-features --features "$features")
fi
link_args=()
if [ "$host" = Linux ]; then
    link_args=(-C link-arg=-Wl,-soname,"$library")
fi
(cd "$defra_dir_abs" && cargo rustc --profile "$profile" -p ffi --lib --crate-type cdylib \
    ${feature_args[@]+"${feature_args[@]}"} \
    -- ${link_args[@]+"${link_args[@]}"})

if [ ! -f "$target_dir/$profile_dir/$built" ]; then
    echo "Error: Cargo did not produce $target_dir/$profile_dir/$built" >&2
    exit 1
fi
rm -f "$library_dir/"libdefradb.*
cp "$target_dir/$profile_dir/$built" "$library_dir/$library"
if [ "$host" = Darwin ]; then
    # Cargo gives the dylib an install name pointing at the build directory;
    # the binary's rpath must resolve the staged copy instead.
    install_name_tool -id @rpath/libdefradb.dylib "$library_dir/$library"
fi

echo "Building the Go package..."
(cd "$script_dir" && CGO_ENABLED=1 go build ./...)

if [ "$run_tests" = true ]; then
    echo "Running Go tests..."
    (cd "$script_dir" && CGO_ENABLED=1 go test ./...)
fi

if [ "$cleanup" = true ]; then
    echo "Cleaning up build artifacts..."
    rm -f "$header"
    rm -rf "$library_dir"
    echo "Done. Build artifacts were removed; run ./build.sh again to rebuild them."
else
    echo "Done. The SDK links $library_dir/$library."
fi
