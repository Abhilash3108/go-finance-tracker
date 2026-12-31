package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/lib/pq"
)

// ---------------------------------------------------------------------------
// Handlers: Expenses
// ---------------------------------------------------------------------------

// Paging: GET /api/expenses always returns one page. Callers ask for a size
// with ?limit= (up to maxPageSize); without it they get defaultPageSize.
const (
	defaultPageSize = 50
	maxPageSize     = 500
)

// getExpenses lists one page of the user's expenses, newest first.
//
// Query params (all optional):
//
//	?year=2024&year=2023   — only these years
//	?month=3               — only this month number (1-12)
//	?categoryId=7          — only this category
//	?limit=50&offset=100   — page size (1..maxPageSize) and start row
//
// The body is the page's JSON array. The size of the whole filtered set is
// sent in headers so the client can render pagination without a second call:
//
//	X-Total-Count   — number of expenses matching the filters
//	X-Total-Amount  — their summed amount
func (s *Server) getExpenses(w http.ResponseWriter, r *http.Request) {
	filterClause, filterArgs, err := buildFilter(r, "e", 2)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	args := append([]interface{}{userIDFromContext(r)}, filterArgs...)

	if raw := r.URL.Query().Get("categoryId"); raw != "" {
		id, err := strconv.Atoi(raw)
		if err != nil || id <= 0 {
			http.Error(w, "invalid categoryId", http.StatusBadRequest)
			return
		}
		args = append(args, id)
		filterClause += fmt.Sprintf(" AND e.category_id = $%d", len(args))
	}

	limit, offset := defaultPageSize, 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if limit, err = strconv.Atoi(raw); err != nil || limit < 1 || limit > maxPageSize {
			http.Error(w, fmt.Sprintf("limit must be between 1 and %d", maxPageSize), http.StatusBadRequest)
			return
		}
	}
	if raw := r.URL.Query().Get("offset"); raw != "" {
		if offset, err = strconv.Atoi(raw); err != nil || offset < 0 {
			http.Error(w, "offset must be zero or greater", http.StatusBadRequest)
			return
		}
	}

	where := " WHERE e.user_id = $1" + filterClause

	var total int
	var totalAmount float64
	if err := s.db.QueryRowContext(r.Context(),
		"SELECT COUNT(*), COALESCE(SUM(e.amount), 0) FROM expenses e"+where, args...,
	).Scan(&total, &totalAmount); err != nil {
		serverError(w, r, "Failed to fetch expenses", err)
		return
	}

	pageArgs := append(append([]interface{}{}, args...), limit, offset)
	res, err := queryList(r.Context(), s.db,
		"SELECT e.id, e.amount, COALESCE(e.description, ''), e.category_id, c.name, e.created_at"+
			" FROM expenses e JOIN categories c ON e.category_id = c.id"+where+
			fmt.Sprintf(" ORDER BY e.created_at DESC, e.id DESC LIMIT $%d OFFSET $%d", len(pageArgs)-1, len(pageArgs)),
		pageArgs,
		func(rows *sql.Rows, e *Expense) error {
			return rows.Scan(&e.ID, &e.Amount, &e.Description, &e.CategoryID, &e.CategoryName, &e.CreatedAt)
		})
	if err != nil {
		serverError(w, r, "Failed to fetch expenses", err)
		return
	}
	w.Header().Set("X-Total-Count", strconv.Itoa(total))
	w.Header().Set("X-Total-Amount", strconv.FormatFloat(totalAmount, 'f', 2, 64))
	jsonResponse(w, res, http.StatusOK)
}

// getExpensePeriods lists the months ("YYYY-MM", newest first) in which the
// user has at least one expense. It feeds the month/year pickers, which used to
// be derived from the full expense list.
func (s *Server) getExpensePeriods(w http.ResponseWriter, r *http.Request) {
	months, err := queryList(r.Context(), s.db,
		`SELECT DISTINCT to_char(created_at, 'YYYY-MM') AS month
		   FROM expenses WHERE user_id = $1 ORDER BY month DESC`,
		[]interface{}{userIDFromContext(r)},
		func(rows *sql.Rows, m *string) error { return rows.Scan(m) })
	if err != nil {
		serverError(w, r, "Failed to fetch expense periods", err)
		return
	}
	jsonResponse(w, months, http.StatusOK)
}

