package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func main() {
	// Load required config from environment.
	dbURL := mustEnv("DB_URL")
	jwtSecret := []byte(mustEnv("JWT_SECRET"))
	allowedOrigin := mustEnv("ALLOWED_ORIGIN")

	// Connect to Postgres and run pending migrations.
	db := initDB(dbURL)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	// Rate limiter for the auth endpoints; its background pruner stops with ctx.
	limiter := newRateLimiter(trustedProxyHops())
	limiter.startCleanup(ctx)

	srv := newServer(db, jwtSecret, allowedOrigin, limiter)

	// Render injects PORT; default to 8080 so existing setups are unchanged.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	// Enforce server-level timeouts to prevent slow clients or Supabase
	// latency spikes from holding goroutines open indefinitely on 512 MB RAM.
	httpSrv := &http.Server{
		Addr:         ":" + port,
		Handler:      srv.routes(),
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	// Graceful shutdown: on SIGTERM/SIGINT (sent by Render on deploy) stop
	// accepting connections, let in-flight requests finish, then close the DB.
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			log.Println("Shutdown error: ", err)
		}
	}()

	log.Println("🚀 Backend listening on :" + port)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("Server error: ", err)
	}
	<-shutdownDone // wait for in-flight requests to drain
	db.Close()
	log.Println("Server stopped")
}

// trustedProxyHops reads TRUSTED_PROXY_HOPS: how many reverse proxies sit in
// front of the app and append to X-Forwarded-For (0 = none, ignore the header).
// When unset it keeps the original behaviour (trust the left-most entry),
// which a client can spoof if it can reach the app without passing through a
// proxy that overwrites the header — set it once your topology is known.
func trustedProxyHops() int {
	raw := os.Getenv("TRUSTED_PROXY_HOPS")
	if raw == "" {
		log.Println("⚠️  TRUSTED_PROXY_HOPS not set: rate limiter trusts the left-most X-Forwarded-For entry")
		return proxyHopsLegacy
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		log.Fatalf("TRUSTED_PROXY_HOPS must be a non-negative integer, got %q", raw)
	}
	return n
}
