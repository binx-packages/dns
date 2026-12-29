#!/bin/sh
# How many questions a second a server answers, BinX's, Go's (miekg/dns) and Rust's
# (hickory-server) in turns, asked by the same program: bench/serve.sh. Ports 15310 to
# 15313 have to be free.
set -eu
cd "$(dirname "$0")/.."

out=$(mktemp -d)
binx build bench/serve.bx -o "$out/binx" >/dev/null
(cd bench/go && go build -o "$out/load" ./load)
(cd bench/rust && cargo build --release --quiet --bin serve)
"$out/binx" &
one=$!
"$out/load" serve 15311 &
two=$!
bench/rust/target/release/serve 15313 &
three=$!
trap 'kill $one $two $three 2>/dev/null || true; rm -rf "$out"' EXIT
sleep 1

uptime
for protocol in udp tcp; do
  for clients in 1 50; do
    for port in 15310 15312 15311 15313; do
      name=binx
      [ $port = 15312 ] && name="binx, direct"
      [ $port = 15311 ] && name=go
      [ $port = 15313 ] && name=rust
      echo "$protocol, $clients clients, $name: $("$out/load" ask $port $clients $protocol)"
    done
  done
done
