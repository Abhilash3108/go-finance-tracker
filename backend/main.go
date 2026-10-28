package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	// Load required config from environment.
	dbURL         := mustEnv("DB_URL")
	jwtSecret      = []byte(mustEnv("JWT_SECRET"))
	allowedOrigin   = mustEnv("ALLOWED_ORIGIN")

	// Connect to Postgres and run pending migrations.
	initDB(dbURL)

	// Start background goroutine that prunes stale rate-limiter entries.
	startRateCleanup()

	// ---------------------------------------------------------------------------
	// Routes
	// ---------------------------------------------------------------------------
	mux := http.NewServeMux()

	// Auth — public endpoints, login/register wrapped with rate limiter.
	mux.HandleFunc("/api/auth/register", rateLimitMiddleware(handleRegister))
	mux.HandleFunc("/api/auth/login",    rateLimitMiddleware(handleLogin))
	mux.HandleFunc("/api/auth/refresh",  handleRefresh)
	mux.HandleFunc("/api/auth/logout",   handleLogout)

	// auth wraps a handler with authMiddleware.
	auth := func(h http.HandlerFunc) http.Handler { return authMiddleware(h) }

	// Data — protected endpoints.
	mux.Handle("/api/categories",                     auth(handleCategories))
	mux.Handle("/api/categories/delete",              auth(deleteCategory))
	mux.Handle("/api/expenses",                       auth(handleExpenses))
	mux.Handle("/api/expenses/delete",                auth(deleteExpense))
	mux.Handle("/api/expenses/category-percentage",   auth(getCategoryPercentage))
	mux.Handle("/api/expenses/export",                auth(exportExpenses))
	mux.Handle("/api/expenses/import",                auth(importExpenses))
	mux.Handle("/api/backup/export",                  auth(exportBackup))
	mux.Handle("/api/backup/import",                  auth(importBackup))
	mux.Handle("/api/reports/monthly",                auth(getMonthlySummary))
	mux.Handle("/api/reports/category-breakdown",     auth(getCategoryBreakdown))
	mux.Handle("/api/spending-groups",                auth(handleSpendingGroups))
	mux.Handle("/api/spending-groups/delete",         auth(deleteSpendingGroup))
	mux.Handle("/api/recurring",                      auth(handleRecurring))
	mux.Handle("/api/recurring/summary",              auth(getRecurringSummary))
	mux.Handle("/api/recurring/delete",               auth(deleteRecurring))
	mux.Handle("/api/recurring/dump",                 auth(dumpRecurring))

	// Apply CORS globally.
	handler := corsMiddleware(mux)

	// Render injects PORT; default to 8080 so existing setups are unchanged.
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	// Enforce server-level timeouts to prevent slow clients or Supabase
	// latency spikes from holding goroutines open indefinitely on 512 MB RAM.
	srv := &http.Server{
		Addr:         ":" + port,
		Handler:      handler,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  60 * time.Second,
	}
	// Graceful shutdown: on SIGTERM/SIGINT (sent by Render on deploy) stop
	// accepting connections, let in-flight requests finish, then close the DB.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	shutdownDone := make(chan struct{})
	go func() {
		defer close(shutdownDone)
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			log.Println("Shutdown error: ", err)
		}
	}()

	log.Println("🚀 Backend listening on :" + port)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal("Server error: ", err)
	}
	<-shutdownDone // wait for in-flight requests to drain
	db.Close()
	log.Println("Server stopped")
}
