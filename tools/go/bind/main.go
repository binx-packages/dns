// Asks a BIND server many questions and writes them down with its answers.
package main

import (
	"bufio"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/miekg/dns"
)

type line struct {
	Zone     string `json:"zone"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

var names = []string{
	"", "ns1", "mail", "www", "web", "one", "two", "three", "away", "lost", "star",
	"wild", "x.wild", "a.b.wild", "*.wild", "known.wild", "below.known.wild", "x.alias",
	"alias", "deep.under.many.names", "under.many.names", "many.names", "names", "other.names",
	"montreal", "_tcp", "_xmpp-server._tcp", "_dns.resolver", "resolver", "branch",
	"ns.branch", "host.branch", "none.branch", "office", "ns.office", "x.y.office", "old",
	"www.old", "none.old", "a.www.old", "new", "www.new", "far", "www.far", "long", "naptr",
	"place", "capitals", "CAPITALS", "none", "a.none", "aaa", "zzz", "none.web", "x.mail",
	"nothing", "0", "mmm.many.names",
}

var kinds = []uint16{
	dns.TypeA, dns.TypeAAAA, dns.TypeNS, dns.TypeMX, dns.TypeTXT, dns.TypeSOA, dns.TypeCNAME,
	dns.TypeDS, dns.TypeSRV, dns.TypeDNSKEY, dns.TypeCAA, dns.TypeHTTPS, dns.TypeNSEC,
	dns.TypeDNAME,
}

func main() {
	c := &dns.Client{Net: "tcp", Timeout: 5 * time.Second}
	conn, err := c.Dial(os.Args[1])
	if err != nil {
		panic(err)
	}
	f, err := os.Create(os.Args[2])
	if err != nil {
		panic(err)
	}
	w := bufio.NewWriter(f)
	count := 0
	for _, zone := range []string{"plain", "nsec", "nsec3"} {
		for _, name := range names {
			for _, kind := range kinds {
				for _, signed := range []bool{false, true} {
					if signed && zone == "plain" {
						continue
					}
					full := zone + ".test."
					if name != "" {
						full = name + "." + full
					}
					m := new(dns.Msg)
					m.SetQuestion(full, kind)
					m.Id = uint16(count + 1)
					m.RecursionDesired = false
					m.SetEdns0(4096, signed)
					q, _ := m.Pack()
					r, _, err := c.ExchangeWithConn(m, conn)
					if err != nil {
						panic(fmt.Sprint(full, " ", kind, " ", err))
					}
					// What changes from one time to the next stays out.
					if o := r.IsEdns0(); o != nil {
						o.Option = nil
					}
					r.Compress = true
					a, err := r.Pack()
					if err != nil {
						panic(err)
					}
					b, _ := json.Marshal(line{zone, hex.EncodeToString(q), hex.EncodeToString(a)})
					w.Write(append(b, '\n'))
					count++
				}
			}
		}
	}
	w.Flush()
	fmt.Println(count, "questions")
}
