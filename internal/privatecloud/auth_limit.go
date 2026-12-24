//go:build !android

package privatecloud

import (
	"net"
	"net/netip"
	"sync"
	"time"
)

const (
	loginFreeFailures = 4 // the fifth failure starts locking
	loginBaseLock     = time.Minute
	loginMaxLock      = 24 * time.Hour
	loginForget       = 24 * time.Hour // idle time after which failures are dropped
	loginMaxClients   = 4096
)

type loginClient struct {
	failures int
	until    time.Time
	last     time.Time
	busy     bool
}

// loginLimiter throttles password and code guesses per client address. It is
// memory only and holds at most loginMaxClients entries.
type loginLimiter struct {
	mu      sync.Mutex
	clients map[string]*loginClient
	now     func() time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{clients: make(map[string]*loginClient), now: time.Now}
}

// loginAddr returns an address and its throttling key. IPv6 clients are grouped
// by /64. The admin pages pass the peer itself and ignore forwarding headers
// even from a trusted proxy: behind a container gateway, direct visitors of the
// admin port have the same address as the proxy of the sync port. See
// clientAddr for the sync port.
func loginAddr(remote string) (ip, key string) {
	host, _, err := net.SplitHostPort(remote)
	if err != nil {
		host = remote
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host, host
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return addr.String(), p.String()
	}
	return addr.String(), addr.String()
}

func (c *loginClient) stale(now time.Time) bool {
	ref := c.last
	if c.until.After(ref) {
		ref = c.until
	}
	return !c.busy && now.Sub(ref) > loginForget
}

// locked reports the remaining lock time without reserving an attempt.
func (l *loginLimiter) locked(key string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c := l.clients[key]; c != nil {
		return max(0, c.until.Sub(l.now()))
	}
	return 0
}

// begin reserves the single in-flight attempt allowed for key, so parallel
// requests cannot outrun the failure count. Every successful begin must be
// followed by done or release.
func (l *loginLimiter) begin(key string) (time.Duration, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	c := l.clients[key]
	if c != nil && c.stale(now) {
		*c = loginClient{}
	}
	if c == nil {
		if len(l.clients) >= loginMaxClients && !l.evict(now) {
			return time.Second, false
		}
		c = &loginClient{}
		l.clients[key] = c
	}
	if wait := c.until.Sub(now); wait > 0 {
		return wait, false
	}
	if c.busy {
		return time.Second, false
	}
	c.busy, c.last = true, now
	return 0, true
}

// done records the outcome and returns the lock the failure caused, if any.
func (l *loginLimiter) done(key string, ok bool) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.clients[key]
	if c == nil {
		return 0
	}
	if ok {
		delete(l.clients, key)
		return 0
	}
	now := l.now()
	c.busy, c.last = false, now
	c.failures++
	if c.failures <= loginFreeFailures {
		return 0
	}
	lock := loginMaxLock
	if n := c.failures - loginFreeFailures - 1; n < 20 {
		lock = min(loginBaseLock<<n, loginMaxLock)
	}
	c.until = now.Add(lock)
	return lock
}

// release drops a reservation that never reached verification.
func (l *loginLimiter) release(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if c := l.clients[key]; c != nil {
		c.busy = false
		if c.failures == 0 {
			delete(l.clients, key)
		}
	}
}

// evict frees room: stale entries first, otherwise the least-penalised idle one,
// so that a flood of new addresses does not release heavily locked clients.
func (l *loginLimiter) evict(now time.Time) bool {
	var victim string
	var worst *loginClient
	freed := false
	for k, c := range l.clients {
		if c.stale(now) {
			delete(l.clients, k)
			freed = true
			continue
		}
		if !c.busy && (worst == nil || c.failures < worst.failures || c.failures == worst.failures && c.last.Before(worst.last)) {
			victim, worst = k, c
		}
	}
	if freed {
		return true
	}
	if worst == nil {
		return false
	}
	delete(l.clients, victim)
	return true
}

func (l *loginLimiter) reset() {
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.clients)
}
