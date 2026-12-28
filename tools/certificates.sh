#!/bin/sh
# Certificates for the tests: an authority, and a server's for "dns.example.test" and
# 127.0.0.1, good until 2056: ./certificates.sh writes tests/data/tls.
set -eu
cd "$(dirname "$0")/../tests/data"
mkdir -p tls && cd tls
openssl ecparam -name prime256v1 -genkey -noout -out ca.key
openssl req -x509 -new -key ca.key -sha256 -days 10950 -subj "/CN=Test authority" -out ca.pem \
  -addext "basicConstraints=critical,CA:TRUE" -addext "keyUsage=critical,keyCertSign"
openssl ecparam -name prime256v1 -genkey -noout | openssl pkcs8 -topk8 -nocrypt -out server.key
openssl req -new -key server.key -subj "/CN=dns.example.test" -out server.csr
printf 'subjectAltName=DNS:dns.example.test,DNS:localhost,IP:127.0.0.1\n' > ext
openssl x509 -req -in server.csr -CA ca.pem -CAkey ca.key -CAcreateserial -sha256 -days 10950 \
  -extfile ext -out server.pem
openssl x509 -in server.pem -outform DER -out server.der
rm -f server.csr ext ca.key ca.srl
