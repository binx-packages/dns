#!/bin/sh
# Keys of BIND's dnssec-keygen, of every algorithm that this package signs with, and a
# small zone that dnssec-signzone signed with each: ./keys.sh writes tests/data/keys.
# It needs Docker.
set -eu
cd "$(dirname "$0")"

image=internetsystemsconsortium/bind9:9.20
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cat > "$work/keys.zone" <<'ZONE'
$ORIGIN keys.test.
$TTL 3600
@	IN	SOA	ns1 hostmaster 1 7200 3600 1209600 600
@	IN	NS	ns1
@	IN	MX	10 Mail
ns1	IN	A	192.0.2.1
Mail	IN	A	192.0.2.3
mail	IN	A	192.0.2.2
*	IN	TXT	"any" "name"
www	IN	CNAME	Mail
_x._tcp	IN	SRV	1 2 3 Mail
ptr	IN	PTR	Mail
rp	IN	RP	Admin Mail
afsdb	IN	AFSDB	1 Mail
kx	IN	KX	5 Mail
lp	IN	LP	5 Mail
naptr	IN	NAPTR	100 50 "s" "SIP+D2U" "" _SIP._udp
ZONE

docker run --rm --memory 1g -v "$work:/work" --entrypoint sh "$image" -c '
  cd /work
  for a in RSASHA256 RSASHA512 ECDSAP256SHA256 ECDSAP384SHA384 ED25519; do
    mkdir $a
    bits=
    case $a in RSA*) bits="-b 2048" ;; esac
    k=$(dnssec-keygen -q -a $a $bits -f KSK -K $a keys.test)
    dnssec-signzone -S -z -K $a -s 20260101000000 -e 20360101000000 -N keep \
      -o keys.test -f $a/signed keys.zone >/dev/null
    dnssec-dsfromkey -2 $a/$k.key > $a/ds
    dnssec-dsfromkey -a SHA-384 $a/$k.key >> $a/ds
    dnssec-dsfromkey -1 $a/$k.key >> $a/ds
    mv $a/$k.key $a/public
    mv $a/$k.private $a/private
  done
  rm -f dsset*
  chmod -R a+rX .'
mkdir -p ../../tests/data/keys
for a in RSASHA256 RSASHA512 ECDSAP256SHA256 ECDSAP384SHA384 ED25519; do
  mkdir -p "../../tests/data/keys/$a"
  cp "$work/$a/signed" "$work/$a/ds" "$work/$a/public" "$work/$a/private" "../../tests/data/keys/$a/"
done
