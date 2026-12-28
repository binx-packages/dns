#!/bin/sh
# Asks a real BIND thousands of questions and writes them down with its answers, for
# tests/bind_test.bx: ./run.sh. It needs Docker and Go, and takes a minute.
#
# The zone of zone.txt is served three times: as it is, signed with NSEC, and signed
# with NSEC3. The signatures count until 2036, so that the tests do too.
set -eu
cd "$(dirname "$0")"

image=internetsystemsconsortium/bind9:9.20
work=$(mktemp -d)
name=binx-dns-bind-$$
trap 'docker rm -f "$name" >/dev/null 2>&1 || true; rm -rf "$work"' EXIT

for z in plain nsec nsec3; do
  { printf '$ORIGIN %s.test.\n$TTL 3600\n' "$z"; cat zone.txt; } > "$work/$z.zone"
done

cat > "$work/named.conf" <<'CONF'
options {
  directory "/work";
  listen-on port 5300 { any; };
  listen-on-v6 { none; };
  recursion no;
  dnssec-validation no;
  minimal-responses no-auth;
  rrset-order { order fixed; };
  allow-transfer { any; };
  pid-file none;
};
controls { };
zone "plain.test" { type primary; file "/work/plain.zone"; };
zone "nsec.test" { type primary; file "/work/nsec.zone.signed"; };
zone "nsec3.test" { type primary; file "/work/nsec3.zone.signed"; };
CONF

docker run -d --name "$name" -p 127.0.0.1:15300:5300/udp -p 127.0.0.1:15300:5300/tcp \
  -v "$work:/work" --entrypoint sh "$image" -c '
  cd /work
  for z in nsec nsec3; do
    dnssec-keygen -q -a ECDSAP256SHA256 -K . $z.test >/dev/null
    dnssec-keygen -q -a ECDSAP256SHA256 -f KSK -K . $z.test >/dev/null
  done
  times="-s 20260101000000 -e 20360101000000 -N keep"
  dnssec-signzone -S -K . $times -o nsec.test -f nsec.zone.signed nsec.zone >/dev/null
  dnssec-signzone -S -K . $times -3 - -H 0 -o nsec3.test -f nsec3.zone.signed nsec3.zone >/dev/null
  chmod 644 *.signed
  exec named -g -c /work/named.conf' >/dev/null

for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
  dig @127.0.0.1 -p 15300 nsec3.test SOA +short +timeout=1 +tries=1 2>/dev/null | grep -q 2026 && break
  sleep 1
done

for z in nsec nsec3; do cp "$work/$z.zone.signed" "../../tests/data/$z.signed"; done
cp "$work/plain.zone" ../../tests/data/plain.zone
(cd ../go && go run ./bind 127.0.0.1:15300 ../../tests/data/bind.jsonl)
