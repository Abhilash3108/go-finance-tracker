package main

import (
	"context"
	"database/sql"
	"fmt"
	"math"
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

func (d *dupTracker) addExisting(key string)        { d.existing[key]++ }
func (d *dupTracker) setExisting(key string, n int) { d.existing[key] = n }
func (d *dupTracker) hasExisting(key string) bool   { _, ok := d.existing[key]; return ok }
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
