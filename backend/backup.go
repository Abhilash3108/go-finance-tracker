package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Full-data backup: export and import of categories, expenses, recurring
// templates and spending groups as one JSON file. Records link to categories
// by NAME (never by id), so a backup restores into any account or database.
// Import is add-only and all-or-nothing (single transaction).

const (
	backupVersion       = 1
	maxBackupBytes      = 5 << 20
	maxBackupCategories = 500
	maxBackupExpenses   = 10000
	maxBackupRecurring  = 500
	maxBackupGroups     = 200
	backupBatchRows     = 500
)

type backupExpense struct {
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
	Date        string  `json:"date"`
}

type backupRecurring struct {
	Amount      float64 `json:"amount"`
	Description string  `json:"description"`
	Category    string  `json:"category"`
}

type backupGroup struct {
	Name       string   `json:"name"`
	Categories []string `json:"categories"`
}

type backupFile struct {
	Version        int               `json:"version"`
	ExportedAt     string            `json:"exportedAt"`
	Categories     []string          `json:"categories"`
	Expenses       []backupExpense   `json:"expenses"`
	Recurring      []backupRecurring `json:"recurring"`
	SpendingGroups []backupGroup     `json:"spendingGroups"`
}

type backupSummary struct {
	CategoriesCreated int `json:"categoriesCreated"`
	ExpensesImported  int `json:"expensesImported"`
	ExpensesSkipped   int `json:"expensesSkipped"`
	RecurringImported int `json:"recurringImported"`
	RecurringSkipped  int `json:"recurringSkipped"`
	GroupsImported    int `json:"groupsImported"`
	GroupsSkipped     int `json:"groupsSkipped"`
}

