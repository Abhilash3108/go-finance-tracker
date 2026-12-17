package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"time"

	"github.com/lib/pq"
)

// ---------------------------------------------------------------------------
// Handlers: Recurring Expenses
// ---------------------------------------------------------------------------

// getRecurring returns all recurring expense templates for the authenticated user.
func (s *Server) getRecurring(w http.ResponseWriter, r *http.Request) {
	res, err := queryList(r.Context(), s.db,
		`SELECT r.id, r.amount, r.description, r.category_id, c.name
		   FROM recurring_expenses r
		   JOIN categories c ON r.category_id = c.id
		  WHERE r.user_id = $1
		  ORDER BY r.id ASC`,
		[]interface{}{userIDFromContext(r)},
		func(rows *sql.Rows, e *RecurringExpense) error {
			return rows.Scan(&e.ID, &e.Amount, &e.Description, &e.CategoryID, &e.CategoryName)
		})
	if err != nil {
		serverError(w, r, "Failed to fetch recurring expenses", err)
		return
	}
	jsonResponse(w, res, http.StatusOK)
}

// getRecurringSummary returns the count and total amount of all recurring
// expense templates for the authenticated user — one aggregation query,
// no row scanning.
func (s *Server) getRecurringSummary(w http.ResponseWriter, r *http.Request) {
	var sum RecurringSummary
	err := s.db.QueryRowContext(r.Context(),
		`SELECT COUNT(*), COALESCE(SUM(amount), 0)
		   FROM recurring_expenses
		  WHERE user_id = $1`,
		userIDFromContext(r),
	).Scan(&sum.Count, &sum.Total)
	if err != nil {
		serverError(w, r, "Failed to fetch recurring summary", err)
		return
	}
	jsonResponse(w, sum, http.StatusOK)
}

// createRecurring adds a new recurring expense template.
func (s *Server) createRecurring(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var e RecurringExpense
	if err := json.NewDecoder(r.Body).Decode(&e); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	amount, desc, msg := validateMoneyFields(e.Amount, e.Description, e.CategoryID)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	e.Amount, e.Description = amount, desc

	userID := userIDFromContext(r)
	if !s.ownsCategories(r.Context(), userID, e.CategoryID) {
		http.Error(w, "Invalid category", http.StatusBadRequest)
		return
	}
	err := s.db.QueryRowContext(r.Context(),
		`INSERT INTO recurring_expenses (amount, description, category_id, user_id)
		 VALUES ($1, $2, $3, $4) RETURNING id`,
		e.Amount, e.Description, e.CategoryID, userID,
	).Scan(&e.ID)
	if err != nil {
		serverError(w, r, "Failed to create recurring expense", err)
		return
	}
	jsonResponse(w, e, http.StatusCreated)
}

