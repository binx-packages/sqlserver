#!/bin/sh
# Go's and Rust's clients against the pretend server of the tests: another reading of
# Microsoft's specification beside ours. Needs Go and Rust.
set -eu
cd "$(dirname "$0")"

binx=${BINX:-binx}
dir=$(mktemp -d)
target=${CARGO_TARGET_DIR:-$dir/target}

(cd .. && $binx build interop/server.bx -o "$dir/server" >/dev/null)
(cd go && nice go build -o "$dir/go" .)
(cd rust && nice cargo build -j2 --release --quiet --target-dir "$target")

(cd .. && exec "$dir/server") &
server=$!
trap 'kill $server 2>/dev/null || true; rm -rf "$dir"' EXIT
sleep 1

right=0
(cd go && "$dir/go") || right=1
(cd rust && "$target/release/interop") || right=1
exit $right