type pendingExpense struct {
	amount float64
	desc   string
	catID  int
	date   string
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

// ---------------------------------------------------------------------------
// Export
// ---------------------------------------------------------------------------

// exportBackup handles GET /api/backup/export.
func exportBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	userID := userIDFromContext(r)
	ctx := r.Context()
	args := []interface{}{userID}
	fail := func() { http.Error(w, "Failed to export data", http.StatusInternalServerError) }

	out := backupFile{
		Version:        backupVersion,
		ExportedAt:     time.Now().UTC().Format(time.RFC3339),
		Categories:     []string{},
		Expenses:       []backupExpense{},
		Recurring:      []backupRecurring{},
		SpendingGroups: []backupGroup{},
	}

	catNames := make(map[int]string)
	if err := eachRow(ctx, db, `SELECT id, name FROM categories WHERE user_id = $1 ORDER BY name`, args,
		func(rows *sql.Rows) error {
			var id int
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			catNames[id] = name
			out.Categories = append(out.Categories, name)
			return nil
		}); err != nil {
		fail()
		return
	}

	if err := eachRow(ctx, db,
		`SELECT e.amount, COALESCE(e.description, ''), c.name, to_char(e.created_at, 'YYYY-MM-DD')
		   FROM expenses e JOIN categories c ON c.id = e.category_id
		  WHERE e.user_id = $1 ORDER BY e.created_at, e.id`, args,
		func(rows *sql.Rows) error {
			var e backupExpense
			if err := rows.Scan(&e.Amount, &e.Description, &e.Category, &e.Date); err != nil {
				return err
			}
			out.Expenses = append(out.Expenses, e)
			return nil
		}); err != nil {
		fail()
		return
	}

	if err := eachRow(ctx, db,
		`SELECT rx.amount, rx.description, c.name
		   FROM recurring_expenses rx JOIN categories c ON c.id = rx.category_id
		  WHERE rx.user_id = $1 ORDER BY rx.id`, args,
		func(rows *sql.Rows) error {
			var rc backupRecurring
			if err := rows.Scan(&rc.Amount, &rc.Description, &rc.Category); err != nil {
				return err
			}
			out.Recurring = append(out.Recurring, rc)
			return nil
		}); err != nil {
		fail()
		return
	}

	if err := eachRow(ctx, db,
		`SELECT name, category_ids FROM spending_groups WHERE user_id = $1 ORDER BY id`, args,
		func(rows *sql.Rows) error {
			var g backupGroup
			var ids []int
			if err := rows.Scan(&g.Name, intArrayScanner{&ids}); err != nil {
				return err
			}
			g.Categories = []string{}
			for _, id := range ids {
				if name, ok := catNames[id]; ok {
					g.Categories = append(g.Categories, name)
				}
			}
			out.SpendingGroups = append(out.SpendingGroups, g)
			return nil
		}); err != nil {
		fail()
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="finance-backup_%s.json"`, time.Now().Format("20060102")))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(out)
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------

func validBackupAmount(a float64) bool { return a > 0 && a <= 1e9 }

func validBackupName(s string) bool { return s != "" && len(s) <= 100 }

// normalizeBackup trims and validates the parsed file in place. A non-nil error
// is a file-level problem; problems lists per-item failures (capped at 10) and
// means nothing should be imported. account holds the user's existing category
// names, so recurring templates and groups may reference them too.
func normalizeBackup(f *backupFile, account map[string]bool) ([]string, error) {
	if f.Version != backupVersion {
		return nil, fmt.Errorf("Unsupported backup version %d", f.Version)
	}
	if len(f.Categories) > maxBackupCategories || len(f.Expenses) > maxBackupExpenses ||
		len(f.Recurring) > maxBackupRecurring || len(f.SpendingGroups) > maxBackupGroups {
		return nil, fmt.Errorf("Backup is too large to import in one go")
	}

	var problems []string
	add := func(format string, a ...interface{}) {
		if len(problems) < 10 {
			problems = append(problems, fmt.Sprintf(format, a...))
		}
	}

	known := make(map[string]bool, len(account)+len(f.Categories))
	for name := range account {
		known[name] = true
	}
	for i := range f.Categories {
		f.Categories[i] = strings.TrimSpace(f.Categories[i])
		if !validBackupName(f.Categories[i]) {
			add("Category %d: name is required (max 100 characters)", i+1)
			continue
		}
		known[f.Categories[i]] = true
	}

	for i := range f.Expenses {
		e := &f.Expenses[i]
		e.Category = strings.TrimSpace(e.Category)
		e.Description = strings.TrimSpace(e.Description)
		e.Date = strings.TrimSpace(e.Date)
		e.Amount = math.Round(e.Amount*100) / 100 // NUMERIC(12,2)
		switch {
		case !validBackupAmount(e.Amount):
			add("Expense %d: amount must be a number greater than zero", i+1)
		case !validBackupName(e.Category):
			add("Expense %d: category is required (max 100 characters)", i+1)
		case len(e.Description) > 500:
			add("Expense %d: description is too long (max 500 characters)", i+1)
		default:
			if _, err := time.Parse("2006-01-02", e.Date); err != nil {
				add("Expense %d: date must be YYYY-MM-DD", i+1)
			} else {
				known[e.Category] = true // expenses may introduce new categories
			}
		}
	}

	for i := range f.Recurring {
		rc := &f.Recurring[i]
		rc.Category = strings.TrimSpace(rc.Category)
		rc.Description = strings.TrimSpace(rc.Description)
		rc.Amount = math.Round(rc.Amount*100) / 100
		switch {
		case !validBackupAmount(rc.Amount):
			add("Recurring %d: amount must be a number greater than zero", i+1)
		case !validBackupName(rc.Category) || !known[rc.Category]:
			add("Recurring %d: category %q is not in the backup's categories", i+1, rc.Category)
		case len(rc.Description) > 500:
			add("Recurring %d: description is too long (max 500 characters)", i+1)
		}
	}

	for i := range f.SpendingGroups {
		g := &f.SpendingGroups[i]
		g.Name = strings.TrimSpace(g.Name)
		if !validBackupName(g.Name) {
			add("Group %d: name is required (max 100 characters)", i+1)
			continue
		}
		if len(g.Categories) == 0 {
			add("Group %d: must list at least one category", i+1)
			continue
		}
		for j := range g.Categories {
			g.Categories[j] = strings.TrimSpace(g.Categories[j])
			if !known[g.Categories[j]] {
				add("Group %d: category %q is not in the backup's categories", i+1, g.Categories[j])
			}
		}
	}
	return problems, nil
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

// restoreBackup writes a validated backup for userID inside tx. Anything
// already present (same category/amount/description[/date], or same group
// name) is skipped, never overwritten. Error messages are safe to show.
func restoreBackup(ctx context.Context, tx *sql.Tx, userID int, f *backupFile) (backupSummary, error) {
	var sum backupSummary
	uid := []interface{}{userID}

	// 1. Categories — every name referenced anywhere, created if missing.
	nameSet := make(map[string]struct{})
	for _, n := range f.Categories {
		nameSet[n] = struct{}{}
	}
	for _, e := range f.Expenses {
		nameSet[e.Category] = struct{}{}
	}
	for _, rc := range f.Recurring {
		nameSet[rc.Category] = struct{}{}
	}
	for _, g := range f.SpendingGroups {
		for _, n := range g.Categories {
			nameSet[n] = struct{}{}
		}
	}
	names := make([]string, 0, len(nameSet))
	for n := range nameSet {
		names = append(names, n)
	}
	sort.Strings(names)
	catIDs := make(map[string]int, len(names))
	for _, n := range names {
		id, created, err := resolveCategory(ctx, tx, userID, n)
		if err != nil {
			return sum, fmt.Errorf("Failed to resolve category")
		}
		catIDs[n] = id
		if created {
			sum.CategoriesCreated++
		}
	}

	// 2. Expenses — skip rows already stored. A file may hold the same purchase
	// twice, so compare occurrence counts rather than mere existence.
	existing := make(map[string]int)
	if err := eachRow(ctx, tx,
		`SELECT category_id, amount, COALESCE(description, ''), to_char(created_at, 'YYYY-MM-DD')
		   FROM expenses WHERE user_id = $1`, uid,
		func(rows *sql.Rows) error {
			var catID int
			var amt float64
			var desc, date string
			if err := rows.Scan(&catID, &amt, &desc, &date); err != nil {
				return err
			}
			existing[fmt.Sprintf("%d|%.2f|%s|%s", catID, amt, desc, date)]++
			return nil
		}); err != nil {
		return sum, fmt.Errorf("Failed to read existing expenses")
	}
	seen := make(map[string]int)
	var pending []pendingExpense
	for _, e := range f.Expenses {
		catID := catIDs[e.Category]
		key := fmt.Sprintf("%d|%.2f|%s|%s", catID, e.Amount, e.Description, e.Date)
		seen[key]++
		if seen[key] <= existing[key] {
			sum.ExpensesSkipped++
			continue
		}
		pending = append(pending, pendingExpense{e.Amount, e.Description, catID, e.Date})
	}
	for start := 0; start < len(pending); start += backupBatchRows {
		end := start + backupBatchRows
		if end > len(pending) {
			end = len(pending)
		}
		if err := insertExpenseBatch(ctx, tx, userID, pending[start:end]); err != nil {
			return sum, fmt.Errorf("Failed to save expenses")
		}
	}
	sum.ExpensesImported = len(pending)

	// 3. Recurring templates — same occurrence-count rule.
	existingRec := make(map[string]int)
	if err := eachRow(ctx, tx,
		`SELECT category_id, amount, description FROM recurring_expenses WHERE user_id = $1`, uid,
		func(rows *sql.Rows) error {
			var catID int
			var amt float64
			var desc string
			if err := rows.Scan(&catID, &amt, &desc); err != nil {
				return err
			}
			existingRec[fmt.Sprintf("%d|%.2f|%s", catID, amt, desc)]++
			return nil
		}); err != nil {
		return sum, fmt.Errorf("Failed to read existing recurring expenses")
	}
	seenRec := make(map[string]int)
	for _, rc := range f.Recurring {
		catID := catIDs[rc.Category]
		key := fmt.Sprintf("%d|%.2f|%s", catID, rc.Amount, rc.Description)
		seenRec[key]++
		if seenRec[key] <= existingRec[key] {
			sum.RecurringSkipped++
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO recurring_expenses (amount, description, category_id, user_id) VALUES ($1, $2, $3, $4)`,
			rc.Amount, rc.Description, catID, userID,
		); err != nil {
			return sum, fmt.Errorf("Failed to save recurring expenses")
		}
		sum.RecurringImported++
	}

	// 4. Spending groups — skipped when a group with the same name exists.
	groupNames := make(map[string]bool)
	if err := eachRow(ctx, tx, `SELECT name FROM spending_groups WHERE user_id = $1`, uid,
		func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			groupNames[name] = true
			return nil
		}); err != nil {
		return sum, fmt.Errorf("Failed to read existing spending groups")
	}
	for _, g := range f.SpendingGroups {
		if groupNames[g.Name] {
			sum.GroupsSkipped++
			continue
		}
		groupNames[g.Name] = true
		ids := make([]int, 0, len(g.Categories))
		added := make(map[int]bool, len(g.Categories))
		for _, n := range g.Categories {
			if id := catIDs[n]; !added[id] {
				added[id] = true
				ids = append(ids, id)
			}
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO spending_groups (user_id, name, category_ids) VALUES ($1, $2, $3)`,
			userID, g.Name, intArrayValue(ids),
		); err != nil {
			return sum, fmt.Errorf("Failed to save spending groups")
		}
		sum.GroupsImported++
	}
	return sum, nil
}

// importBackup handles POST /api/backup/import. Either everything is imported
// or nothing is (single transaction).
func importBackup(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	// Server-wide WriteTimeout is 30s; allow this one handler more headroom.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	userID := userIDFromContext(r)
	ctx := r.Context()
	r.Body = http.MaxBytesReader(w, r.Body, maxBackupBytes)

	var f backupFile
	if err := json.NewDecoder(r.Body).Decode(&f); err != nil {
		http.Error(w, "Invalid backup file", http.StatusBadRequest)
		return
	}

	account := make(map[string]bool)
	if err := eachRow(ctx, db, `SELECT name FROM categories WHERE user_id = $1`, []interface{}{userID},
		func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			account[name] = true
			return nil
		}); err != nil {
		http.Error(w, "Failed to read existing categories", http.StatusInternalServerError)
		return
	}

	problems, err := normalizeBackup(&f, account)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(problems) > 0 {
		jsonResponse(w, map[string]interface{}{
			"error":    "Backup has invalid items — nothing was imported",
			"problems": problems,
		}, http.StatusBadRequest)
		return
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		http.Error(w, "Failed to start import", http.StatusInternalServerError)
		return
	}
	defer tx.Rollback()

	summary, err := restoreBackup(ctx, tx, userID, &f)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := tx.Commit(); err != nil {
		http.Error(w, "Failed to commit import", http.StatusInternalServerError)
		return
	}
	jsonResponse(w, summary, http.StatusOK)
}