// updateRecurring updates amount, description, and category for one template.
func (s *Server) updateRecurring(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var payload struct {
		Amount      float64 `json:"amount"`
		Description string  `json:"description"`
		CategoryID  int     `json:"categoryId"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	amount, desc, msg := validateMoneyFields(payload.Amount, payload.Description, payload.CategoryID)
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	userID := userIDFromContext(r)
	if !s.ownsCategories(r.Context(), userID, payload.CategoryID) {
		http.Error(w, "Invalid category", http.StatusBadRequest)
		return
	}
	var e RecurringExpense
	err := s.db.QueryRowContext(r.Context(),
		`UPDATE recurring_expenses
		    SET amount = $1, description = $2, category_id = $3
		  WHERE id = $4 AND user_id = $5
		  RETURNING id, amount, description, category_id`,
		amount, desc, payload.CategoryID, id, userID,
	).Scan(&e.ID, &e.Amount, &e.Description, &e.CategoryID)
	switch {
	case isNoRows(err):
		http.Error(w, "Recurring expense not found", http.StatusNotFound)
	case err != nil:
		serverError(w, r, "Failed to update recurring expense", err)
	default:
		jsonResponse(w, e, http.StatusOK)
	}
}

// deleteRecurring deletes one or more recurring expense templates.
// Accepts ?id=1&id=2
func (s *Server) deleteRecurring(w http.ResponseWriter, r *http.Request) {
	ids, ok := idsParam(w, r, "id", "at least one id is required", "invalid id value")
	if !ok {
		return
	}
	if _, err := s.db.ExecContext(r.Context(),
		"DELETE FROM recurring_expenses WHERE id = ANY($1) AND user_id = $2",
		pq.Array(ids), userIDFromContext(r),
	); err != nil {
		serverError(w, r, "Failed to delete recurring expenses", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// dumpRecurring inserts selected recurring templates as real expenses on a given date.
//
// Request body:
//
//	{ "ids": [1,2,3], "date": "2024-03-01" }
//
// A template whose description + category already has an expense in the same
// calendar month is reported in DumpResult.Warnings but is still inserted
// (warn-but-allow policy). Everything happens in one transaction with a fixed
// number of queries, however many templates are selected.
func (s *Server) dumpRecurring(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		IDs  []int  `json:"ids"`
		Date string `json:"date"` // "YYYY-MM-DD"
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	if len(req.IDs) == 0 {
		http.Error(w, "ids must not be empty", http.StatusBadRequest)
		return
	}
	if _, err := time.Parse("2006-01-02", req.Date); err != nil {
		http.Error(w, "date must be YYYY-MM-DD", http.StatusBadRequest)
		return
	}
	ids := make([]int64, len(req.IDs))
	for i, id := range req.IDs {
		ids[i] = int64(id)
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, r, "Failed to start dump", err)
		return
	}
	defer tx.Rollback()

	result, err := dumpTemplates(r.Context(), tx, userIDFromContext(r), ids, req.Date)
	if err != nil {
		serverError(w, r, "Failed to insert expense", err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(w, r, "Failed to insert expense", err)
		return
	}
	jsonResponse(w, result, http.StatusOK)
}

// dumpTemplates copies the user's selected templates into expenses on date.
func dumpTemplates(ctx context.Context, tx *sql.Tx, userID int, ids []int64, date string) (DumpResult, error) {
	// Ownership is verified by the same query that loads the templates.
	type template struct {
		id, categoryID int
		amount         float64
		description    string
	}
	templates, err := queryList(ctx, tx,
		`SELECT id, amount, description, category_id
		   FROM recurring_expenses
		  WHERE user_id = $1 AND id = ANY($2)
		  ORDER BY id`,
		[]interface{}{userID, pq.Array(ids)},
		func(rows *sql.Rows, t *template) error {
			return rows.Scan(&t.id, &t.amount, &t.description, &t.categoryID)
		})
	if err != nil {
		return DumpResult{}, err
	}
	result := DumpResult{Warnings: []int{}}
	if len(templates) == 0 {
		return result, nil
	}

	// Which (category, description) pairs already have an expense this month —
	// one query for all templates instead of one per template.
	catIDs := make([]int64, 0, len(templates))
	for _, t := range templates {
		catIDs = append(catIDs, int64(t.categoryID))
	}
	type pair struct {
		categoryID  int
		description string
	}
	existing := make(map[pair]bool)
	if err := eachRow(ctx, tx,
		`SELECT DISTINCT category_id, description
		   FROM expenses
		  WHERE user_id = $1
		    AND category_id = ANY($2)
		    AND description IS NOT NULL
		    AND created_at >= date_trunc('month', $3::timestamptz)
		    AND created_at <  date_trunc('month', $3::timestamptz) + INTERVAL '1 month'`,
		[]interface{}{userID, pq.Array(catIDs), date},
		func(rows *sql.Rows) error {
			var p pair
			if err := rows.Scan(&p.categoryID, &p.description); err != nil {
				return err
			}
			existing[p] = true
			return nil
		}); err != nil {
		return DumpResult{}, err
	}

	pending := make([]pendingExpense, 0, len(templates))
	for _, t := range templates {
		if existing[pair{t.categoryID, t.description}] {
			result.Warnings = append(result.Warnings, t.id)
		}
		pending = append(pending, pendingExpense{amount: t.amount, desc: t.description, catID: t.categoryID, date: date})
	}
	if err := insertExpenses(ctx, tx, userID, pending); err != nil {
		return DumpResult{}, err
	}
	result.Added = len(pending)
	return result, nil
}
