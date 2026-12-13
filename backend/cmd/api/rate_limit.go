package main

import (
	"net"
	"net/http"
	"sync"
	"time"

	"golang.org/x/time/rate"
)

const (
	requestsPerSecond = 3
	requestBurst      = 3
	clientIdleTimeout = time.Minute
)

// client is one IP's token bucket and when it was last used
type client struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// ipRateLimiter holds one bucket per client IP, in process memory
type ipRateLimiter struct {
	mu        sync.Mutex
	clients   map[string]*client
	lastSweep time.Time
}

// clientIP returns the address used to pick the rate-limit bucket:
// X-Real-IP (set by Nginx), else RemoteAddr without its per-connection port
func clientIP(r *http.Request) string {
	if ip := r.Header.Get("X-Real-IP"); ip != "" {
		return ip
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}

	return ip
}

// limiterFor returns the bukcet for ip, creating it on first use
// and occasionally removing idle ones
func (l *ipRateLimiter) limiterFor(ip string) *rate.Limiter {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	if now.Sub(l.lastSweep) >= clientIdleTimeout {
		for key, c := range l.clients {
			if now.Sub(c.lastSeen) >= clientIdleTimeout {
				delete(l.clients, key)
			}
		}
		l.lastSweep = now
	}

	c, ok := l.clients[ip]
	if !ok {
		c = &client{limiter: rate.NewLimiter(requestsPerSecond, requestBurst)}
		l.clients[ip] = c
	}
	c.lastSeen = now

	return c.limiter
}

// rateLimit rejects request from an IP that has emptied its bucket
func rateLimit(next http.Handler) http.Handler {
	limiters := &ipRateLimiter{
		clients:   make(map[string]*client),
		lastSweep: time.Now(),
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// RemoteAddr is "host:port"; the port changes per connection
		ip := clientIP(r)

		if !limiters.limiterFor(ip).Allow() {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, map[string]string{
				"error": "too many requests",
			})
			return
		}

		next.ServeHTTP(w, r)
	})
}
