//go:build !android

package privatecloud

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// Password failures within five minutes, see loginAttempt.
const (
	loginPairFailures = 5  // one address, one name: locked
	loginAddrFailures = 20 // one address, any name: locked
	loginNameFailures = 10 // one name, any address: slowed down

	// A slowed name gets one attempt per interval. Waiting for that, for the
	// slot and for the check itself must fit the 15 seconds of a request.
	loginGateInterval = 4 * time.Second
	loginGateWait     = 8 * time.Second

	familiarAddrMax = 1024
	familiarAddrAge = 7 * 24 * time.Hour
)

// trustedProxies are the peers whose X-Forwarded-For is believed.
type trustedProxies struct {
	nets             []netip.Prefix
	ignored, missing sync.Once // one log line each
}

// ValidateTrustedProxies checks a comma-separated list of trusted proxy IPs or
// CIDRs using the same rules as the sync server.
func ValidateTrustedProxies(text string) error {
	_, err := parseTrustedProxies(text)
	return err
}

func parseTrustedProxies(text string) ([]netip.Prefix, error) {
	var nets []netip.Prefix
	for field := range strings.SplitSeq(text, ",") {
		field = strings.TrimSpace(field)
		if field == "" {
			continue
		}
		p, err := netip.ParsePrefix(field)
		if err != nil {
			addr, err := netip.ParseAddr(field)
			if err != nil || addr.Zone() != "" {
				return nil, errors.New("可信代理须为 IP 地址或 CIDR，多个用逗号分隔: " + field)
			}
			addr = addr.Unmap()
			p = netip.PrefixFrom(addr, addr.BitLen())
		}
		if p.Bits() == 0 {
			return nil, errors.New("可信代理不能包含所有地址，请只填代理自己的地址")
		}
		nets = append(nets, p.Masked())
	}
	return nets, nil
}

func (t *trustedProxies) trusts(ip string) bool {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return false
	}
	for _, p := range t.nets {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

// clientAddr returns the throttling key of the client behind the sync port.
// The port speaks plain HTTP, so its peer is normally a proxy that all clients
// share. vouched reports that a trusted proxy named the client; otherwise key
// is the peer, which must not be locked as a whole.
//
// Proxies append the address they see, so the list is read from its end and
// only as far as trusted proxies wrote it. What a client sent comes before that.
func (s *Server) clientAddr(r *http.Request) (key string, vouched bool) {
	ip, key := loginAddr(r.RemoteAddr)
	list := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if !s.proxies.trusts(ip) {
		if list != "" {
			s.proxies.ignored.Do(func() {
				s.logf("WARN X-Forwarded-For ignored: its sender is not listed in -trusted-proxies, so login failures cannot be told apart by address")
			})
		}
		return key, false
	}
	hops := strings.Split(list, ",")
	for i := len(hops) - 1; i >= 0; i-- {
		hop := strings.TrimSpace(hops[i])
		if strings.HasSuffix(hop, "]") {
			hop = strings.Trim(hop, "[]")
		}
		hop, hopKey := loginAddr(hop)
		if _, err := netip.ParseAddr(hop); err != nil {
			break
		}
		if !s.proxies.trusts(hop) {
			return hopKey, true
		}
	}
	s.proxies.missing.Do(func() {
		s.logf("WARN a trusted proxy sent no client address in X-Forwarded-For, so login failures cannot be told apart by address")
	})
	return key, false
}

// loginGate spaces out attempts at a name under attack. It refuses only when
// the wait would outlast the request.
type loginGate struct {
	mu    sync.Mutex
	names map[string]*loginLine
}

type loginLine struct {
	next    time.Time
	waiting map[string]bool // one place per address
}

func (g *loginGate) enter(ctx context.Context, name, key string) error {
	now := time.Now()
	g.mu.Lock()
	line := g.names[name]
	if line == nil {
		if len(g.names) >= accountFloodNames {
			for k, l := range g.names {
				if len(l.waiting) == 0 && l.next.Before(now) {
					delete(g.names, k)
				}
			}
		}
		if len(g.names) >= accountFloodNames {
			g.mu.Unlock()
			return ErrServerBusy
		}
		if g.names == nil {
			g.names = make(map[string]*loginLine)
		}
		line = &loginLine{waiting: make(map[string]bool)}
		g.names[name] = line
	}
	wait := max(0, line.next.Sub(now))
	if wait > loginGateWait || line.waiting[key] {
		g.mu.Unlock()
		return ErrServerBusy
	}
	line.next = now.Add(wait + loginGateInterval)
	line.waiting[key] = true
	g.mu.Unlock()

	timer := time.NewTimer(wait)
	defer timer.Stop()
	var err error
	select {
	case <-timer.C:
	case <-ctx.Done():
		err = ErrServerBusy
	}
	g.mu.Lock()
	delete(line.waiting, key)
	g.mu.Unlock()
	return err
}

// familiarAddrs remembers where members have recently synced or signed in from,
// so that strangers attacking a name do not slow down its owner. Memory only.
type familiarEntry struct {
	at  time.Time
	seq uint64
}

type familiarAddrs struct {
	mu   sync.Mutex
	seq  uint64
	seen map[string]familiarEntry
}

func (f *familiarAddrs) add(owner, key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seen == nil {
		f.seen = make(map[string]familiarEntry)
	}
	id := owner + " " + key
	if _, ok := f.seen[id]; !ok && len(f.seen) >= familiarAddrMax {
		var oldest string
		var oldEntry familiarEntry
		for k, e := range f.seen {
			if oldest == "" || e.at.Before(oldEntry.at) || (e.at.Equal(oldEntry.at) && e.seq < oldEntry.seq) {
				oldest = k
				oldEntry = e
			}
		}
		delete(f.seen, oldest)
	}
	f.seq++
	f.seen[id] = familiarEntry{at: time.Now(), seq: f.seq}
}

func (f *familiarAddrs) has(owner, key string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.seen[owner+" "+key]
	return ok && time.Since(e.at) < familiarAddrAge
}
