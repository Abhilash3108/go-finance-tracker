package main

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// ---------------------------------------------------------------------------
// Rate Limiter — brute-force protection for auth endpoints
// ---------------------------------------------------------------------------

const (
	rateLimitWindow     = 5 * time.Minute // fixed window per IP
	rateLimitMaxTries   = 10              // max attempts per IP per window
	rateLimitMaxEntries = 100_000         // hard cap on tracked IPs (memory guard)
	rateCleanupEvery    = 10 * time.Minute
)

// proxyHopsLegacy keeps the original behaviour: trust the left-most entry of
// X-Forwarded-For. It is only safe when every request really passes through a
// proxy that overwrites the header; set TRUSTED_PROXY_HOPS to opt into strict mode.
const proxyHopsLegacy = -1

type ipEntry struct {
	count     int
	windowEnd time.Time
}

// rateLimiter counts requests per client IP. It is an instance (not package
// state) so each Server owns its own and tests never share counters.
type rateLimiter struct {
	mu        sync.Mutex
	entries   map[string]*ipEntry
	proxyHops int // proxyHopsLegacy, 0 (ignore XFF) or N trusted proxies
}

func newRateLimiter(proxyHops int) *rateLimiter {
	return &rateLimiter{entries: make(map[string]*ipEntry), proxyHops: proxyHops}
}

// startCleanup prunes stale entries until ctx is cancelled, so the map doesn't
// grow unbounded on a free-tier server.
func (l *rateLimiter) startCleanup(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(rateCleanupEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-ticker.C:
				l.mu.Lock()
				l.purgeExpiredLocked(now)
				l.mu.Unlock()
			}
		}
	}()
}

func (l *rateLimiter) purgeExpiredLocked(now time.Time) {
	for ip, e := range l.entries {
		if now.After(e.windowEnd) {
			delete(l.entries, ip)
		}
	}
}

// allow records one attempt from ip and reports whether it is within the limit.
func (l *rateLimiter) allow(ip string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	e, ok := l.entries[ip]
	if !ok || now.After(e.windowEnd) {
		if !ok && len(l.entries) >= rateLimitMaxEntries {
			l.purgeExpiredLocked(now)
			if len(l.entries) >= rateLimitMaxEntries {
				// Table full of live windows: stop tracking new IPs rather than
				// grow without bound (bcrypt cost still throttles guessing).
				return true
			}
		}
		l.entries[ip] = &ipEntry{count: 1, windowEnd: now.Add(rateLimitWindow)}
		return true
	}
	e.count++
	return e.count <= rateLimitMaxTries
}

// clientIP extracts the caller's address. With a proxy in front, the real
// client is the Nth entry from the right of X-Forwarded-For (N = trusted hops);
// entries further left are client-controlled and spoofable.
func (l *rateLimiter) clientIP(r *http.Request) string {
	remote, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remote = r.RemoteAddr
	}
	if l.proxyHops == 0 {
		return remote
	}
	xff := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if strings.TrimSpace(xff) == "" {
		return remote
	}
	parts := strings.Split(xff, ",")
	i := 0 // legacy: left-most
	if l.proxyHops > 0 {
		if i = len(parts) - l.proxyHops; i < 0 {
			i = 0
		}
	}
	if ip := strings.TrimSpace(parts[i]); ip != "" {
		return ip
	}
	return remote
}

// wrap rejects requests from an IP that has exceeded rateLimitMaxTries calls
// within rateLimitWindow. It counts every request (not just failures) so that
// automated credential-stuffing is throttled even before bcrypt runs.
func (l *rateLimiter) wrap(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !l.allow(l.clientIP(r), time.Now()) {
			http.Error(w, "Too many requests — try again later", http.StatusTooManyRequests)
			return
		}
		next(w, r)
	}
}

// ---------------------------------------------------------------------------
// CORS and authentication
// ---------------------------------------------------------------------------

// corsMiddleware stamps CORS headers on every response and handles OPTIONS
// preflight requests. The allowed origin is read from the ALLOWED_ORIGIN env
// var so it is correct in both development and production without a rebuild.
func (s *Server) corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == s.allowedOrigin {
			w.Header().Set("Access-Control-Allow-Origin", origin)
		}
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		w.Header().Set("Access-Control-Expose-Headers", "X-Total-Count, X-Total-Amount")
		w.Header().Set("Vary", "Origin")

		// Preflight — no further processing needed.
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// authMiddleware validates the Bearer token on every protected request and
// injects the numeric user ID into the request context.
func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if !strings.HasPrefix(authHeader, "Bearer ") {
			http.Error(w, "Missing or invalid Authorization header", http.StatusUnauthorized)
			return
		}
		userID, err := s.parseAccessToken(strings.TrimPrefix(authHeader, "Bearer "))
		if err != nil {
			http.Error(w, "Invalid or expired token", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r.WithContext(contextWithUserID(r.Context(), userID)))
	})
}

// keyFunc is the jwt.Keyfunc used by all token parse calls.
func (s *Server) keyFunc(t *jwt.Token) (interface{}, error) {
	if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
		return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
	}
	return s.jwtSecret, nil
}
