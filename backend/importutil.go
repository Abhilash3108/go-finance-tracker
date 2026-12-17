package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"strings"
)

// Shared building blocks for the CSV import (handlers.go) and the full JSON
// backup (backup.go, backup_sections.go): validation rules, problem collection,
// duplicate detection and category resolution live here once.

const (
	maxNameLen        = 100
	maxDescriptionLen = 500
	maxAmount         = 1e9
	maxProblems       = 10
)

// normalizeAmount rounds to the NUMERIC(12,2) column precision and reports
// whether the result is a storable positive amount. NaN and ±Inf are invalid.
func normalizeAmount(a float64) (float64, bool) {
	a = math.Round(a*100) / 100
	return a, a > 0 && a <= maxAmount
}

func validName(s string) bool { return s != "" && len(s) <= maxNameLen }

// problemList collects user-facing validation messages, capped at maxProblems.
type problemList struct{ items []string }

func (p *problemList) add(format string, args ...interface{}) {
	if len(p.items) < maxProblems {
		p.items = append(p.items, fmt.Sprintf(format, args...))
	}
}

// dupTracker decides whether an incoming row is already stored. A file may
// legitimately hold the same purchase twice, so it compares occurrence counts:
// the k-th identical row in the file is a duplicate only if the database already
// held at least k identical rows.
type dupTracker struct{ existing, seen map[string]int }

func newDupTracker() *dupTracker {
	return &dupTracker{existing: make(map[string]int), seen: make(map[string]int)}
}

func (d *dupTracker) addExisting(key string) { d.existing[key]++ }
func (d *dupTracker) isDuplicate(key string) bool {
	d.seen[key]++
	return d.seen[key] <= d.existing[key]
}

// rowQueryer is satisfied by both *sql.DB and *sql.Tx.
type rowQueryer interface {
	QueryContext(ctx context.Context, query string, args ...interface{}) (*sql.Rows, error)
}

// eachRow runs a query and calls scan for every row, closing the rows.
func eachRow(ctx context.Context, q rowQueryer, query string, args []interface{}, scan func(*sql.Rows) error) error {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

// resolveCategory returns the id of the user's category called name, creating
// it if missing (created reports whether it was new).
func resolveCategory(ctx context.Context, tx *sql.Tx, userID int, name string) (id int, created bool, err error) {
	err = tx.QueryRowContext(ctx,
		`INSERT INTO categories (name, user_id) VALUES ($1, $2)
		 ON CONFLICT (name, user_id) DO UPDATE SET name = EXCLUDED.name
		 RETURNING id, (xmax = 0)`,
		name, userID,
	).Scan(&id, &created)
	return
}

// ---------------------------------------------------------------------------
// Expense insertion shared by CSV import, backup restore and recurring dump
// ---------------------------------------------------------------------------

// pendingExpense is one expense waiting to be inserted. date is YYYY-MM-DD.
type pendingExpense struct {
	amount float64
	desc   string
	catID  int
	date   string
}

// expenseKey identifies an expense for duplicate detection.
func expenseKey(catID int, amount float64, desc, date string) string {
	return fmt.Sprintf("%d|%.2f|%s|%s", catID, amount, desc, date)
}

// Stage markers so each caller can word its own user-facing error.
var (
	errReadExisting = errors.New("read existing expenses")
	errSaveExpenses = errors.New("save expenses")
)

// storeNewExpenses inserts the candidates that are not already stored for
// userID and reports how many were inserted and skipped. One query loads the
// stored expenses within the candidates' date span and the inserts are batched,
// so the cost is a handful of round-trips however many rows there are.
// Duplicates are matched on category, amount, description and date.
func storeNewExpenses(ctx context.Context, tx *sql.Tx, userID int, candidates []pendingExpense) (imported, skipped int, err error) {
	if len(candidates) == 0 {
		return 0, 0, nil
	}
	lo, hi := candidates[0].date, candidates[0].date // YYYY-MM-DD sorts lexically
	for _, c := range candidates {
		if c.date < lo {
			lo = c.date
		}
		if c.date > hi {
			hi = c.date
		}
	}

	dups := newDupTracker()
	if err := eachRow(ctx, tx,
		`SELECT category_id, amount, COALESCE(description, ''), to_char(created_at, 'YYYY-MM-DD')
		   FROM expenses
		  WHERE user_id = $1 AND created_at >= $2::date AND created_at < ($3::date + INTERVAL '1 day')`,
		[]interface{}{userID, lo, hi},
		func(rows *sql.Rows) error {
			var catID int
			var amt float64
			var desc, date string
			if err := rows.Scan(&catID, &amt, &desc, &date); err != nil {
				return err
			}
			dups.addExisting(expenseKey(catID, amt, desc, date))
			return nil
		}); err != nil {
		return 0, 0, fmt.Errorf("%w: %v", errReadExisting, err)
	}

	fresh := make([]pendingExpense, 0, len(candidates))
	for _, c := range candidates {
		if dups.isDuplicate(expenseKey(c.catID, c.amount, c.desc, c.date)) {
			skipped++
			continue
		}
		fresh = append(fresh, c)
	}
	if err := insertExpenses(ctx, tx, userID, fresh); err != nil {
		return 0, 0, fmt.Errorf("%w: %v", errSaveExpenses, err)
	}
	return len(fresh), skipped, nil
}

// insertExpenses writes rows with multi-row statements, backupBatchRows at a time.
func insertExpenses(ctx context.Context, tx *sql.Tx, userID int, rows []pendingExpense) error {
	for start := 0; start < len(rows); start += backupBatchRows {
		end := start + backupBatchRows
		if end > len(rows) {
			end = len(rows)
		}
		if err := insertExpenseBatch(ctx, tx, userID, rows[start:end]); err != nil {
			return err
		}
	}
	return nil
}

// insertExpenseBatch inserts rows with one multi-row statement.
func insertExpenseBatch(ctx context.Context, tx *sql.Tx, userID int, rows []pendingExpense) error {
	args := make([]interface{}, 0, len(rows)*5)
	var sb strings.Builder
	sb.WriteString("INSERT INTO expenses (amount, description, category_id, user_id, created_at) VALUES ")
	for i, r := range rows {
		if i > 0 {
			sb.WriteString(",")
		}
		n := i * 5
		fmt.Fprintf(&sb, "($%d,$%d,$%d,$%d,$%d::date)", n+1, n+2, n+3, n+4, n+5)
		args = append(args, r.amount, r.desc, r.catID, userID, r.date)
	}
	_, err := tx.ExecContext(ctx, sb.String(), args...)
	return err
}
