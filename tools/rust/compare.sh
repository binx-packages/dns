#!/bin/sh
# This package beside Rust's hickory-proto, over the messages of tests/data:
# tools/rust/compare.sh. It needs Rust, and leaves nothing behind.
set -eu
cd "$(dirname "$0")/../.."

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$out/target}"
cargo build --release --quiet -j 2 --manifest-path tools/rust/Cargo.toml
binx build tools/rust/compare.bx -o "$out/compare" >/dev/null
for list in messages damaged; do
  "$out/compare" $list | "$CARGO_TARGET_DIR/release/hickorycheck" >"$out/$list"
  "$out/compare" $list "$out/$list" >"$out/said"
  grep -v "^$list:" "$out/said" | sort | uniq -c | sort -rn | head -"${1:-5}"
  tail -1 "$out/said"
done
