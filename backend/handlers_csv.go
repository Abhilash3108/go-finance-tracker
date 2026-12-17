package main

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ---------------------------------------------------------------------------
// Handlers: CSV import / export
// ---------------------------------------------------------------------------

// Import limits. Rows are inserted in batches, so these mainly bound memory and
// request time.
const (
	maxImportRows  = 1000
	maxImportBytes = 2 << 20
)

type importRow struct {
	amount float64
	desc   string
	cat    string
	date   string
}

type importSummary struct {
	Imported          int `json:"imported"`
	Skipped           int `json:"skipped"`
	CategoriesCreated int `json:"categoriesCreated"`
}

// parseImportCSV reads and validates an expense CSV (same columns as the
// export: ID, Amount, Description, Category, Date — ID is ignored). A non-nil
// error is a file-level problem (bad header, too many rows); problems lists
// per-row validation failures and means nothing should be imported.
func parseImportCSV(body io.Reader) (rows []importRow, problems []string, err error) {
	cr := csv.NewReader(body)
	cr.FieldsPerRecord = -1
	header, err := cr.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("Empty or invalid CSV file")
	}
	col := make(map[string]int, len(header))
	for i, h := range header {
		col[strings.ToLower(strings.TrimSpace(strings.TrimPrefix(h, "\ufeff")))] = i
	}
	amtCol, okAmt := col["amount"]
	catCol, okCat := col["category"]
	dateCol, okDate := col["date"]
	descCol, hasDesc := col["description"]
	if !okAmt || !okCat || !okDate {
		return nil, nil, fmt.Errorf("CSV must have Amount, Category and Date columns")
	}
	field := func(rec []string, i int) string {
		if i < len(rec) {
			return strings.TrimSpace(rec[i])
		}
		return ""
	}

	var p problemList
	for line := 2; ; line++ {
		rec, rerr := cr.Read()
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, nil, fmt.Errorf("Invalid CSV near row %d", line)
		}
		if len(rows) >= maxImportRows {
			return nil, nil, fmt.Errorf("Too many rows — limit is %d per import", maxImportRows)
		}
		row := importRow{cat: csvUnsafe(field(rec, catCol)), date: field(rec, dateCol)}
		if hasDesc {
			row.desc = csvUnsafe(field(rec, descCol))
		}
		raw, perr := strconv.ParseFloat(field(rec, amtCol), 64)
		amt, amtOK := normalizeAmount(raw)
		switch {
		case perr != nil || !amtOK:
			p.add("Row %d: amount must be a number greater than zero", line)
		case !validName(row.cat):
			p.add("Row %d: category is required (max %d characters)", line, maxNameLen)
		case len(row.desc) > maxDescriptionLen:
			p.add("Row %d: description is too long (max %d characters)", line, maxDescriptionLen)
		default:
			if _, derr := time.Parse("2006-01-02", row.date); derr != nil {
				p.add("Row %d: date must be YYYY-MM-DD", line)
			} else {
				row.amount = amt
				rows = append(rows, row)
			}
		}
	}
	return rows, p.items, nil
}

// insertImportRows writes the rows inside tx for userID. Categories are matched
// by name and created if missing. Rows identical to ones already stored (same
// category, amount, description and date) are skipped, so re-importing an
// exported file does not duplicate anything. Error messages are safe to show.
func insertImportRows(ctx context.Context, tx *sql.Tx, userID int, rows []importRow) (importSummary, error) {
	var sum importSummary
	catIDs := make(map[string]int)
	candidates := make([]pendingExpense, 0, len(rows))

	for _, row := range rows {
		catID, ok := catIDs[row.cat]
		if !ok {
			id, created, err := resolveCategory(ctx, tx, userID, row.cat)
			if err != nil {
				return sum, fmt.Errorf("Failed to resolve category")
			}
			catID = id
			catIDs[row.cat] = id
			if created {
				sum.CategoriesCreated++
			}
		}
		candidates = append(candidates, pendingExpense{amount: row.amount, desc: row.desc, catID: catID, date: row.date})
	}

	imported, skipped, err := storeNewExpenses(ctx, tx, userID, candidates)
	switch {
	case errors.Is(err, errReadExisting):
		return sum, fmt.Errorf("Failed to check for duplicates")
	case err != nil:
		return sum, fmt.Errorf("Failed to save expenses")
	}
	sum.Imported, sum.Skipped = imported, skipped
	return sum, nil
}

