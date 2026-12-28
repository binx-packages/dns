// Makes tests/data/messages.jsonl, damaged.jsonl and zones.jsonl with Go's DNS library
// (github.com/miekg/dns): what it writes, reads and refuses is what the tests expect.
//
//	cd tools/go && go run . ../../tests/data
package main

import (
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/miekg/dns"
)

var r = rand.New(rand.NewSource(20261228))

func pick(xs ...string) string { return xs[r.Intn(len(xs))] }

var labels = []string{"www", "mail", "ns1", "ns2", "a", "b", "montreal", "laval", "quebec", "_sip", "_tcp", "xn--caf-dma", "very-long-label-of-a-host-in-the-data-center-of-montreal-nr-01", "*", "UPPER", `dot\.ted`, `sp\032ace`, `\200\255`, "0", "at\\@"}

func name() string {
	zone := pick("example.com.", "example.com.", "Example.COM.", "example.org.", "cafe.example.net.", "com.", ".")
	n := r.Intn(4)
	s := ""
	for i := 0; i < n; i++ {
		s += pick(labels...) + "."
	}
	if zone == "." && s != "" {
		return s
	}
	return s + zone
}

func u(bits int) string     { return fmt.Sprint(r.Int63n(1 << bits)) }
func raw(max int) []byte    { b := make([]byte, 1+r.Intn(max)); r.Read(b); return b }
func hexa(max int) string   { return hex.EncodeToString(raw(max)) }
func b64(max int) string    { return base64.StdEncoding.EncodeToString(raw(max)) }
func fixed(n int) string    { b := make([]byte, n); r.Read(b); return hex.EncodeToString(b) }
func v4() string            { return fmt.Sprintf("%d.%d.%d.%d", r.Intn(256), r.Intn(256), r.Intn(256), r.Intn(256)) }
func moment() string        { return fmt.Sprintf("20%02d%02d%02d%02d%02d%02d", r.Intn(80), 1+r.Intn(12), 1+r.Intn(28), r.Intn(24), r.Intn(60), r.Intn(60)) }
func algorithm() string     { return pick("5", "8", "10", "13", "14", "15", "16") }
func v6() string {
	return pick("::", "::1", "2001:db8::1", "fe80::1:2", "2001:db8:0:0:1::", "1:2:3:4:5:6:7:8", "2001:0:0:1:0:0:0:1", "::ffff:192.0.2.1", fmt.Sprintf("%x:%x::%x", r.Intn(65536), r.Intn(65536), r.Intn(65536)))
}
func text() string {
	return `"` + pick("v=spf1 -all", "", "hello world", `quote \" slash \\`, `\000\031\127\255`, "Montr\\195\\169al", ";,()", strings.Repeat("long ", 50)) + `"`
}
func kinds() string {
	s := pick("A", "NS", "SOA MX", "A AAAA RRSIG NSEC", "TXT CAA", "A TYPE1234 TYPE65280")
	return s
}

// One line of a zone for each kind.
func line() string {
	k := pick("A", "A", "AAAA", "NS", "CNAME", "DNAME", "PTR", "MX", "TXT", "SOA", "SRV", "CAA", "URI", "NAPTR", "SVCB", "HTTPS", "TLSA", "SMIMEA", "SSHFP", "DS", "CDS", "DNSKEY", "CDNSKEY", "RRSIG", "NSEC", "NSEC3", "NSEC3PARAM", "MB", "MG", "MR", "MINFO", "HINFO", "RP", "AFSDB", "X25", "ISDN", "RT", "KEY", "PX", "GPOS", "LOC", "EID", "NIMLOC", "KX", "CERT", "APL", "IPSECKEY", "DHCID", "NINFO", "RKEY", "TALINK", "OPENPGPKEY", "CSYNC", "ZONEMD", "SPF", "UID", "GID", "NID", "L32", "L64", "LP", "EUI48", "EUI64", "AVC", "AMTRELAY", "RESINFO", "TA", "DLV", "HIP", "NSAP-PTR", "TYPE4660", "TYPE65280")
	return name() + " " + u(31) + " " + pick("IN", "IN", "IN", "CH") + " " + k + " " + data(k)
}

