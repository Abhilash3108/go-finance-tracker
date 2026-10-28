package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Full-data backup: export and import of categories, expenses, recurring
// templates and spending groups as one JSON file. Records link to categories
// by NAME (never by id), so a backup restores into any account or database.
// Import is add-only and all-or-nothing (single transaction).
//
// Categories are handled here; every other kind of record is a backupSection
// (backup_sections.go). Adding a new kind means writing one more section and
// listing it in backupSections — export, validation and restore pick it up.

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

// backupSection is one kind of record in the backup file.
type backupSection interface {
	// size returns how many items f holds and the most one import may carry.
	size(f *backupFile) (count, limit int)
	// export appends this user's records to out. catNames maps category id → name.
	export(ctx context.Context, q rowQueryer, userID int, catNames map[int]string, out *backupFile) error
	// validate trims and checks f's items in place, reporting problems. known holds
	// the category names that may be referenced; sections may add to it.
	validate(f *backupFile, known map[string]bool, p *problemList)
	// categories lists every category name this section's items refer to.
	categories(f *backupFile) []string
	// restore inserts items that are not already stored, using resolved category ids.
	restore(ctx context.Context, tx *sql.Tx, userID int, f *backupFile, catIDs map[string]int, sum *backupSummary) error
}

// Order matters: validation lets expenses introduce categories before
// recurring templates and groups are checked against them.
var backupSections = []backupSection{expenseSection{}, recurringSection{}, groupSection{}}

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

	out := backupFile{
		Version:        backupVersion,
		ExportedAt:     time.Now().UTC().Format(time.RFC3339),
		Categories:     []string{},
		Expenses:       []backupExpense{},
		Recurring:      []backupRecurring{},
		SpendingGroups: []backupGroup{},
	}
	catNames, err := exportCategories(ctx, userID, &out)
	if err == nil {
		for _, sec := range backupSections {
			if err = sec.export(ctx, db, userID, catNames, &out); err != nil {
				break
			}
		}
	}
	if err != nil {
		http.Error(w, "Failed to export data", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf(`attachment; filename="finance-backup_%s.json"`, time.Now().Format("20060102")))
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.Encode(out)
}

// exportCategories fills out.Categories and returns the id → name lookup.
func exportCategories(ctx context.Context, userID int, out *backupFile) (map[int]string, error) {
	catNames := make(map[int]string)
	err := eachRow(ctx, db, `SELECT id, name FROM categories WHERE user_id = $1 ORDER BY name`,
		[]interface{}{userID},
		func(rows *sql.Rows) error {
			var id int
			var name string
			if err := rows.Scan(&id, &name); err != nil {
				return err
			}
			catNames[id] = name
			out.Categories = append(out.Categories, name)
			return nil
		})
	return catNames, err
}

// ---------------------------------------------------------------------------
// Import
// ---------------------------------------------------------------------------

// normalizeBackup trims and validates the parsed file in place. A non-nil error
// is a file-level problem; problems lists per-item failures (capped) and means
// nothing should be imported. account holds the user's existing category names,
// so recurring templates and groups may reference them too.
func normalizeBackup(f *backupFile, account map[string]bool) ([]string, error) {
	if f.Version != backupVersion {
		return nil, fmt.Errorf("Unsupported backup version %d", f.Version)
	}
	tooBig := len(f.Categories) > maxBackupCategories
	for _, sec := range backupSections {
		if count, limit := sec.size(f); count > limit {
			tooBig = true
		}
	}
	if tooBig {
		return nil, fmt.Errorf("Backup is too large to import in one go")
	}

	var p problemList
	known := make(map[string]bool, len(account)+len(f.Categories))
	for name := range account {
		known[name] = true
	}
	for i := range f.Categories {
		f.Categories[i] = strings.TrimSpace(f.Categories[i])
		if !validName(f.Categories[i]) {
			p.add("Category %d: name is required (max %d characters)", i+1, maxNameLen)
			continue
		}
		known[f.Categories[i]] = true
	}
	for _, sec := range backupSections {
		sec.validate(f, known, &p)
	}
	return p.items, nil
}

// restoreBackup writes a validated backup for userID inside tx. Anything
// already present is skipped, never overwritten. Error messages are safe to show.
func restoreBackup(ctx context.Context, tx *sql.Tx, userID int, f *backupFile) (backupSummary, error) {
	var sum backupSummary

	// Every category name referenced anywhere, created if missing.
	nameSet := make(map[string]struct{})
	for _, n := range f.Categories {
		nameSet[n] = struct{}{}
	}
	for _, sec := range backupSections {
		for _, n := range sec.categories(f) {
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

	for _, sec := range backupSections {
		if err := sec.restore(ctx, tx, userID, f, catIDs, &sum); err != nil {
			return sum, err
		}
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
