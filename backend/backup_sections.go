package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// The three kinds of record in a backup (besides categories). Each implements
// backupSection from backup.go; none knows about the others.

// ---------------------------------------------------------------------------
// Expenses
// ---------------------------------------------------------------------------

type expenseSection struct{}

type pendingExpense struct {
	amount float64
	desc   string
	catID  int
	date   string
}

func (expenseSection) size(f *backupFile) (int, int) { return len(f.Expenses), maxBackupExpenses }

func (expenseSection) categories(f *backupFile) []string {
	names := make([]string, 0, len(f.Expenses))
	for _, e := range f.Expenses {
		names = append(names, e.Category)
	}
	return names
}

func (expenseSection) export(ctx context.Context, q rowQueryer, userID int, _ map[int]string, out *backupFile) error {
	return eachRow(ctx, q,
		`SELECT e.amount, COALESCE(e.description, ''), c.name, to_char(e.created_at, 'YYYY-MM-DD')
		   FROM expenses e JOIN categories c ON c.id = e.category_id
		  WHERE e.user_id = $1 ORDER BY e.created_at, e.id`,
		[]interface{}{userID},
		func(rows *sql.Rows) error {
			var e backupExpense
			if err := rows.Scan(&e.Amount, &e.Description, &e.Category, &e.Date); err != nil {
				return err
			}
			out.Expenses = append(out.Expenses, e)
			return nil
		})
}

func (expenseSection) validate(f *backupFile, known map[string]bool, p *problemList) {
	for i := range f.Expenses {
		e := &f.Expenses[i]
		e.Category = strings.TrimSpace(e.Category)
		e.Description = strings.TrimSpace(e.Description)
		e.Date = strings.TrimSpace(e.Date)
		amt, amtOK := normalizeAmount(e.Amount)
		e.Amount = amt
		switch {
		case !amtOK:
			p.add("Expense %d: amount must be a number greater than zero", i+1)
		case !validName(e.Category):
			p.add("Expense %d: category is required (max %d characters)", i+1, maxNameLen)
		case len(e.Description) > maxDescriptionLen:
			p.add("Expense %d: description is too long (max %d characters)", i+1, maxDescriptionLen)
		default:
			if _, err := time.Parse("2006-01-02", e.Date); err != nil {
				p.add("Expense %d: date must be YYYY-MM-DD", i+1)
			} else {
				known[e.Category] = true // expenses may introduce new categories
			}
		}
	}
}

