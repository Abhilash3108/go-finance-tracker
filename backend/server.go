package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"sort"
	"strings"
)

// database is the slice of *sql.DB the handlers depend on. Handlers receive it
// through Server rather than a package global, so they can be exercised against
// any implementation (a real pool, a test double, a wrapped/instrumented DB).
type database interface {
	rowQueryer
	QueryRowContext(ctx context.Context, query string, args ...interface{}) *sql.Row
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
	BeginTx(ctx context.Context, opts *sql.TxOptions) (*sql.Tx, error)
}

// Server holds the dependencies shared by every handler.
type Server struct {
	db            database
	jwtSecret     []byte
	allowedOrigin string
	limiter       *rateLimiter
}

func newServer(db database, jwtSecret []byte, allowedOrigin string, limiter *rateLimiter) *Server {
	return &Server{db: db, jwtSecret: jwtSecret, allowedOrigin: allowedOrigin, limiter: limiter}
}

// routes wires every endpoint and applies CORS globally.
func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	// Auth — public endpoints, login/register wrapped with rate limiter.
	mux.HandleFunc("/api/auth/register", s.limiter.wrap(byMethod(http.MethodPost, s.handleRegister)))
	mux.HandleFunc("/api/auth/login", s.limiter.wrap(byMethod(http.MethodPost, s.handleLogin)))
	mux.HandleFunc("/api/auth/refresh", byMethod(http.MethodPost, s.handleRefresh))
	mux.HandleFunc("/api/auth/logout", byMethod(http.MethodPost, s.handleLogout))

	// protected wraps a handler with authMiddleware.
	protected := func(h http.HandlerFunc) http.Handler { return s.authMiddleware(h) }
	only := func(method string, h http.HandlerFunc) http.Handler { return protected(byMethod(method, h)) }
	multi := func(m map[string]http.HandlerFunc) http.Handler { return protected(byMethods(m)) }

	// Data — protected endpoints.
	mux.Handle("/api/categories", multi(map[string]http.HandlerFunc{
		http.MethodGet: s.getCategories, http.MethodPost: s.createCategory, http.MethodPut: s.updateCategory}))
	mux.Handle("/api/categories/delete", only(http.MethodDelete, s.deleteCategory))
	mux.Handle("/api/expenses", multi(map[string]http.HandlerFunc{
		http.MethodGet: s.getExpenses, http.MethodPost: s.createExpense, http.MethodPut: s.updateExpense}))
	mux.Handle("/api/expenses/delete", only(http.MethodDelete, s.deleteExpense))
	mux.Handle("/api/expenses/periods", only(http.MethodGet, s.getExpensePeriods))
	mux.Handle("/api/expenses/category-percentage", only(http.MethodGet, s.getCategoryPercentage))
	mux.Handle("/api/expenses/export", only(http.MethodGet, s.exportExpenses))
	mux.Handle("/api/expenses/import", only(http.MethodPost, s.importExpenses))
	mux.Handle("/api/backup/export", only(http.MethodGet, s.exportBackup))
	mux.Handle("/api/backup/import", only(http.MethodPost, s.importBackup))
	mux.Handle("/api/reports/monthly", only(http.MethodGet, s.getMonthlySummary))
	mux.Handle("/api/reports/category-breakdown", only(http.MethodGet, s.getCategoryBreakdown))
	mux.Handle("/api/spending-groups", multi(map[string]http.HandlerFunc{
		http.MethodGet: s.listSpendingGroups, http.MethodPost: s.createSpendingGroup}))
	mux.Handle("/api/spending-groups/delete", only(http.MethodDelete, s.deleteSpendingGroup))
	mux.Handle("/api/recurring", multi(map[string]http.HandlerFunc{
		http.MethodGet: s.getRecurring, http.MethodPost: s.createRecurring, http.MethodPut: s.updateRecurring}))
	mux.Handle("/api/recurring/summary", only(http.MethodGet, s.getRecurringSummary))
	mux.Handle("/api/recurring/delete", only(http.MethodDelete, s.deleteRecurring))
	mux.Handle("/api/recurring/dump", only(http.MethodPost, s.dumpRecurring))

	return s.corsMiddleware(mux)
}

// ---------------------------------------------------------------------------
// HTTP helpers
// ---------------------------------------------------------------------------

// contextWithUserID stores a userID in the request context.
func contextWithUserID(ctx context.Context, userID int) context.Context {
	return context.WithValue(ctx, contextUserID, userID)
}

// userIDFromContext retrieves the userID stored by authMiddleware.
func userIDFromContext(r *http.Request) int {
	if id, ok := r.Context().Value(contextUserID).(int); ok {
		return id
	}
	return 0
}

// jsonResponse writes a JSON-encoded response with the given status code.
func jsonResponse(w http.ResponseWriter, data interface{}, code int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(data)
}

// serverError logs the real cause and sends the client only a safe message,
// so database details never leak into responses.
func serverError(w http.ResponseWriter, r *http.Request, msg string, err error) {
	log.Printf("%s %s: %s: %v", r.Method, r.URL.Path, msg, err)
	http.Error(w, msg, http.StatusInternalServerError)
}

// byMethod serves h only for the given HTTP method and answers 405 otherwise.
func byMethod(method string, h http.HandlerFunc) http.HandlerFunc {
	return byMethods(map[string]http.HandlerFunc{method: h})
}

// byMethods dispatches on the request method and answers 405 for the rest.
func byMethods(handlers map[string]http.HandlerFunc) http.HandlerFunc {
	allow := make([]string, 0, len(handlers))
	for m := range handlers {
		allow = append(allow, m)
	}
	sort.Strings(allow)
	allowHeader := strings.Join(allow, ", ")
	return func(w http.ResponseWriter, r *http.Request) {
		h, ok := handlers[r.Method]
		if !ok {
			w.Header().Set("Allow", allowHeader)
			http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
			return
		}
		h(w, r)
	}
}
