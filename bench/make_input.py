"""Writes what the benchmarks read: bench/data. 500 answers of a real BIND (from
tests/data/bind.jsonl), one answer with four addresses, and a zone of 20,000 records."""

import json
import random

random.seed(7)
answers = [json.loads(l)["answer"] for l in open("tests/data/bind.jsonl")]
answers = sorted(set(a for a in answers if len(a) > 120))
random.shuffle(answers)
open("bench/data/answers.hex", "w").write("\n".join(answers[:500]) + "\n")

name = b"\x03www\x08montreal\x07example\x04test\x00"
four = bytes.fromhex("123481800001000400000000") + name + b"\x00\x01\x00\x01"
for i in range(4):
    four += b"\xc0\x0c\x00\x01\x00\x01\x00\x00\x01\x2c\x00\x04\xc0\x00\x02" + bytes([i + 1])
open("bench/data/four.hex", "w").write(four.hex() + "\n")

query = bytes.fromhex("123401000001000000000001") + name + b"\x00\x01\x00\x01"
query += bytes.fromhex("0000290" + "4d0000000000000")
open("bench/data/query.hex", "w").write(query.hex() + "\n")

out = ["$ORIGIN montreal.example.test.", "$TTL 3600", "@ IN SOA ns1 hostmaster 1 7200 3600 1209600 600"]
kinds = [
    lambda i: f"host{i} IN A 192.0.{i >> 8 & 255}.{i & 255}",
    lambda i: f"host{i} IN AAAA 2001:db8::{i & 0xffff:x}",
    lambda i: f"shop{i} 300 IN CNAME host{i}",
    lambda i: f"mail{i} IN MX 10 mx{i % 7}.example.test.",
    lambda i: f'text{i} IN TXT "v=spf1 include:_spf{i}.example.test ~all" ; a comment',
    lambda i: f"_sip{i}._tcp IN SRV 10 60 5060 host{i}",
]
for i in range(20000):
    out.append(kinds[i % 6](i))
open("bench/data/zone.txt", "w").write("\n".join(out) + "\n")
