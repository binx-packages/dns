# dns

The names of the internet, for [BinX](https://binx-lang.org): find addresses and mail servers, ask any server any question, read and change zones, and run a name server of your own. In PHP the first part is `dns_get_record` and `checkdnsrr`; the rest needs other programs there.

```binx
import dns

fn main() -> ! {
  let names = dns.system_resolver()

  for address in names.addresses("www.example.com") {
    print(address)
  }
  for mail in names.mail_servers("example.com") {
    print("{mail.preference} {mail.host}")
  }
}
```

- **Every kind of record.** 97 kinds with names, from A and MX to HTTPS, TLSA and NSEC3. A kind that nobody knows yet is kept byte for byte.
- **Four ways to ask.** UDP, TCP, TLS and HTTPS. An answer that was cut is asked for again over TCP.
- **Only answers to your question.** Random ids and ports, and the question compared, so that a forged answer has little chance.
- **DNSSEC.** A resolver that checks signatures from the root on, and zones that you sign with your own keys.
- **A server.** Zones from files, copies of them for other servers (AXFR and IXFR), notices, updates, and shared keys (TSIG).
- **Checked against others.** The same bytes and texts as Go's library and BIND on thousands of cases, and transfers both ways with a real BIND.

## Installing

```sh
binx add github.com/binx-packages/dns
```

It uses the network and two files of the system (`/etc/resolv.conf` and `/etc/hosts`). So your `binx.json` allows it that:

```json
"permissions": { "dns": ["network", "files"] }
```

It brings one other package, `ip`.

## Contents

- [Finding things](#finding-things)
- [Asking one server](#asking-one-server)
- [Answers and records](#answers-and-records)
- [Names](#names)
- [Zones](#zones)
- [A server](#a-server)
- [Copies of a zone, and changes from far](#copies-of-a-zone-and-changes-from-far)
- [Signing and checking (DNSSEC)](#signing-and-checking-dnssec)
- [Bytes](#bytes)
- [When something is wrong](#when-something-is-wrong)
- [Hostile messages and files](#hostile-messages-and-files)
- [Compared with Go and Rust](#compared-with-go-and-rust)
- [Speed](#speed)
- [How it works](#how-it-works)
- [Limits](#limits)
- [Tests](#tests)
- [License](#license)

## Finding things

A resolver asks name servers for what a program needs, and remembers the answers for as long as they say.

```binx
let names = dns.system_resolver()           // the servers of this computer
let names = dns.resolver(["192.0.2.53"])    // or others
```

| Function | Gives |
|---|---|
| `addresses(host)` | The IPv4 and IPv6 addresses, as texts. A short name is tried with each of `search` |
| `mail_servers(domain)` | `MailServer(preference, host)`, the first one to try first. Without MX records, the domain itself. `NotFound` when it says that it takes no mail |
| `texts(name)` | The TXT records, each as one text |
| `services(service, protocol, domain)` | `Target(host, port, priority, weight)` from SRV records, in the order to try them: `services("imaps", "tcp", "example.com")` |
| `https(host)` | What its HTTPS records say: ports, protocols, addresses |
| `names_of(address)` | The names of an address (PTR) |
| `servers_of(zone)` | Its name servers |
| `find(name, kind)` | The records of any kind, behind the aliases (CNAME) |
| `ask(name, kind)` | The whole [answer](#answers-and-records) |

"There's no such name" and "it has no such record" are `NotFound`. A server that doesn't answer is `Unavailable`. So a `match` tells them apart.

Settings of a `dns.Resolver`, which you change on a `var`:

| Setting | Default | What it does |
|---|---|---|
| `servers` | | A list of [clients](#asking-one-server), asked one after the other until one answers. `dns.resolver_of([...])` takes clients that ask over TLS or HTTPS |
| `cache` | 10,000 answers | `dns.cache(500)` makes a smaller one. Resolvers with the same cache share it. It has `clear()` and `len()` |
| `cache.least`, `cache.most` | 0, one day | The shortest and the longest time to keep an answer, in seconds, whatever it says |
| `cache.most_negative` | one hour | The longest for "there's nothing" |
| `search`, `dots` | `[]`, 1 | What short names are tried with, and how many dots make a name long |
| `hosts` | `{}` | Names that nobody is asked for: `{"nas.": ["192.0.2.9"]}` |
| `rotate` | `false` | Starts with another server each time |
| `dnssec` | `false` | [Checks every signature](#signing-and-checking-dnssec) |
| `anchors` | the root's keys | The DS or DNSKEY records to trust |

`dns.system_resolver()` fills them from the computer's files. `dns.read_settings(text)` and `dns.read_hosts(text)` read such files for you.

## Asking one server

```binx
let server = dns.Client("192.0.2.53")
let answer = server.ask("example.com", dns.TypeMX)
print(answer.text())
```

```binx
let private = dns.Client("192.0.2.53", protocol: dns.Tls, tls_name: "dns.example.com")
let web = dns.Client("https://dns.example.com/dns-query", protocol: dns.Https)
```

| Setting | Default | What it does |
|---|---|---|
| `server` | | An IP address. For `Tcp` and `Tls` a name does too; for `Https`, the address of a page |
| `port` | 53, or 853 for `Tls` | |
| `protocol` | `dns.Udp` | Or `dns.Tcp`, `dns.Tls`, `dns.Https` |
| `timeout`, `tries` | 2000, 2 | Milliseconds for one try, and how many tries |
| `size` | 1232 | The largest answer over UDP, in bytes. Longer ones may get lost on the way |
| `tcp_when_cut` | `true` | Asks again over TCP when the answer didn't fit |
| `mix_capitals` | `false` | Asks for `eXaMPle.cOm`: one more thing that a forger must guess |
| `tls_name` | `server` | The name in the server's certificate |
| `ca_file` | the system's | A PEM file of the authorities to trust |
| `get` | `false` | For `Https`: GET instead of POST, which caches in between can keep |
| `key` | none | [Signs the questions](#a-server), and refuses answers that aren't signed |

`send(message)` sends a message that you made with `dns.query(name, kind)`, for example with other flags. For many questions over one connection, `server.connect()` gives a `Connection` with the same `ask` and `send`, and `close()`.

## Answers and records

A `Message` has `code` (`dns.NoError`, `dns.NXDomain`, `dns.Refused`...), the lists `questions`, `answers`, `authority` and `additional`, and the flags `response`, `authoritative`, `truncated`, `recursion_desired`, `recursion_available`, `authentic` and `checking_disabled`. `answer.of(dns.TypeA)` gives the answers of one kind, and `answer.text()` writes all of it like the program `dig`.

```binx
for record in answer.answers {
  match record.data {
    A(address) -> print(address)
    MX(preference, host) -> print("{preference} {host}")
    _ -> print(record.text())
  }
}
```

A `Record` has a `name`, its `data`, a `ttl` in seconds and a `class`. Two ways to make one:

```binx
dns.Record("www.example.com", dns.A("192.0.2.10"), 300)
dns.record("www.example.com. 300 IN A 192.0.2.10")
```

| Data | |
|---|---|
| `A(address)`, `AAAA(address)` | |
| `CNAME(target)`, `DNAME(target)`, `NS(host)`, `PTR(host)` | |
| `MX(preference, host)`, `SRV(priority, weight, port, host)`, `URI(priority, weight, target)` | |
| `TXT(parts)` | `dns.txt("...")` cuts a long text in parts of 255 bytes |
| `CAA(flags, tag, value)` | |
| `SOA(soa)`, `NAPTR(rule)` | With types of their own: `dns.Soa`, `dns.Naptr` |
| `HTTPS(service)`, `SVCB(service)` | `dns.service(1, ".").port(8443).alpn(["h2"]).hint(["192.0.2.10"])`; also `no_default_alpn()`, `ech(bytes)`, `path(text)`, `need(keys)`, `with(key, bytes)`. To read: `protocols()`, `port_number()`, `hints()`, `ech_config()`, `doh_path()`, `needed()`, `param(key)` |
| `TLSA(...)`, `SMIMEA(...)` | `dns.tlsa(certificate, dns.DaneServer, dns.PublicKey, dns.MatchesSha256)` makes one, and `dns.tlsa_matches(data, certificate)` compares |
| `SSHFP(algorithm, kind, print)` | |
| `DS`, `CDS`, `DNSKEY`, `CDNSKEY`, `RRSIG`, `NSEC`, `NSEC3`, `NSEC3PARAM`, `TSIG` | With types of their own: `dns.Ds`, `dns.Dnskey`, `dns.Rrsig`, `dns.Nsec3`, `dns.Nsec3Param`, `dns.Tsig` |
| `Fields(kind, fields)` | The rarer kinds (LOC, HINFO, CERT, NID...), as the texts of a zone file |
| `Other(number, bytes)`, `Empty(number)` | A kind without a name here, and a record without data, as updates have them |

`dns.data(dns.TypeLOC, "45 30 0 N 73 34 0 W 30m")` makes the data of any kind from its text. The kinds are an enum, so your editor lists them: `dns.TypeA`, `dns.Kind.from("AAAA")`, `dns.Kind.all()`.

**EDNS.** What client and server say about themselves is in `message.edns`, a `dns.Edns` with `size`, `dnssec`, `version`, `flags` and `options`. It has `with_subnet("203.0.113.0/24")`, `with_reason(dns.Blocked, "not at work")`, `with_padding(128)`, and `with(kind, bytes)` or `with_number(number, bytes)` for any other option. To read: `subnet()`, `cookie()`, `reasons()`, `option(kind)`.

## Names

Names are texts. The package writes them with the last dot, `example.com.`, and takes them without it too. A `.` or another awkward byte inside a label is written `\.` or `\032`, as in zone files. Names with accents have to be in their ASCII form (`xn--caf-dma.example`): the package [`idna`](https://github.com/binx-packages/idna) makes it.

| Function | For example |
|---|---|
| `dns.full_name("Example.com")` | `Example.com.`, or `Invalid` when it can't be a name |
| `dns.is_name(text)` | |
| `dns.labels("www.example.com.")` | `["www", "example", "com"]` |
| `dns.parent("www.example.com.")` | `example.com.` |
| `dns.same_name("a.example", "A.example.")` | `true` |
| `dns.is_under("www.example.com", "example.com")` | `true` |
| `dns.common_labels(a, b)` | How many labels two names share at the end |
| `dns.compare_names(a, b)` | -1, 0 or 1, in the order of DNSSEC |
| `dns.reverse_name("192.0.2.10")` | `10.2.0.192.in-addr.arpa.` |
| `dns.tlsa_name(443, "tcp", "example.com")` | `_443._tcp.example.com.` |
| `dns.smimea_name(mail)`, `dns.openpgp_name(mail)` | Where the keys of a mail address are |

## Zones

A zone is all the records of a domain. This is its file, `montreal.zone`:

```
$ORIGIN cafe-montreal.example.
$TTL 3600
@       IN SOA   ns1 hostmaster 2026122801 7200 3600 1209600 300
        IN NS    ns1
        IN MX    10 mail
ns1     IN A     192.0.2.1
mail    IN A     192.0.2.25
www     IN A     192.0.2.80
shop    IN CNAME www
```

```binx
let zone = dns.read_zone(fs.read("montreal.zone")?)

zone.find("www.cafe-montreal.example", dns.TypeA)   // its records
zone.change(
  [dns.record("www.cafe-montreal.example. 3600 IN A 192.0.2.80")],
  [dns.record("www.cafe-montreal.example. 3600 IN A 192.0.2.90")],
)                                                   // 2026122802, the new serial number
fs.write("montreal.zone", zone.text())
```

| Function | What it does |
|---|---|
| `dns.read_zone(text)`, `dns.read_zone_with(text, options)` | The zone of a file |
| `dns.zone_of(records)` | The zone of records |
| `dns.read_records(text, options)` | Only the records, in the order of the file |
| `origin`, `soa()`, `serial()`, `names()`, `records()`, `text()` | What it has. `text()` is a zone file again |
| `has(name)`, `at(name)`, `find(name, kind)` | A name, all its records, those of one kind |
| `change(removed, added)` | Does all of it, or nothing when a record can't be there, raises the serial number once, and gives the new one |
| `add(record)`, `remove(record)`, `remove_kind(name, kind)`, `remove_name(name)` | One change, without touching the serial number |
| `replace(records)` | Everything anew |
| `answer(message)` | What a server says to a question: records, aliases, names from a `*`, parts that others look after, or that there's nothing |
| `changes_since(serial)` | The last 100 changes, step by step, or `none` when they aren't known any more. `follow(change)` does one of them |
| `sign(keys, options)`, `unsign()` | [DNSSEC](#signing-and-checking-dnssec) |

The copies of a `Zone` in your program are one zone: what one process changes, the others see.

`dns.ZoneOptions(...)`:

| Setting | Default | What it does |
|---|---|---|
| `origin`, `ttl` | `"."`, 3600 | What counts before the file says `$ORIGIN` or `$TTL` |
| `include` | none | Gives the text of a file that `$INCLUDE` names: `fn(path) => fs.read(path)`. Without it `$INCLUDE` is refused, because a stranger's file could name any other |
| `max_depth` | 7 | How deep files may include files |
| `max_records` | 1,000,000 | The most records. 0: any number |
| `max_generated` | 65,536 | The most that one `$GENERATE` line may make |

## A server

```binx
import dns
import fs

fn main() -> ! {
  let zone = dns.read_zone(fs.read("montreal.zone")?)
  let key = dns.key("transfer.cafe-montreal.example", "bW9udHJlYWwgYW5kIHF1ZWJlYyBjaXR5", dns.HmacSha256)

  var names = dns.authority([zone])
  names.transfer_keys = [key.name]

  let running = dns.serve(dns.Server(port: 5300, keys: [key]), names.answer)
  running.wait()
}
```

`dns.authority(zones)` answers from zones. `put(zone)` and `remove(origin)` change which ones while it runs. Its settings:

| Setting | Default | What it does |
|---|---|---|
| `transfer_keys` | `[]`: nobody | The names of the keys whose holder may copy a whole zone. `["*"]` is anybody |
| `update_keys` | `[]`: nobody | The same, for changing a zone |
| `notified` | none | A function that gets a zone's name when its main server says that it changed |

The second argument of `dns.serve` is any function from a `dns.Request` to a `dns.Message!`. So a server can answer with what it likes:

```binx
fn answer(r: dns.Request) -> dns.Message! {
  let question = r.message.questions[0]
  if dns.is_under(question.name, "ads.example") {
    return r.message.reply(dns.NXDomain)
  }
  upstream.send(r.message)    // a dns.Client
}
```

A `Request` has the `message`, the `protocol`, the `client`'s address and the name of the `key` that signed it, already checked. When the function fails, the client hears `SERVFAIL`. Over UDP anybody can write another's address on a question, so who may do what goes by key, not by address.

`dns.Server(...)`:

| Setting | Default | What it does |
|---|---|---|
| `address` | every one | `"127.0.0.1"` for this computer only |
| `port` | 53, or 853 with a certificate | -1: any free one, for tests; `running.port` says which |
| `cert`, `cert_key` | none | PEM files. With them it speaks TLS. For both, start two servers with the same function |
| `keys` | `[]` | The keys that questions may be signed with |
| `size` | 1232 | The largest answer over UDP. Longer ones are cut, and asked for again over TCP |
| `direct` | `false` | For a function that answers from memory, as `names.answer` does: over UDP it runs in the process that reads, which gives more answers a second. One that waits, for a database or another server, makes everybody wait |
| `max_questions` | 10,000 | How many are answered at once. More are dropped |
| `max_connections`, `idle` | 1000, 10,000 | How many connections, and how many milliseconds one may be silent |

`running.stop()` ends it. Below port 1024 a program needs the system's permission.

**Over HTTPS** it's a page of your web server, which `http.serve_tls(443, "cert.pem", "key.pem", pages.answer)` starts:

```binx
let pages = http.routes()
  .get('/dns-query', fn(r) => dns.answer_http(r, dns.Server(), names.answer))
  .post('/dns-query', fn(r) => dns.answer_http(r, dns.Server(), names.answer))
```

**Shared keys (TSIG).** `dns.key(name, secret, algorithm)` takes the secret in base64, as `tsig-keygen` writes it. Take `dns.HmacSha256`; `HmacSha384`, `HmacSha512`, `HmacSha1` and `HmacMd5` are there for the other side. `fudge` (300) is how many seconds the two clocks may differ. For messages that you send yourself, `dns.Session(key)` has `sign` and `check`.

## Copies of a zone, and changes from far

```binx
let main = dns.Client("192.0.2.1", key: key)

let copy = dns.copy_of("cafe-montreal.example", main)    // the whole zone
copy.refresh(main)                                       // only what changed; true when something did
```

| On a client | What it does |
|---|---|
| `transfer(zone)` | All its records (AXFR) |
| `changes(zone, serial)` | `Same`, `Steps(changes)` or `Whole(records)` (IXFR) |
| `notify(zone)` | Tells the server that the zone changed |

A second server that keeps up: its `authority` has the copy, and `notified` calls `copy.refresh(main)`.

An update changes a zone of another server, all or nothing, and only when its conditions are met:

```binx
let update = dns.update("cafe-montreal.example")
  .if_missing("terrasse.cafe-montreal.example")
  .add(dns.record("terrasse.cafe-montreal.example. 300 IN A 192.0.2.82")?)

let answer = main.send(update.message()?)    // dns.NoError, or dns.YXDomain when it was there
```

It has `if_name`, `if_missing`, `if_kind`, `if_missing_kind` and `if_records` for the conditions, and `add`, `remove`, `remove_kind` and `remove_name` for the changes.

## Signing and checking (DNSSEC)

A resolver with `dnssec` asks for the keys on the way from the root to a name, and checks every signature itself:

```binx
var names = dns.system_resolver()
names.dnssec = true
let answer = names.ask("example.com", dns.TypeA)
print(answer.authentic)    // true: signed all the way. false: its zone isn't signed
```

An answer whose signature is wrong, too old or missing is refused as `Unavailable`, with `(DNSSEC)` in the message.

To sign a zone of yours:

```binx
let key = dns.new_key("cafe-montreal.example", dns.EcdsaP256, dns.SignsZone)
zone.sign([key], dns.SignOptions(days: 14))

print(key.ds(dns.Sha256, 3600).text())    // give this to who looks after the name above
```

Sign again after each change, and before the days are over: nothing does it by itself.

| `dns.SignOptions` | Default | |
|---|---|---|
| `days`, `starts` | 30, an hour ago | How long signatures count, and from when, in seconds since 1970 |
| `nsec3` | `false` | Hides the names of the zone behind hashes |
| `salt`, `iterations`, `opt_out` | none, 0, `false` | For `nsec3`. The advice today is to leave them so |
| `key_ttl` | 3600 | The seconds of the DNSKEY records |

- Algorithms: `dns.EcdsaP256` (the one to take), `EcdsaP384`, `Ed25519`, `RsaSha256` and `RsaSha512`. `dns.new_rsa_key(zone, algorithm, role, bits)` for another size than 2048.
- Roles: with one key, `dns.SignsZone`. With two, `dns.SignsKeys` for the key that the zone above knows, and `dns.SignsZone` for the one that signs the records.
- Keys in files: `key.record(3600).text()` and `key.private_text()` are the two files of BIND's `dnssec-keygen`, and `dns.read_key(public, private)` reads them.
- By hand: `key.sign(records, starts, expires)`, `dns.check_signature(signature, key, records, at)`, `dns.key_tag(key)`, `dns.ds_of(zone, key, digest)`, `dns.nsec3_hash(name, salt, iterations)`.

## Bytes

`dns.read(bytes)` and `message.write()` turn a message to and from its bytes. `dns.read_exact(bytes)` refuses bytes after the end. `write()` points to names that are already there, which makes messages short, and fails above 65,535 bytes.

Names and texts can have any byte. Those that aren't ASCII are written `\200` in names and texts, so nothing is lost and nothing has to be UTF-8.

## When something is wrong

| What | The failure |
|---|---|
| No such name, no such record | `NotFound`: ``there's no name nothing.example.test.`` |
| Nobody answers | `Unavailable`, with the server and why |
| A signature that isn't right | `Unavailable`, with `(DNSSEC)` |
| A server that doesn't give its zone, or take a notice | `Forbidden` |
| A message that isn't signed right (TSIG) | `Unauthorized` |
| Bytes or texts that can't be | `Invalid`: ``line 3: "2001:db8::1" isn't an IPv4 address``. `e.fields["line"]` has the line |

## Hostile messages and files

What a stranger sends can't take the memory or the processor. Tests do each of these on purpose, with a limit of time and memory:

- **Names that point at each other.** A pointer in a message only leads back, and a name has at most 255 bytes.
- **Messages that say they hold 65,535 records.** Nothing is set aside for what a message only promises.
- **Aliases without an end.** A resolver follows 16, then says so. A server too.
- **Forged answers.** The id, the port and the question have to fit. After 20 answers that don't, the client asks over TCP.
- **Signatures by the thousand.** A resolver checks at most 120 of them and asks at most 80 questions for one answer. A zone with more than 100 rounds of NSEC3 counts as not signed.
- **Enormous zones.** `max_records` and `max_generated`. A copy of a zone from another server has no such limit: take copies only from servers that you trust.
- **Many questions.** `max_questions` and `max_connections`.
- **Bytes and files damaged at random.** They are refused, or read, written, and read the same again: over a million messages and a million zone files in the last long run.

## Compared with Go and Rust

With [miekg/dns](https://github.com/miekg/dns) 1.1.74, and [hickory-dns](https://github.com/hickory-dns/hickory-dns) 0.26.4 (its proto, net, resolver and server crates).

| | dns (BinX) | miekg/dns | hickory-dns |
|---|---|---|---|
| Kinds with a name | 97 | 80 | 40 |
| Unknown kinds kept | yes | yes | yes |
| EDNS options | yes | yes | yes |
| UDP, TCP, TLS | yes | yes | yes |
| HTTPS | HTTP/1.1 | no | HTTP/2 and HTTP/3 |
| QUIC | no | no | yes |
| Cut answers again over TCP | yes | you do it | yes |
| Resolver with a cache | yes | no | yes |
| `resolv.conf` and `hosts` | yes | `resolv.conf` | yes |
| Asks from the root on by itself (recursor) | no | no | yes |
| Checks DNSSEC from the root on | yes | no, one signature at a time | yes |
| Signs whole zones | NSEC, NSEC3, opt-out | no, one set at a time | NSEC, NSEC3, opt-out |
| RSASHA1 | no | yes | checks it |
| Zone files, `$INCLUDE` | yes | yes | yes |
| `$GENERATE` | yes | yes | no |
| Server that answers from zones | yes | you write it | yes |
| AXFR | client, server | client, server | client, server |
| IXFR | client, server | client; the server's part is yours | client |
| NOTIFY | client, server | messages | client |
| Updates | client, server | messages | client, server |
| Shared keys (TSIG) | yes | yes | yes |
| SIG(0) | no | yes | no |
| Multicast (mDNS) | no | no | yes |

## Speed

The time for one message, or for one record of a zone file, in nanoseconds; less is better. The best of 5 turns, on an Apple M1 with 16 GB that other programs were also using (load about 6), with BinX 0.1.0, Go 1.26 and Rust 1.100.1:

| | dns (BinX) | with `--unchecked` | miekg/dns | hickory-proto |
|---|---|---|---|---|
| Read a question | 318 | 298 | 232 | **148** |
| Write a question | 269 | 264 | **253** | 343 |
| Read an answer with 4 addresses | 655 | 630 | 775 | **389** |
| Write it | 471 | 453 | **394** | 688 |
| Read a larger answer | 1149 | 1067 | 1036 | **657** |
| Write it | 1432 | 1367 | **866** | 1200 |
| Read a zone file, for each record | 693 | **666** | 788 | 1440 |

So it reads short answers and zones faster than Go, and is slower with the other messages: up to 1.4 times for a question, and 1.7 times when it writes a larger answer. hickory reads fastest, partly because it keeps names as bytes, where this package makes the text.

A server, asked by the same program (`bench/serve.sh`), in answers a second:

| On Linux | dns (BinX) | with `direct` | miekg/dns (Go) | hickory-server (Rust) |
|---|---|---|---|---|
| UDP, 1 client that waits for each answer | 90,400 | 112,200 | 76,900 | **116,800** |
| UDP, 50 clients | 219,600 | **247,000** | 169,800 | 225,500 |
| TCP, 1 client | 110,400 | **112,100** | 92,800 | 31,700 |
| TCP, 50 clients | 312,500 | 294,200 | 313,100 | **319,500** |

| On a Mac | dns (BinX) | with `direct` | miekg/dns (Go) | hickory-server (Rust) |
|---|---|---|---|---|
| UDP, 1 client that waits for each answer | 28,700 | **31,300** | 26,600 | 29,600 |
| UDP, 50 clients | 69,100 | 89,600 | 87,900 | **106,600** |
| TCP, 1 client | **30,000** | 29,200 | 29,700 | 28,000 |
| TCP, 50 clients | 104,200 | **105,600** | 96,700 | 97,100 |

The average of two turns, and one turn differs from the next by up to 15%: take a difference below that as none. Linux is a container on the same computer. On a Mac the cores stand in line for the one UDP socket, inside the system: there it gives a quarter fewer answers than with `direct`. `direct` is for a function that answers from memory, as Go's does here. Without it each question has a process of its own, so that one that waits for a database holds nobody up.

`bench/run.sh` and `bench/serve.sh` run them again.

## How it works

`messages/` has the questions, records and what they say; `wire/` turns them to bytes and back; `texts/` writes them; `zones/`, `signing/`, `asking/` and `answering/` are what their names say.

Reading goes once over the bytes. Each name is checked and turned to text once, and the names that point to it take that text. Writing keeps a table of the names that it wrote, for the next ones to point to.

## Limits

What this package doesn't do, and why:

- **TLS on one address offers no ALPN.** BinX's `tls` takes either an address or protocols. With `address: ""` it offers `dot`. Clients don't need it.
- **HTTPS is HTTP/1.1.** BinX's `http` has no HTTP/2 for ordinary requests. Most public servers take both; BIND, and some public ones, take HTTP/2 only.
- **No DNS over QUIC or HTTP/3**: BinX has neither.
- **It asks servers that ask for it.** Going from the root to a name by itself, as Unbound does, isn't here: give it a server that does.
- **RSASHA1 and Ed448 signatures** can't be checked: BinX's `crypto` doesn't have them. A zone with only those counts as not signed. RSASHA1 is on its way out.
- **SIG(0)**, messages signed with a key pair: use TSIG.
- **Signing again by itself.** After a change of a signed zone, call `sign`. Until then the new records have no signatures. An update from far doesn't sign either.
- **A transfer comes as one list**, not record by record: the whole zone is in memory.
- **A question whose handler stops with a panic** gets no answer. A handler that fails does (`SERVFAIL`).
- **Names with accents** go through `idna` first.

## Tests

```sh
./test.sh
```

It runs every line of the package (100% is required), with:

- 1,200 messages, 2,400 damaged ones and 4,000 lines of zone files that `tools/go` made with Go's library, and what it made of each;
- 4,060 answers of a real BIND to questions about two signed zones, compared record by record, and its keys, signatures and zones;
- servers on this computer that lie, stop in the middle, or never end;
- this README's examples.

`interop/run.sh` starts a real BIND in Docker: each copies the other's zones, updates and notices go both ways, and BIND checks zones signed here with every algorithm. In the last run all of it was right.

`tools/rust/compare.sh` has hickory-proto read the messages and write them again. 1,198 of the 1,200 said the same; in the two others hickory leaves pointers in a kind that it doesn't know (MINFO). Of the 2,400 damaged ones they agreed on 2,337: it reads 47 with wrong data in kinds that it only knows by number, and refuses 14 that Go and this package read.

## License

[Apache License 2.0](LICENSE). Where the test data comes from is in the [NOTICE](NOTICE).
