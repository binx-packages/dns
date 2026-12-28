#!/bin/sh
# How many questions a second a server answers, BinX's and Go's in turns, asked by the
# same program: bench/serve.sh. Ports 15310 and 15311 have to be free.
set -eu
cd "$(dirname "$0")/.."

out=$(mktemp -d)
binx build bench/serve.bx -o "$out/binx" >/dev/null
(cd bench/go && go build -o "$out/load" ./load)
"$out/binx" &
one=$!
"$out/load" serve 15311 &
two=$!
trap 'kill $one $two 2>/dev/null || true; rm -rf "$out"' EXIT
sleep 1

uptime
for protocol in udp tcp; do
  for clients in 1 50; do
    for port in 15310 15311; do
      name=$([ $port = 15310 ] && echo binx || echo go)
      echo "$protocol, $clients clients, $name: $("$out/load" ask $port $clients $protocol)"
    done
  done
done