func data(k string) string {
	switch k {
	case "A":
		return v4()
	case "AAAA":
		return v6()
	case "NS", "CNAME", "DNAME", "PTR", "MB", "MG", "MR", "NSAP-PTR":
		return name()
	case "MX", "AFSDB", "RT", "KX", "LP":
		return u(16) + " " + name()
	case "TXT", "NINFO", "SPF", "AVC", "RESINFO":
		return strings.TrimSpace(strings.Repeat(text()+" ", 1+r.Intn(3)))
	case "SOA":
		return strings.Join([]string{name(), name(), u(32), u(31), u(31), u(31), u(31)}, " ")
	case "SRV":
		return strings.Join([]string{u(16), u(16), u(16), name()}, " ")
	case "CAA":
		return u(8) + " " + pick("issue", "issuewild", "iodef") + " " + pick(`"letsencrypt.org"`, `";"`, `"mailto:security@example.com"`, `"a \"b\" c"`)
	case "URI":
		return u(16) + " " + u(16) + ` "` + pick("https://example.com/a?b=c", "ftp://x") + `"`
	case "NAPTR":
		return strings.Join([]string{u(16), u(16), pick(`"U"`, `"S"`, `""`), pick(`"E2U+sip"`, `"SIP+D2U"`), pick(`""`, `"!^.*$!sip:info@example.com!"`, `"!^(.*)$!\\1!"`), name()}, " ")
	case "SVCB", "HTTPS":
		s := u(16) + " " + name()
		for _, p := range []string{`mandatory="alpn"`, `alpn="h3,h2"`, `no-default-alpn`, `port="8443"`, `ipv4hint="192.0.2.1,192.0.2.2"`, `ech="AEP+DQA="`, `ipv6hint="2001:db8::1"`, `dohpath="/dns-query{?dns}"`, `key667="hello\210qoo"`} {
			if r.Intn(3) == 0 {
				s += " " + p
			}
		}
		return s
	case "TLSA", "SMIMEA":
		return strings.Join([]string{u(8), u(8), u(8), hexa(64)}, " ")
	case "SSHFP":
		return strings.Join([]string{u(8), u(8), hexa(32)}, " ")
	case "DS", "CDS", "TA", "DLV":
		return strings.Join([]string{u(16), algorithm(), u(8), hexa(48)}, " ")
	case "DNSKEY", "CDNSKEY", "KEY", "RKEY":
		return strings.Join([]string{pick("256", "257", "0"), "3", algorithm(), b64(80)}, " ")
	case "RRSIG":
		return strings.Join([]string{pick("A", "MX", "SOA", "TYPE4660"), algorithm(), u(7), u(31), moment(), moment(), u(16), name(), b64(80)}, " ")
	case "NSEC":
		return name() + " " + kinds()
	case "NSEC3":
		return strings.Join([]string{"1", pick("0", "1"), u(8), pick("-", "aabbccdd"), pick("2t7b4g4vsa5smi47k61mv5bv1a22bojr", "p0p1p2p3p4p5p6p7p8p9pap0p1p2p3p4"), kinds()}, " ")
	case "NSEC3PARAM":
		return strings.Join([]string{"1", "0", u(8), pick("-", "aabbccdd")}, " ")
	case "MINFO", "RP", "TALINK":
		return name() + " " + name()
	case "HINFO":
		return text() + " " + text()
	case "X25":
		return "311061700956"
	case "ISDN":
		return `"150862028003217" "004"`
	case "PX":
		return u(16) + " " + name() + " " + name()
	case "GPOS":
		return "-32.6882 116.8652 10.0"
	case "LOC":
		return fmt.Sprintf("%d %d %d.%03d %s %d %d %d.%03d %s %d.%02dm %s %s %s", r.Intn(90), r.Intn(60), r.Intn(60), r.Intn(1000), pick("N", "S"), r.Intn(180), r.Intn(60), r.Intn(60), r.Intn(1000), pick("E", "W"), r.Intn(9000)-100, r.Intn(100), pick("1m", "0.50m", "30m", "9000m"), pick("10000m", "20m"), pick("10m", "0.05m"))
	case "EID", "NIMLOC":
		return hexa(20)
	case "CERT":
		return strings.Join([]string{pick("PKIX", "PGP", "URI", "77"), u(16), pick("RSASHA256", "ED25519", "0"), b64(60)}, " ")
	case "APL":
		return pick("1:192.168.32.0/21 !1:192.168.38.0/28", "1:224.0.0.0/4 2:ff00::/8", "2:2001:db8::/32", "1:0.0.0.0/0")
	case "IPSECKEY":
		return pick("10 1 2 192.0.2.38 ", "10 0 2 . ", "10 3 2 mygateway.example.com. ", "10 2 2 2001:db8:0:8002::2000:1 ") + b64(40)
	case "DHCID", "OPENPGPKEY":
		return b64(60)
	case "CSYNC":
		return u(32) + " " + u(2) + " " + kinds()
	case "ZONEMD":
		return strings.Join([]string{u(32), "1", "1", fixed(48)}, " ")
	case "UID", "GID":
		return u(32)
	case "NID", "L64":
		return u(16) + " 0014:4fff:ff20:ee64"
	case "L32":
		return u(16) + " " + v4()
	case "EUI48":
		return "00-00-5e-00-53-2a"
	case "EUI64":
		return "00-00-5e-ef-10-00-00-2a"
	case "AMTRELAY":
		return pick("10 0 1 203.0.113.15", "10 0 2 2001:db8::15", "128 0 3 amtrelays.example.com.", "10 0 0 .")
	case "HIP":
		return "2 200100107B1A74DF365639CC39F1D578 " + b64(60) + " " + name()
	}
	b := raw(20)
	return fmt.Sprintf(`\# %d %x`, len(b), b)
}