// importExpenses handles POST /api/expenses/import. Either every row is
// imported or none is (single transaction).
func (s *Server) importExpenses(w http.ResponseWriter, r *http.Request) {
	// Server-wide WriteTimeout is 30s; allow this one handler more headroom.
	// Error ignored: if w is wrapped and cannot be extended, the default applies.
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(60 * time.Second))
	userID := userIDFromContext(r)
	r.Body = http.MaxBytesReader(w, r.Body, maxImportBytes)

	rows, problems, err := parseImportCSV(r.Body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if len(problems) > 0 {
		jsonResponse(w, map[string]interface{}{
			"error":    "CSV has invalid rows — nothing was imported",
			"problems": problems,
		}, http.StatusBadRequest)
		return
	}
	if len(rows) == 0 {
		http.Error(w, "CSV has no data rows", http.StatusBadRequest)
		return
	}

	tx, err := s.db.BeginTx(r.Context(), nil)
	if err != nil {
		serverError(w, r, "Failed to start import", err)
		return
	}
	defer tx.Rollback()

	summary, err := insertImportRows(r.Context(), tx, userID, rows)
	if err != nil {
		serverError(w, r, err.Error(), err)
		return
	}
	if err := tx.Commit(); err != nil {
		serverError(w, r, "Failed to commit import", err)
		return
	}
	jsonResponse(w, summary, http.StatusOK)
}

// csvFormulaChars start a cell that spreadsheet apps would evaluate as a formula.
const csvFormulaChars = "=+-@\t\r"

// csvSafe defuses formula injection in exported cells by prefixing an apostrophe
// (spreadsheets hide it). csvUnsafe undoes it on import so an exported file
// re-imports unchanged. A value is escaped when, after any leading
// apostrophes, it starts with a formula character; that includes values that
// already look escaped ("'=x"), which keeps the round trip lossless.
func csvSafe(s string) string {
	if startsLikeFormula(s) {
		return "'" + s
	}
	return s
}

func csvUnsafe(s string) string {
	if len(s) > 1 && s[0] == '\'' && startsLikeFormula(s[1:]) {
		return s[1:]
	}
	return s
}

// startsLikeFormula reports whether s, ignoring leading apostrophes, begins
// with a character a spreadsheet would treat as the start of a formula.
func startsLikeFormula(s string) bool {
	i := 0
	for i < len(s) && s[i] == '\'' {
		i++
	}
	return i < len(s) && strings.IndexByte(csvFormulaChars, s[i]) >= 0
}

// exportExpenses streams a CSV file of all expenses for the authenticated user
// within an optional date range.
//
// Query params (both optional, format YYYY-MM-DD):
//
//	?from=2024-01-01   — include expenses on or after this date
//	?to=2024-12-31     — include expenses on or before this date
//
// Response: text/csv with Content-Disposition: attachment so the browser
// triggers a file download rather than rendering in-page.
func (s *Server) exportExpenses(w http.ResponseWriter, r *http.Request) {
	rangeClause, rangeArgs, err := buildDateRange(r, "e", 2)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	args := append([]interface{}{userIDFromContext(r)}, rangeArgs...)

	rows, err := s.db.QueryContext(r.Context(),
		"SELECT e.id, e.amount, COALESCE(e.description, ''), c.name, e.created_at"+
			" FROM expenses e JOIN categories c ON e.category_id = c.id"+
			" WHERE e.user_id = $1"+rangeClause+" ORDER BY e.created_at DESC, e.id DESC",
		args...,
	)
	if err != nil {
		serverError(w, r, "Failed to query expenses", err)
		return
	}
	defer rows.Close()

	// Build filename: expenses_YYYYMMDD_YYYYMMDD.csv or expenses_all.csv
	fromQ := r.URL.Query().Get("from")
	toQ := r.URL.Query().Get("to")
	var filename string
	switch {
	case fromQ != "" && toQ != "":
		filename = fmt.Sprintf("expenses_%s_%s.csv",
			strings.ReplaceAll(fromQ, "-", ""),
			strings.ReplaceAll(toQ, "-", ""))
	case fromQ != "":
		filename = fmt.Sprintf("expenses_from_%s.csv", strings.ReplaceAll(fromQ, "-", ""))
	case toQ != "":
		filename = fmt.Sprintf("expenses_to_%s.csv", strings.ReplaceAll(toQ, "-", ""))
	default:
		filename = "expenses_all.csv"
	}

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	// Prevent Caddy / nginx from buffering the whole response before sending.
	w.Header().Set("X-Content-Type-Options", "nosniff")

	cw := csv.NewWriter(w)
	// Header row
	if err := cw.Write([]string{"ID", "Amount", "Description", "Category", "Date"}); err != nil {
		return
	}

	for rows.Next() {
		var (
			id          int
			amount      float64
			description string
			category    string
			createdAt   time.Time
		)
		if err := rows.Scan(&id, &amount, &description, &category, &createdAt); err != nil {
			log.Printf("expenses export: scan failed after headers were sent: %v", err)
			return
		}
		if err := cw.Write([]string{
			strconv.Itoa(id),
			strconv.FormatFloat(amount, 'f', 2, 64),
			csvSafe(description),
			csvSafe(category),
			createdAt.Format("2006-01-02"),
		}); err != nil {
			return
		}
	}
	cw.Flush()
	// The 200 status is already sent, so a late failure can only be logged.
	if err := rows.Err(); err != nil {
		log.Printf("expenses export: query failed mid-stream: %v", err)
	}
}
