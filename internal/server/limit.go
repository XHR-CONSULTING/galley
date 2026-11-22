package server

import (
	"net"
	"net/http"
	"sync"
	"time"
)

const (
	// Failed sign-ins allowed per client address and per minute. Behind a
	// reverse proxy every client shares the proxy's address: this then bounds
	// the whole instance, which is still plenty for people typing keys.
	maxFailedLogins = 20
	loginWindow     = time.Minute
	// Sign-ins checked at once, each one listing the keys of every cluster.
	maxConcurrentLogins = 4
)

type loginLimiter struct {
	mu       sync.Mutex
	failures map[string][]time.Time // client address -> recent failures
	slots    chan struct{}
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{failures: map[string][]time.Time{}, slots: make(chan struct{}, maxConcurrentLogins)}
}

func clientAddr(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// recent returns the failures of addr within the window; the caller holds mu.
func (l *loginLimiter) recent(addr string, now time.Time) []time.Time {
	kept := l.failures[addr][:0]
	for _, t := range l.failures[addr] {
		if now.Sub(t) < loginWindow {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.failures, addr)
		return nil
	}
	l.failures[addr] = kept
	return kept
}

// allow reports whether a sign-in from r may be checked now.
func (l *loginLimiter) allow(r *http.Request) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(clientAddr(r), time.Now())) < maxFailedLogins
}

// wait takes one of the sign-in slots, false when the client gave up first.
// The caller calls done afterwards.
func (l *loginLimiter) wait(r *http.Request) bool {
	select {
	case l.slots <- struct{}{}:
		return true
	case <-r.Context().Done():
		return false
	}
}

func (l *loginLimiter) done() { <-l.slots }

func (l *loginLimiter) failed(r *http.Request) {
	l.mu.Lock()
	defer l.mu.Unlock()
	addr := clientAddr(r)
	l.failures[addr] = append(l.recent(addr, time.Now()), time.Now())
}