// Go's text of a record, with the few things this package writes another way.
func shown(rr dns.RR) string {
	s := rr.String()
	h := rr.Header().String()
	if x, ok := rr.(*dns.RFC3597); ok {
		return h + fmt.Sprintf(`\# %d %s`, len(x.Rdata)/2, x.Rdata)
	}
	d := strings.TrimPrefix(s, h)
	switch x := rr.(type) {
	case *dns.X25:
		d = `"` + x.PSDNAddress + `"`
	case *dns.GPOS:
		d = fmt.Sprintf("%q %q %q", x.Longitude, x.Latitude, x.Altitude)
	}
	return h + d
}

// Lines that Go's library reads in a way of its own: a \ before one or two digits, an
// NSEC3 hash whose length it doesn't count, a ( that nothing closes, a quote or an L64
// without what it wants before it, GPOS that it checks for numbers, and AMTRELAY with
// its first bit, whose relay it forgets.
var odd = regexp.MustCompile(`\\\d(\D|$|\d(\D|$))|NSEC3 |[()]|\S"[^" ]|"\S|L64|NID|GPOS|AMTRELAY|LOC|TYP\\|\$`)

func strange(l string) bool { return odd.MatchString(l) }

func record() dns.RR {
	for {
		l := line()
		rr, err := dns.NewRR(l)
		if err != nil {
			fmt.Fprintln(os.Stderr, l, err)
			continue
		}
		return rr
	}
}

type message struct {
	Wire    string   `json:"wire"`
	Plain   string   `json:"plain"`
	Records []string `json:"records"`
}

type verdict struct {
	Wire string `json:"wire"`
	Good bool   `json:"good"`
}

type zone struct {
	Text string `json:"text"`
	Good bool   `json:"good"`
	Wire string `json:"wire"`
}

func save(dir, file string, items []any) {
	f, err := os.Create(filepath.Join(dir, file))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	e := json.NewEncoder(f)
	e.SetEscapeHTML(false)
	for _, i := range items {
		if err := e.Encode(i); err != nil {
			panic(err)
		}
	}
}

