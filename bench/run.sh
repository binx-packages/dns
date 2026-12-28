#!/bin/sh
# The same work in BinX (default, and tuned with --unchecked), Go and Rust, in turns:
# bench/run.sh [turns]. The README has the best of the turns.
set -eu
cd "$(dirname "$0")/.."

out=$(mktemp -d)
trap 'rm -rf "$out"' EXIT
python3 bench/make_input.py
binx build bench/speed.bx -o "$out/binx" >/dev/null
binx build --unchecked bench/speed.bx -o "$out/tuned" >/dev/null
(cd bench/go && go build -o "$out/go" .)
export CARGO_TARGET_DIR="${CARGO_TARGET_DIR:-$out/target}"
cargo build --release --quiet --manifest-path bench/rust/Cargo.toml
cp "$CARGO_TARGET_DIR/release/dnsbench" "$out/rust"

for turn in $(seq "${1:-3}"); do
  uptime
  for name in binx tuned go rust; do
    nice "$out/$name" >"$out/$name.$turn"
  done
  echo "                 binx | tuned | go | rust"
  paste "$out/binx.$turn" "$out/tuned.$turn" "$out/go.$turn" "$out/rust.$turn"
done
