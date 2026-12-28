// The Go side of speed.bx, with miekg/dns.
package main

import (
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/miekg/dns"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}

func wires(name string) [][]byte {
	text, err := os.ReadFile("bench/data/" + name + ".hex")
	must(err)
	var out [][]byte
	for _, l := range strings.Fields(string(text)) {
		b, err := hex.DecodeString(l)
		must(err)
		out = append(out, b)
	}
	return out
}

func show(name string, times, each int, work func()) {
	least := time.Hour
	for range 12 {
		start := time.Now()
		for range times {
			work()
		}
		least = min(least, time.Since(start))
	}
	fmt.Printf("%-16s %d ns\n", name, int(least.Nanoseconds())/(times*each))
}

func main() {
	for _, name := range []string{"query", "four", "answers"} {
		all := wires(name)
		var messages []*dns.Msg
		for _, b := range all {
			m := new(dns.Msg)
			must(m.Unpack(b))
			m.Compress = true
			messages = append(messages, m)
		}
		times := 100_000 / len(all)
		show("read "+name, times, len(all), func() {
			for _, b := range all {
				must(new(dns.Msg).Unpack(b))
			}
		})
		show("write "+name, times, len(all), func() {
			for _, m := range messages {
				_, err := m.Pack()
				must(err)
			}
		})
	}
	text, err := os.ReadFile("bench/data/zone.txt")
	must(err)
	show("read zone", 3, 20_000, func() {
		var out []dns.RR
		z := dns.NewZoneParser(strings.NewReader(string(text)), "", "")
		for rr, ok := z.Next(); ok; rr, ok = z.Next() {
			out = append(out, rr)
		}
		must(z.Err())
	})
}
