package main

import (
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/lib/pq"
)

// ---------------------------------------------------------------------------
// Handlers: Categories
// ---------------------------------------------------------------------------

func (s *Server) getCategories(w http.ResponseWriter, r *http.Request) {
	cats, err := queryList(r.Context(), s.db,
		"SELECT id, name FROM categories WHERE user_id = $1 ORDER BY name",
		[]interface{}{userIDFromContext(r)},
		func(rows *sql.Rows, c *Category) error { return rows.Scan(&c.ID, &c.Name) })
	if err != nil {
		serverError(w, r, "Failed to fetch categories", err)
		return
	}
	jsonResponse(w, cats, http.StatusOK)
}

func (s *Server) createCategory(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var cat Category
	if err := json.NewDecoder(r.Body).Decode(&cat); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	name, msg := cleanName(cat.Name, "Category name")
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	cat.Name = name
	err := s.db.QueryRowContext(r.Context(),
		"INSERT INTO categories (name, user_id) VALUES ($1, $2) RETURNING id",
		cat.Name, userIDFromContext(r),
	).Scan(&cat.ID)
	if err != nil {
		if isUniqueViolation(err) {
			http.Error(w, "Category name already exists", http.StatusConflict)
			return
		}
		serverError(w, r, "Failed to create category", err)
		return
	}
	jsonResponse(w, cat, http.StatusCreated)
}

func (s *Server) updateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := idParam(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var payload struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	name, msg := cleanName(payload.Name, "Category name")
	if msg != "" {
		http.Error(w, msg, http.StatusBadRequest)
		return
	}
	var cat Category
	err := s.db.QueryRowContext(r.Context(),
		"UPDATE categories SET name = $1 WHERE id = $2 AND user_id = $3 RETURNING id, name",
		name, id, userIDFromContext(r),
	).Scan(&cat.ID, &cat.Name)
	switch {
	case isUniqueViolation(err):
		http.Error(w, "Category name already exists", http.StatusConflict)
	case isNoRows(err):
		http.Error(w, "Category not found", http.StatusNotFound)
	case err != nil:
		serverError(w, r, "Failed to update category", err)
	default:
		jsonResponse(w, cat, http.StatusOK)
	}
}

// deleteCategory deletes one or more categories in a single query.
// Accepts ?id=1&id=2&id=3 — all IDs must belong to the authenticated user.
func (s *Server) deleteCategory(w http.ResponseWriter, r *http.Request) {
	ids, ok := idsParam(w, r, "id", "at least one id is required", "invalid id value")
	if !ok {
		return
	}
	_, err := s.db.ExecContext(r.Context(),
		"DELETE FROM categories WHERE id = ANY($1) AND user_id = $2",
		pq.Array(ids), userIDFromContext(r),
	)
	if err != nil {
		if isForeignKeyViolation(err) {
			http.Error(w, "Cannot delete category with existing expenses", http.StatusConflict)
			return
		}
		serverError(w, r, "Failed to delete categories", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