func build() *dns.Msg {
	m := new(dns.Msg)
	m.Id = uint16(r.Intn(65536))
	m.Response = r.Intn(3) > 0
	m.Opcode = []int{0, 0, 0, 4, 5}[r.Intn(5)]
	m.Authoritative = r.Intn(2) == 0
	m.Truncated = r.Intn(9) == 0
	m.RecursionDesired = r.Intn(2) == 0
	m.RecursionAvailable = r.Intn(2) == 0
	m.AuthenticatedData = r.Intn(4) == 0
	m.CheckingDisabled = r.Intn(4) == 0
	m.Rcode = []int{0, 0, 0, 2, 3, 5}[r.Intn(6)]
	m.Compress = true
	for i := r.Intn(2); i >= 0; i-- {
		m.Question = append(m.Question, dns.Question{Name: name(), Qtype: []uint16{1, 28, 15, 255, 4660}[r.Intn(5)], Qclass: 1})
	}
	for i := r.Intn(5); i > 0; i-- {
		m.Answer = append(m.Answer, record())
	}
	for i := r.Intn(3); i > 0; i-- {
		m.Ns = append(m.Ns, record())
	}
	for i := r.Intn(3); i > 0; i-- {
		m.Extra = append(m.Extra, record())
	}
	if r.Intn(2) == 0 {
		o := new(dns.OPT)
		o.Hdr.Name, o.Hdr.Rrtype = ".", dns.TypeOPT
		o.SetUDPSize(uint16(512 + r.Intn(4000)))
		if r.Intn(2) == 0 {
			o.SetDo()
		}
		if r.Intn(2) == 0 {
			o.Option = append(o.Option, &dns.EDNS0_COOKIE{Code: dns.EDNS0COOKIE, Cookie: fixed(8)})
		}
		if r.Intn(3) == 0 {
			o.Option = append(o.Option, &dns.EDNS0_LOCAL{Code: 65001, Data: raw(10)})
		}
		if r.Intn(5) == 0 {
			m.Rcode = dns.RcodeBadVers
		}
		m.Extra = append(m.Extra, o)
	}
	return m
}

func main() {
	dir := os.Args[1]
	var messages, damaged, zones []any
	for len(messages) < 1200 {
		m := build()
		wire, err := m.Pack()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			continue
		}
		m.Compress = false
		plain, _ := m.Pack()
		back := new(dns.Msg)
		if err := back.Unpack(wire); err != nil {
			fmt.Fprintln(os.Stderr, "back:", err)
			continue
		}
		records := []string{}
		for _, part := range [][]dns.RR{back.Answer, back.Ns, back.Extra} {
			for _, rr := range part {
				if rr.Header().Rrtype != dns.TypeOPT {
					records = append(records, shown(rr))
				}
			}
		}
		messages = append(messages, message{hex.EncodeToString(wire), hex.EncodeToString(plain), records})

		// The same with a few bytes changed, or cut short.
		if len(damaged) < 2400 {
			for i := 0; i < 2; i++ {
				bad := append([]byte{}, wire...)
				for j := r.Intn(3); j >= 0; j-- {
					bad[r.Intn(len(bad))] = byte(r.Intn(256))
				}
				if r.Intn(4) == 0 {
					bad = bad[:r.Intn(len(bad))]
				}
				damaged = append(damaged, verdict{hex.EncodeToString(bad), new(dns.Msg).Unpack(bad) == nil})
			}
		}
	}
	for len(zones) < 4000 {
		l := line()
		if r.Intn(3) == 0 {
			b := []byte(l)
			for j := r.Intn(3); j >= 0; j-- {
				i := r.Intn(len(b))
				switch r.Intn(3) {
				case 0:
					b[i] = `0aZ. -"\();@$`[r.Intn(13)]
				case 1:
					b = append(b[:i], b[i+1:]...)
				default:
					b = append(b[:i+1], b[i:]...)
				}
			}
			l = string(b)
			if strange(l) {
				continue
			}
		}
		z := zone{Text: l}
		rr, err := dns.NewRR(l)
		if err == nil && rr != nil {
			buf := make([]byte, 70000)
			if n, err := dns.PackRR(rr, buf, 0, nil, false); err == nil {
				z.Good, z.Wire = true, hex.EncodeToString(buf[:n])
			}
		}
		zones = append(zones, z)
	}
	save(dir, "messages.jsonl", messages)
	save(dir, "damaged.jsonl", damaged)
	save(dir, "zones.jsonl", zones)
}
