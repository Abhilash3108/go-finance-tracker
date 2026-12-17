package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

// Shared request validation and query-building helpers used by every handler.

// validateMoneyFields checks the fields shared by expenses and recurring
// templates and returns them normalised (amount rounded to the NUMERIC(12,2)
// column precision, description trimmed). A non-empty msg is a 400 message.
func validateMoneyFields(amount float64, description string, categoryID int) (amt float64, desc string, msg string) {
	amt, ok := normalizeAmount(amount)
	if !ok {
		return 0, "", "Amount must be greater than zero"
	}
	if categoryID == 0 {
		return 0, "", "CategoryID is required"
	}
	desc = strings.TrimSpace(description)
	if len(desc) > maxDescriptionLen {
		return 0, "", fmt.Sprintf("Description is too long (max %d characters)", maxDescriptionLen)
	}
	return amt, desc, ""
}

// Sane bounds for a user-chosen expense date: they catch typos such as year
// "0202" without restricting any realistic bookkeeping.
const (
	minExpenseYear = 1900
	maxExpenseYear = 2100
)

// cleanExpenseDate validates an optional YYYY-MM-DD date. An empty input is
// fine (the caller falls back to "now"); a non-empty msg is a 400 message.
func cleanExpenseDate(raw string) (date, msg string) {
	date = strings.TrimSpace(raw)
	if date == "" {
		return "", ""
	}
	t, err := time.Parse("2006-01-02", date)
	if err != nil {
		return "", "date must be YYYY-MM-DD"
	}
	if y := t.Year(); y < minExpenseYear || y > maxExpenseYear {
		return "", fmt.Sprintf("date must be between %d and %d", minExpenseYear, maxExpenseYear)
	}
	return date, ""
}

// cleanName trims a category/group name and checks its length. A non-empty msg
// is a 400 message; what names the field in it ("Category name").
func cleanName(raw, what string) (name, msg string) {
	name = strings.TrimSpace(raw)
	if name == "" {
		return "", what + " is required"
	}
	if len(name) > maxNameLen {
		return "", fmt.Sprintf("%s is too long (max %d characters)", what, maxNameLen)
	}
	return name, ""
}

// idParam reads the required positive integer ?id= query parameter.
func idParam(w http.ResponseWriter, r *http.Request) (int, bool) {
	raw := r.URL.Query().Get("id")
	if raw == "" {
		http.Error(w, "id query parameter is required", http.StatusBadRequest)
		return 0, false
	}
	id, err := strconv.Atoi(raw)
	if err != nil || id <= 0 {
		http.Error(w, "invalid id", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

// parseIDs converts repeated ?id= values into positive int64s, ready for
// pq.Array in an "= ANY($n)" clause.
func parseIDs(strs []string) ([]int64, error) {
	ids := make([]int64, 0, len(strs))
	for _, s := range strs {
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil || n <= 0 {
			return nil, fmt.Errorf("invalid id: %q", s)
		}
		ids = append(ids, n)
	}
	return ids, nil
}

// idsParam reads one or more positive integers from repeated ?key= values, or
// writes the 400 itself (emptyMsg when none are given, badMsg when one is invalid).
func idsParam(w http.ResponseWriter, r *http.Request, key, emptyMsg, badMsg string) ([]int64, bool) {
	raw := r.URL.Query()[key]
	if len(raw) == 0 {
		http.Error(w, emptyMsg, http.StatusBadRequest)
		return nil, false
	}
	ids, err := parseIDs(raw)
	if err != nil {
		http.Error(w, badMsg, http.StatusBadRequest)
		return nil, false
	}
	return ids, true
}

// ownsCategories reports whether every given category id belongs to userID.
// Prevents attaching another user's category to this user's rows.
func (s *Server) ownsCategories(ctx context.Context, userID int, ids ...int) bool {
	seen := make(map[int]struct{}, len(ids))
	uniq := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			uniq = append(uniq, int64(id))
		}
	}
	var n int
	err := s.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM categories WHERE user_id = $1 AND id = ANY($2)",
		userID, pq.Array(uniq),
	).Scan(&n)
	return err == nil && n == len(uniq)
}

