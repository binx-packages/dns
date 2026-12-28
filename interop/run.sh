#!/bin/sh
# The package against a real BIND, both ways: interop/run.sh. It starts BIND in Docker,
# and CoreDNS for DNS over HTTPS (BIND speaks that over HTTP/2 only), runs check.bx, and
# removes them again. Ports 15300 to 15303 have to be free.
set -eu
cd "$(dirname "$0")"

image=internetsystemsconsortium/bind9:9.20
name="binx-dns-interop-$$"
work=$(mktemp -d)
trap 'docker rm -f "$name" "$name-https" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

mkdir "$work/check"
cp ../tests/data/tls/server.pem ../tests/data/tls/server.key named.conf "$work/check/"
cat > "$work/check/bind.zone" <<'ZONE'
$ORIGIN bind.test.
$TTL 300
@ IN SOA ns1 hostmaster 1 7200 3600 1209600 60
  IN NS ns1
ns1 A 192.0.2.1
www A 192.0.2.10
$GENERATE 1-5000 host-with-a-long-name-$ A 192.0.2.7
ZONE
chmod -R a+rX "$work"

docker run -d --name "$name" --memory 1g --add-host host.docker.internal:host-gateway \
  -p 127.0.0.1:15300:53/udp -p 127.0.0.1:15300:53/tcp \
  -p 127.0.0.1:15302:853/tcp \
  -v "$work/check:/etc/bind/check:ro" --entrypoint sh "$image" -c '
    host=$(getent ahostsv4 host.docker.internal | head -1 | cut -d" " -f1)
    cp /etc/bind/check/bind.zone /var/cache/bind/
    sed "s/HOST/$host/" /etc/bind/check/named.conf > /tmp/named.conf
    chown -R bind /var/cache/bind
    exec named -g -u bind -c /tmp/named.conf' >/dev/null

cat > "$work/check/Corefile" <<'CORE'
https://.:443 {
  tls /check/server.pem /check/server.key
  file /check/bind.zone bind.test
}
CORE
docker run -d --name "$name-https" --memory 512m -p 127.0.0.1:15303:443/tcp \
  -v "$work/check:/check:ro" coredns/coredns:1.12.0 -conf /check/Corefile >/dev/null

mkdir "$work/signed"
SIGNED="$work/signed" binx run check.bx || { docker logs "$name" 2>&1 | tail -30; exit 1; }

echo "BIND checks the zones that BinX signed"
docker cp "$work/signed" "$name:/tmp/signed" >/dev/null
docker exec "$name" sh -c '
  for f in /tmp/signed/*.zone; do
    echo "  $(basename "$f" .zone)"
    dnssec-verify -q -z -o mine.test "$f" || exit 1
  done'