// expenseRequest is the body of POST and PUT /api/expenses. Date is optional
// (YYYY-MM-DD); without it a new expense is stamped with the current time and
// an edited one keeps its date.
type expenseRequest struct {
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
	CategoryID  int     `json:"categoryId"`
	Date        string  `json:"date"`
}

// dateArg is the SQL argument for Date: NULL when it was left out.
func (e expenseRequest) dateArg() interface{} {
	if e.Date == "" {
		return nil
	}
	return e.Date
}

// readExpense decodes and validates an expense body, including that the
// category belongs to the user. On failure it writes the 400 itself.
func (s *Server) readExpense(w http.ResponseWriter, r *http.Request) (expenseRequest, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req expenseRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return req, false
	}
	var msg string
	req.Amount, req.Description, msg = validateMoneyFields(req.Amount, req.Description, req.CategoryID)
	if msg == "" {
		req.Date, msg = cleanExpenseDate(req.Date)
	}
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return req, false
	}
	if !s.ownsCategories(r.Context(), userIDFromContext(r), req.CategoryID) {
		http.Error(w, "Invalid category", http.StatusBadRequest)
		return req, false
	}
	return req, true
}

func (s *Server) createExpense(w http.ResponseWriter, r *http.Request) {
	req, ok := s.readExpense(w, r)
	if !ok {
		return
	}

	// One statement either way: a NULL date falls back to NOW() in SQL.
	exp := Expense{Amount: req.Amount, Description: req.Description, CategoryID: req.CategoryID}
	err := s.db.QueryRowContext(r.Context(),
		`INSERT INTO expenses (amount, description, category_id, user_id, created_at)
		 VALUES ($1, $2, $3, $4, COALESCE($5::date::timestamptz, NOW())) RETURNING id`,
		exp.Amount, exp.Description, exp.CategoryID, userIDFromContext(r), req.dateArg(),
	).Scan(&exp.ID)
	if err != nil {
		serverError(w, r, "Failed to save expense", err)
		return
	}
	jsonResponse(w, exp, http.StatusCreated)
}

func (s *Server) updateExpense(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	req, ok := s.readExpense(w, r)
	if !ok {
		return
	}

	// A new date keeps the original time of day, so the list order within a day
	// is stable. A NULL date makes the expression NULL and keeps created_at.
	var exp Expense
	err := s.db.QueryRowContext(r.Context(),
		`UPDATE expenses
		    SET amount = $1, description = $2, category_id = $3,
		        created_at = COALESCE(($4::date + created_at::time)::timestamptz, created_at)
		  WHERE id = $5 AND user_id = $6
		  RETURNING id, amount, description, category_id, created_at`,
		req.Amount, req.Description, req.CategoryID, req.dateArg(), id, userIDFromContext(r),
	).Scan(&exp.ID, &exp.Amount, &exp.Description, &exp.CategoryID, &exp.CreatedAt)
	switch {
	case isNoRows(err):
		http.Error(w, "Expense not found", http.StatusNotFound)
	case err != nil:
		serverError(w, r, "Failed to update expense", err)
	default:
		jsonResponse(w, exp, http.StatusOK)
	}
}

// deleteExpense deletes one or more expenses in a single query.
// Accepts ?id=1&id=2&id=3 — all IDs must belong to the authenticated user.
func (s *Server) deleteExpense(w http.ResponseWriter, r *http.Request) {
	ids, ok := idsParam(w, r, "id", "at least one id is required", "invalid id value")
	if !ok {
		return
	}
	if _, err := s.db.ExecContext(r.Context(),
		"DELETE FROM expenses WHERE id = ANY($1) AND user_id = $2",
		pq.Array(ids), userIDFromContext(r),
	); err != nil {
		serverError(w, r, "Failed to delete expenses", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
