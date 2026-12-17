package main

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/lib/pq"
)

// ---------------------------------------------------------------------------
// Spending Groups
// ---------------------------------------------------------------------------

func (s *Server) listSpendingGroups(w http.ResponseWriter, r *http.Request) {
	groups, err := queryList(r.Context(), s.db,
		`SELECT id, name, category_ids FROM spending_groups WHERE user_id = $1 ORDER BY id ASC`,
		[]interface{}{userIDFromContext(r)},
		func(rows *sql.Rows, g *SpendingGroup) error {
			// category_ids is a PostgreSQL integer array.
			var ids pq.Int64Array
			if err := rows.Scan(&g.ID, &g.Name, &ids); err != nil {
				return err
			}
			g.CategoryIDs = fromInt64Array(ids)
			return nil
		})
	if err != nil {
		serverError(w, r, "Failed to fetch spending groups", err)
		return
	}
	jsonResponse(w, groups, http.StatusOK)
}

func (s *Server) createSpendingGroup(w http.ResponseWriter, r *http.Request) {
	userID := userIDFromContext(r)
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var body struct {
		Name        string `json:"name"`
		CategoryIDs []int  `json:"categoryIds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Invalid body", http.StatusBadRequest)
		return
	}
	name, msg := cleanName(body.Name, "Group name")
	if msg != "" {
		http.Error(w, "Invalid body", http.StatusBadRequest)
		return
	}
	if len(body.CategoryIDs) == 0 {
		http.Error(w, "categoryIds must not be empty", http.StatusBadRequest)
		return
	}
	if !s.ownsCategories(r.Context(), userID, body.CategoryIDs...) {
		http.Error(w, "Invalid category", http.StatusBadRequest)
		return
	}
	var g SpendingGroup
	var ids pq.Int64Array
	err := s.db.QueryRowContext(r.Context(),
		`INSERT INTO spending_groups (user_id, name, category_ids)
		 VALUES ($1, $2, $3)
		 RETURNING id, name, category_ids`,
		userID, name, toInt64Array(body.CategoryIDs),
	).Scan(&g.ID, &g.Name, &ids)
	if err != nil {
		serverError(w, r, "Failed to create spending group", err)
		return
	}
	g.CategoryIDs = fromInt64Array(ids)
	jsonResponse(w, g, http.StatusCreated)
}

func (s *Server) deleteSpendingGroup(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	res, err := s.db.ExecContext(r.Context(),
		`DELETE FROM spending_groups WHERE id = $1 AND user_id = $2`,
		id, userIDFromContext(r),
	)
	if err != nil {
		serverError(w, r, "Failed to delete spending group", err)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		http.Error(w, "Not found", http.StatusNotFound)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