// ---------------------------------------------------------------------------
// Query filters
// ---------------------------------------------------------------------------

// buildFilter builds an optional AND clause for year/month query parameters.
// startIdx is the next $N placeholder index (caller already used 1..startIdx-1).
//
// Years become created_at range predicates (not EXTRACT) so the
// (user_id, created_at) index can serve them. A non-nil error is a bad
// parameter and should be reported as 400.
func buildFilter(r *http.Request, alias string, startIdx int) (string, []interface{}, error) {
	q := r.URL.Query()
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}

	var args []interface{}
	var conditions []string
	idx := startIdx

	if years := q["year"]; len(years) > 0 {
		ranges := make([]string, 0, len(years))
		for _, raw := range years {
			y, err := strconv.Atoi(raw)
			if err != nil || y < 1 || y > 9999 {
				return "", nil, fmt.Errorf("invalid year %q", raw)
			}
			args = append(args, y)
			ranges = append(ranges, fmt.Sprintf(
				"(%[1]screated_at >= make_date($%[2]d, 1, 1)::timestamptz AND %[1]screated_at < make_date($%[2]d + 1, 1, 1)::timestamptz)",
				prefix, idx))
			idx++
		}
		conditions = append(conditions, "("+strings.Join(ranges, " OR ")+")")
	}
	if raw := q.Get("month"); raw != "" {
		m, err := strconv.Atoi(raw)
		if err != nil || m < 1 || m > 12 {
			return "", nil, fmt.Errorf("invalid month %q", raw)
		}
		args = append(args, m)
		conditions = append(conditions, fmt.Sprintf("EXTRACT(MONTH FROM %screated_at) = $%d", prefix, idx))
	}
	if len(conditions) == 0 {
		return "", nil, nil
	}
	return " AND " + strings.Join(conditions, " AND "), args, nil
}

// buildDateRange builds an optional AND clause from ?from= / ?to= (YYYY-MM-DD,
// both inclusive). startIdx is the next free $N placeholder.
func buildDateRange(r *http.Request, alias string, startIdx int) (string, []interface{}, error) {
	prefix := ""
	if alias != "" {
		prefix = alias + "."
	}
	var conditions []string
	var args []interface{}
	idx := startIdx

	if from := r.URL.Query().Get("from"); from != "" {
		if _, err := time.Parse("2006-01-02", from); err != nil {
			return "", nil, fmt.Errorf("invalid 'from' date — use YYYY-MM-DD")
		}
		args = append(args, from)
		conditions = append(conditions, fmt.Sprintf("%screated_at >= $%d::date", prefix, idx))
		idx++
	}
	if to := r.URL.Query().Get("to"); to != "" {
		if _, err := time.Parse("2006-01-02", to); err != nil {
			return "", nil, fmt.Errorf("invalid 'to' date — use YYYY-MM-DD")
		}
		args = append(args, to)
		conditions = append(conditions, fmt.Sprintf("%screated_at < ($%d::date + INTERVAL '1 day')", prefix, idx))
	}
	if len(conditions) == 0 {
		return "", nil, nil
	}
	return " AND " + strings.Join(conditions, " AND "), args, nil
}

// toInt64Array / fromInt64Array convert between []int and the pq array type
// used for PostgreSQL integer[] columns (pq cannot scan into []int directly).
func toInt64Array(ids []int) pq.Int64Array {
	out := make(pq.Int64Array, len(ids))
	for i, v := range ids {
		out[i] = int64(v)
	}
	return out
}

func fromInt64Array(a pq.Int64Array) []int {
	out := make([]int, len(a))
	for i, v := range a {
		out[i] = int(v)
	}
	return out
}

// queryList runs a query and returns every row mapped by scan. The result is
// never nil, so it always encodes as a JSON array.
func queryList[T any](ctx context.Context, q rowQueryer, query string, args []interface{}, scan func(*sql.Rows, *T) error) ([]T, error) {
	out := []T{}
	err := eachRow(ctx, q, query, args, func(rows *sql.Rows) error {
		var v T
		if err := scan(rows, &v); err != nil {
			return err
		}
		out = append(out, v)
		return nil
	})
	return out, err
}