func (expenseSection) restore(ctx context.Context, tx *sql.Tx, userID int, f *backupFile, catIDs map[string]int, sum *backupSummary) error {
	dups := newDupTracker()
	if err := eachRow(ctx, tx,
		`SELECT category_id, amount, COALESCE(description, ''), to_char(created_at, 'YYYY-MM-DD')
		   FROM expenses WHERE user_id = $1`,
		[]interface{}{userID},
		func(rows *sql.Rows) error {
			var catID int
			var amt float64
			var desc, date string
			if err := rows.Scan(&catID, &amt, &desc, &date); err != nil {
				return err
			}
			dups.addExisting(fmt.Sprintf("%d|%.2f|%s|%s", catID, amt, desc, date))
			return nil
		}); err != nil {
		return fmt.Errorf("Failed to read existing expenses")
	}

	var pending []pendingExpense
	for _, e := range f.Expenses {
		catID := catIDs[e.Category]
		if dups.isDuplicate(fmt.Sprintf("%d|%.2f|%s|%s", catID, e.Amount, e.Description, e.Date)) {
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
			return fmt.Errorf("Failed to save expenses")
		}
	}
	sum.ExpensesImported = len(pending)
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

// ---------------------------------------------------------------------------
// Recurring templates
// ---------------------------------------------------------------------------

type recurringSection struct{}

func (recurringSection) size(f *backupFile) (int, int) { return len(f.Recurring), maxBackupRecurring }

func (recurringSection) categories(f *backupFile) []string {
	names := make([]string, 0, len(f.Recurring))
	for _, rc := range f.Recurring {
		names = append(names, rc.Category)
	}
	return names
}

func (recurringSection) export(ctx context.Context, q rowQueryer, userID int, _ map[int]string, out *backupFile) error {
	return eachRow(ctx, q,
		`SELECT rx.amount, rx.description, c.name
		   FROM recurring_expenses rx JOIN categories c ON c.id = rx.category_id
		  WHERE rx.user_id = $1 ORDER BY rx.id`,
		[]interface{}{userID},
		func(rows *sql.Rows) error {
			var rc backupRecurring
			if err := rows.Scan(&rc.Amount, &rc.Description, &rc.Category); err != nil {
				return err
			}
			out.Recurring = append(out.Recurring, rc)
			return nil
		})
}

func (recurringSection) validate(f *backupFile, known map[string]bool, p *problemList) {
	for i := range f.Recurring {
		rc := &f.Recurring[i]
		rc.Category = strings.TrimSpace(rc.Category)
		rc.Description = strings.TrimSpace(rc.Description)
		amt, amtOK := normalizeAmount(rc.Amount)
		rc.Amount = amt
		switch {
		case !amtOK:
			p.add("Recurring %d: amount must be a number greater than zero", i+1)
		case !validName(rc.Category) || !known[rc.Category]:
			p.add("Recurring %d: category %q is not in the backup's categories", i+1, rc.Category)
		case len(rc.Description) > maxDescriptionLen:
			p.add("Recurring %d: description is too long (max %d characters)", i+1, maxDescriptionLen)
		}
	}
}

func (recurringSection) restore(ctx context.Context, tx *sql.Tx, userID int, f *backupFile, catIDs map[string]int, sum *backupSummary) error {
	dups := newDupTracker()
	if err := eachRow(ctx, tx,
		`SELECT category_id, amount, description FROM recurring_expenses WHERE user_id = $1`,
		[]interface{}{userID},
		func(rows *sql.Rows) error {
			var catID int
			var amt float64
			var desc string
			if err := rows.Scan(&catID, &amt, &desc); err != nil {
				return err
			}
			dups.addExisting(fmt.Sprintf("%d|%.2f|%s", catID, amt, desc))
			return nil
		}); err != nil {
		return fmt.Errorf("Failed to read existing recurring expenses")
	}

	for _, rc := range f.Recurring {
		catID := catIDs[rc.Category]
		if dups.isDuplicate(fmt.Sprintf("%d|%.2f|%s", catID, rc.Amount, rc.Description)) {
			sum.RecurringSkipped++
			continue
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO recurring_expenses (amount, description, category_id, user_id) VALUES ($1, $2, $3, $4)`,
			rc.Amount, rc.Description, catID, userID,
		); err != nil {
			return fmt.Errorf("Failed to save recurring expenses")
		}
		sum.RecurringImported++
	}
	return nil
}

// ---------------------------------------------------------------------------
// Spending groups
// ---------------------------------------------------------------------------

type groupSection struct{}

func (groupSection) size(f *backupFile) (int, int) { return len(f.SpendingGroups), maxBackupGroups }

func (groupSection) categories(f *backupFile) []string {
	var names []string
	for _, g := range f.SpendingGroups {
		names = append(names, g.Categories...)
	}
	return names
}

func (groupSection) export(ctx context.Context, q rowQueryer, userID int, catNames map[int]string, out *backupFile) error {
	return eachRow(ctx, q,
		`SELECT name, category_ids FROM spending_groups WHERE user_id = $1 ORDER BY id`,
		[]interface{}{userID},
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
		})
}

func (groupSection) validate(f *backupFile, known map[string]bool, p *problemList) {
	for i := range f.SpendingGroups {
		g := &f.SpendingGroups[i]
		g.Name = strings.TrimSpace(g.Name)
		if !validName(g.Name) {
			p.add("Group %d: name is required (max %d characters)", i+1, maxNameLen)
			continue
		}
		if len(g.Categories) == 0 {
			p.add("Group %d: must list at least one category", i+1)
			continue
		}
		for j := range g.Categories {
			g.Categories[j] = strings.TrimSpace(g.Categories[j])
			if !known[g.Categories[j]] {
				p.add("Group %d: category %q is not in the backup's categories", i+1, g.Categories[j])
			}
		}
	}
}

func (groupSection) restore(ctx context.Context, tx *sql.Tx, userID int, f *backupFile, catIDs map[string]int, sum *backupSummary) error {
	groupNames := make(map[string]bool)
	if err := eachRow(ctx, tx, `SELECT name FROM spending_groups WHERE user_id = $1`,
		[]interface{}{userID},
		func(rows *sql.Rows) error {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			groupNames[name] = true
			return nil
		}); err != nil {
		return fmt.Errorf("Failed to read existing spending groups")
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
			return fmt.Errorf("Failed to save spending groups")
		}
		sum.GroupsImported++
	}
	return nil
}
