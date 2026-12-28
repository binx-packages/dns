#!/bin/sh
# What BIND's named-compilezone reads in tests/data/files/main.zone, one record per line:
# ./files.sh writes tests/data/files/compiled. It needs Docker.
set -eu
cd "$(dirname "$0")/../../tests/data/files"
docker run --rm -v "$PWD:/work:ro" --entrypoint sh internetsystemsconsortium/bind9:9.20 -c '
  cd /work && named-compilezone -i none -k ignore -s full -o - example.test main.zone 2>/tmp/log || cat /tmp/log' >compiled
