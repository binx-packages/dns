// The load of serve.sh: `load serve PORT` is a small server with Go's miekg/dns, and
// `load ask PORT CLIENTS PROTOCOL` asks a server for five seconds and says how many
// answers came, and how long half of them and 99 of 100 took at most.
package main

import (
	"fmt"
	"os"
	"sort"
	"strconv"
	"sync"
	"time"

	"github.com/miekg/dns"
)

func main() {
	address := "127.0.0.1:" + os.Args[2]
	if os.Args[1] == "serve" {
		record, _ := dns.NewRR("www.example.test. 300 IN A 192.0.2.10")
		dns.HandleFunc(".", func(w dns.ResponseWriter, q *dns.Msg) {
			m := new(dns.Msg)
			m.SetReply(q)
			m.Answer = []dns.RR{record}
			w.WriteMsg(m)
		})
		// Without a number, Go's server closes a connection after 128 questions.
		go (&dns.Server{Addr: address, Net: "tcp", MaxTCPQueries: -1}).ListenAndServe()
		panic(dns.ListenAndServe(address, "udp", nil))
	}

	clients, _ := strconv.Atoi(os.Args[3])
	var all []time.Duration
	var lost int
	var lock sync.Mutex
	var group sync.WaitGroup
	end := time.Now().Add(5 * time.Second)
	for range clients {
		group.Add(1)
		go func() {
			defer group.Done()
			c := &dns.Client{Net: os.Args[4], Timeout: time.Second}
			conn, err := c.Dial(address)
			if err != nil {
				panic(err)
			}
			var took []time.Duration
			missed := 0
			for time.Now().Before(end) {
				q := new(dns.Msg)
				q.SetQuestion("www.example.test.", dns.TypeA)
				m, t, err := c.ExchangeWithConn(q, conn)
				if err != nil || len(m.Answer) != 1 {
					missed++
					continue
				}
				took = append(took, t)
			}
			lock.Lock()
			all = append(all, took...)
			lost += missed
			lock.Unlock()
		}()
	}
	group.Wait()
	sort.Slice(all, func(i, j int) bool { return all[i] < all[j] })
	fmt.Printf("%d answers a second, half in %v, 99 of 100 in %v, %d lost\n",
		len(all)/5, all[len(all)/2].Round(time.Microsecond), all[len(all)*99/100].Round(time.Microsecond), lost)
}
