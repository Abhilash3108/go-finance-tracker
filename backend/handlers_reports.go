package main

import (
	"database/sql"
	"fmt"
	"net/http"

	"github.com/lib/pq"
)

// ---------------------------------------------------------------------------
// Handlers: Reports
// ---------------------------------------------------------------------------

// reportExclusions maps each repeatable exclusion query parameter to the
// condition it adds; %d is the placeholder of its id array. Spending groups are
// resolved inside the report query, so there is no extra round trip, and only
// the user's own ($1) groups count. Unknown ids exclude nothing.
var reportExclusions = []struct{ param, condition string }{
	{"excludeCategory", " AND e.category_id <> ALL($%d)"},
	{"excludeGroup", " AND NOT EXISTS (SELECT 1 FROM spending_groups g" +
		" WHERE g.id = ANY($%d) AND g.user_id = $1 AND e.category_id = ANY(g.category_ids))"},
}

// buildReportFilter is the filter shared by the Overview reports: buildFilter's
// year/month bounds plus the reportExclusions. The caller's query must alias
// expenses as e and bind the user id as $1.
func buildReportFilter(r *http.Request) (string, []interface{}, error) {
	clause, args, err := buildFilter(r, "e", 2)
	if err != nil {
		return "", nil, err
	}
	for _, x := range reportExclusions {
		raw := r.URL.Query()[x.param]
		if len(raw) == 0 {
			continue
		}
		ids, err := parseIDs(raw)
		if err != nil {
			return "", nil, fmt.Errorf("invalid %s value", x.param)
		}
		clause += fmt.Sprintf(x.condition, len(args)+2)
		args = append(args, pq.Array(ids))
	}
	return clause, args, nil
}

func (s *Server) getMonthlySummary(w http.ResponseWriter, r *http.Request) {
	filterClause, filterArgs, err := buildReportFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	args := append([]interface{}{userIDFromContext(r)}, filterArgs...)

	sums, err := queryList(r.Context(), s.db,
		"SELECT date_trunc('month', e.created_at)::date AS month, SUM(e.amount) AS total"+
			" FROM expenses e WHERE e.user_id = $1"+filterClause+" GROUP BY month ORDER BY month ASC",
		args,
		func(rows *sql.Rows, m *MonthlySummary) error { return rows.Scan(&m.Month, &m.TotalAmount) })
	if err != nil {
		serverError(w, r, "Failed to fetch monthly summary", err)
		return
	}
	jsonResponse(w, sums, http.StatusOK)
}

func (s *Server) getCategoryPercentage(w http.ResponseWriter, r *http.Request) {
	filterClause, filterArgs, err := buildReportFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	args := append([]interface{}{userIDFromContext(r)}, filterArgs...)

	query := fmt.Sprintf(`
		WITH FilteredExpenses AS (
			SELECT amount, category_id, EXTRACT(YEAR FROM created_at)::int AS yr
			FROM expenses e
			WHERE e.user_id = $1%s
		),
		YearlyTotals AS (
			SELECT yr, SUM(amount) AS total FROM FilteredExpenses GROUP BY yr
		)
		SELECT
			fe.yr,
			c.name,
			SUM(fe.amount),
			(SUM(fe.amount) / NULLIF(yt.total, 0)) * 100
		FROM FilteredExpenses fe
		JOIN categories c    ON fe.category_id = c.id
		JOIN YearlyTotals yt ON yt.yr = fe.yr
		GROUP BY fe.yr, c.name, yt.total
		ORDER BY fe.yr, c.name`, filterClause)

	res, err := queryList(r.Context(), s.db, query, args,
		func(rows *sql.Rows, res *Result) error {
			return rows.Scan(&res.Year, &res.CategoryName, &res.TotalAmount, &res.Percentage)
		})
	if err != nil {
		serverError(w, r, "Failed to fetch category percentages", err)
		return
	}
	jsonResponse(w, res, http.StatusOK)
}

// getCategoryBreakdown returns per-category monthly totals and all-time totals
// for a user-selected set of category IDs, with an optional date range filter.
//
// Query params:
//
//	?categories=1&categories=2   — required: one or more category IDs to include
//	?from=YYYY-MM-DD             — optional: include expenses on or after this date
//	?to=YYYY-MM-DD               — optional: include expenses on or before this date
//
// A single SQL query groups by category_id + month so the DB does all the work.
// The Go layer assembles the flat rows into the nested CategoryBreakdown slice.
func (s *Server) getCategoryBreakdown(w http.ResponseWriter, r *http.Request) {
	catIDs, ok := idsParam(w, r, "categories",
		"at least one categories param is required", "invalid categories value")
	if !ok {
		return
	}
	rangeClause, rangeArgs, err := buildDateRange(r, "e", 3)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	args := append([]interface{}{userIDFromContext(r), pq.Array(catIDs)}, rangeArgs...)

	// One query: group by category + month, compute SUM per group.
	// The allTimeTotal is computed as a window function over the category
	// so we don't need a second query or a second pass in Go.
	query := `
		SELECT
			c.id,
			c.name,
			date_trunc('month', e.created_at)::date AS month,
			SUM(e.amount)                            AS monthly_total,
			SUM(SUM(e.amount)) OVER (PARTITION BY c.id) AS all_time_total
		FROM expenses e
		JOIN categories c ON e.category_id = c.id
		WHERE e.user_id = $1
		  AND e.category_id = ANY($2)
		  ` + rangeClause + `
		GROUP BY c.id, c.name, month
		ORDER BY c.name ASC, month ASC`

	result := []CategoryBreakdown{}
	// Rows arrive ordered by category, so a new category starts whenever the
	// id changes — no map needed.
	err = eachRow(r.Context(), s.db, query, args, func(rows *sql.Rows) error {
		var (
			catID        int
			catName      string
			month        string
			monthlyTotal float64
			allTimeTotal float64
		)
		if err := rows.Scan(&catID, &catName, &month, &monthlyTotal, &allTimeTotal); err != nil {
			return err
		}
		if n := len(result); n == 0 || result[n-1].CategoryID != catID {
			result = append(result, CategoryBreakdown{
				CategoryID:   catID,
				CategoryName: catName,
				AllTimeTotal: allTimeTotal,
				Monthly:      []CategoryMonthly{},
			})
		}
		last := &result[len(result)-1]
		last.Monthly = append(last.Monthly, CategoryMonthly{Month: month, Total: monthlyTotal})
		return nil
	})
	if err != nil {
		serverError(w, r, "Failed to fetch category breakdown", err)
		return
	}
	jsonResponse(w, result, http.StatusOK)
}
