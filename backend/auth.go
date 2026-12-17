package main

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

// ---------------------------------------------------------------------------
// Cookie helpers
// ---------------------------------------------------------------------------

const refreshCookieName = "__Host-refresh"

// setRefreshCookie writes the refresh token as an HttpOnly, Secure,
// SameSite=Lax cookie so it is never accessible to JavaScript.
//
// SameSite=Lax (not Strict) is intentional:
//   - Strict blocks the cookie on ALL navigations that originate outside the
//     site (bookmarks, address bar, links from other tabs). This causes the
//     session to appear expired every time the user reopens the app cold.
//   - Lax blocks the cookie on cross-site sub-resource requests and POSTs
//     (the only vectors CSRF exploits), but allows it on top-level GET
//     navigations — so session restore on app open works correctly.
//   - CSRF is not a concern for this app's auth scheme regardless: the
//     protected data endpoints require an Authorization: Bearer header, which
//     browsers never send automatically — only the cookie travels automatically.
//
// __Host- prefix requires Secure + no Domain + Path=/ — enforced by browsers.
func setRefreshCookie(w http.ResponseWriter, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    token,
		Path:     "/",
		Expires:  exp,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// clearRefreshCookie expires the cookie immediately on logout.
func clearRefreshCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     refreshCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   true,
		SameSite: http.SameSiteLaxMode,
	})
}

// ---------------------------------------------------------------------------
// Auth Handlers
// ---------------------------------------------------------------------------

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	if req.Email == "" || len(req.Password) < 6 || len(req.Password) > 72 {
		http.Error(w, "Valid email and password (6–72 chars) are required", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		http.Error(w, "Failed to hash password", http.StatusInternalServerError)
		return
	}

	var user User
	err = s.db.QueryRowContext(r.Context(),
		"INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email",
		req.Email, string(hash),
	).Scan(&user.ID, &user.Email)
	if err != nil {
		if isUniqueViolation(err) {
			http.Error(w, "Email already registered", http.StatusConflict)
			return
		}
		serverError(w, r, "Failed to create user", err)
		return
	}

	accessToken, refreshToken, exp, err := s.issueTokenPair(r.Context(), user.ID, user.Email)
	if err != nil {
		serverError(w, r, "Failed to generate tokens", err)
		return
	}
	setRefreshCookie(w, refreshToken, exp)
	jsonResponse(w, map[string]interface{}{
		"accessToken": accessToken,
		"user":        user,
	}, http.StatusCreated)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}
	req.Email = strings.TrimSpace(strings.ToLower(req.Email))

	var user User
	var hash string
	err := s.db.QueryRowContext(r.Context(),
		"SELECT id, email, password_hash FROM users WHERE email = $1",
		req.Email,
	).Scan(&user.ID, &user.Email, &hash)
	if err != nil {
		// Consistent error — don't reveal whether the email exists. Spend the
		// same bcrypt time as a real check so response timing doesn't either.
		_ = bcrypt.CompareHashAndPassword(dummyPasswordHash(), []byte(req.Password))
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)); err != nil {
		http.Error(w, "Invalid email or password", http.StatusUnauthorized)
		return
	}

	accessToken, refreshToken, exp, err := s.issueTokenPair(r.Context(), user.ID, user.Email)
	if err != nil {
		serverError(w, r, "Failed to generate tokens", err)
		return
	}
	setRefreshCookie(w, refreshToken, exp)
	jsonResponse(w, map[string]interface{}{
		"accessToken": accessToken,
		"user":        user,
	}, http.StatusOK)
}

// handleRefresh validates the incoming refresh token against the hash stored
// in the DB, issues a new token pair (rotation), and saves the new hash.
// The old refresh token is immediately invalidated — replaying it returns 401.
// The refresh token is read from the HttpOnly __Host-refresh cookie (never from
// the request body) so it is never accessible to JavaScript on the client.
func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {

	// Read token from HttpOnly cookie — not from the request body.
	cookie, err := r.Cookie(refreshCookieName)
	if err != nil || cookie.Value == "" {
		http.Error(w, "Refresh token missing", http.StatusUnauthorized)
		return
	}
	refreshTokenStr := cookie.Value

	// 1. Verify JWT signature and type claim.
	userID, email, err := s.parseRefreshToken(refreshTokenStr)
	if err != nil {
		http.Error(w, "Invalid or expired refresh token", http.StatusUnauthorized)
		return
	}

	// 2. Verify hash matches what is stored in the DB (revocation check).
	incoming := hashToken(refreshTokenStr)
	var storedHash sql.NullString
	var storedExp sql.NullTime
	err = s.db.QueryRowContext(r.Context(),
		"SELECT refresh_token_hash, refresh_token_exp FROM users WHERE id = $1",
		userID,
	).Scan(&storedHash, &storedExp)
	if err != nil || !storedHash.Valid || storedHash.String != incoming {
		http.Error(w, "Refresh token has been revoked", http.StatusUnauthorized)
		return
	}
	if storedExp.Valid && time.Now().After(storedExp.Time) {
		http.Error(w, "Refresh token has expired", http.StatusUnauthorized)
		return
	}

	// 3. Issue new pair and rotate the stored hash. The UPDATE only succeeds if
	// the stored hash is still the one we just verified, so when two requests
	// present the same token at once exactly one wins; the loser is rejected
	// exactly like a replayed token.
	accessToken, newRefreshToken, exp, err := s.signTokenPair(userID, email)
	if err != nil {
		serverError(w, r, "Failed to generate tokens", err)
		return
	}
	res, err := s.db.ExecContext(r.Context(),
		`UPDATE users SET refresh_token_hash = $1, refresh_token_exp = $2
		  WHERE id = $3 AND refresh_token_hash = $4`,
		hashToken(newRefreshToken), exp, userID, incoming,
	)
	if err != nil {
		serverError(w, r, "Failed to generate tokens", err)
		return
	}
	if n, _ := res.RowsAffected(); n != 1 {
		http.Error(w, "Refresh token has been revoked", http.StatusUnauthorized)
		return
	}
	setRefreshCookie(w, newRefreshToken, exp)
	jsonResponse(w, map[string]string{
		"accessToken": accessToken,
	}, http.StatusOK)
}

// handleLogout clears the stored refresh token hash so the token is immediately
// revoked server-side even before its JWT expiry, and expires the HttpOnly cookie.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {

	// Best-effort server-side revocation from the HttpOnly cookie.
	if cookie, err := r.Cookie(refreshCookieName); err == nil && cookie.Value != "" {
		if userID, _, err := s.parseRefreshToken(cookie.Value); err == nil {
			// Detached from the request: revocation must finish even if the
			// client disconnects right after sending logout.
			if _, err := s.db.ExecContext(context.WithoutCancel(r.Context()),
				"UPDATE users SET refresh_token_hash = NULL, refresh_token_exp = NULL WHERE id = $1",
				userID,
			); err != nil {
				log.Printf("logout: failed to revoke refresh token for user %d: %v", userID, err)
			}
		}
	}

	clearRefreshCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Token Helpers
// ---------------------------------------------------------------------------

// hashToken returns the hex-encoded SHA-256 hash of a token string.
// Storing a hash (not the token itself) means a DB breach doesn't expose
// usable refresh tokens.
func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// signTokenPair generates a new access + refresh JWT pair without touching the
// database. It returns the refresh expiry so the caller can set the cookie.
func (s *Server) signTokenPair(userID int, email string) (accessToken, refreshToken string, exp time.Time, err error) {
	now := time.Now()

	// Access token — short-lived, carries user ID and email so the client
	// can restore the session from localStorage without an extra API call.
	accessClaims := jwt.MapClaims{
		"sub":   userID,
		"email": email,
		"type":  "access",
		"iat":   now.Unix(),
		"exp":   now.Add(accessTokenTTL).Unix(),
	}
	at := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims)
	accessToken, err = at.SignedString(s.jwtSecret)
	if err != nil {
		return
	}

	// Refresh token — long-lived, carries email so /refresh needs no DB lookup.
	exp = now.Add(refreshTokenTTL)
	refreshClaims := jwt.MapClaims{
		"sub":   userID,
		"email": email,
		"type":  "refresh",
		"iat":   now.Unix(),
		"exp":   exp.Unix(),
	}
	rt := jwt.NewWithClaims(jwt.SigningMethodHS256, refreshClaims)
	refreshToken, err = rt.SignedString(s.jwtSecret)
	return
}

// issueTokenPair signs a new pair for login/register and stores the refresh
// token hash (the revocation record), replacing any previous session.
func (s *Server) issueTokenPair(ctx context.Context, userID int, email string) (accessToken, refreshToken string, exp time.Time, err error) {
	accessToken, refreshToken, exp, err = s.signTokenPair(userID, email)
	if err != nil {
		return
	}
	_, err = s.db.ExecContext(ctx,
		"UPDATE users SET refresh_token_hash = $1, refresh_token_exp = $2 WHERE id = $3",
		hashToken(refreshToken), exp, userID,
	)
	return
}

// dummyPasswordHash is a throwaway bcrypt hash compared against when a login
// names an unknown email, so that path costs the same as a wrong password.
var dummyPasswordHash = sync.OnceValue(func() []byte {
	h, _ := bcrypt.GenerateFromPassword([]byte("timing-equaliser"), bcrypt.DefaultCost)
	return h
})

// parseAccessToken validates a token and returns the user ID.
// Rejects tokens whose "type" claim is not "access".
func (s *Server) parseAccessToken(tokenStr string) (int, error) {
	token, err := jwt.Parse(tokenStr, s.keyFunc)
	if err != nil || !token.Valid {
		return 0, fmt.Errorf("invalid token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["type"] != "access" {
		return 0, fmt.Errorf("wrong token type")
	}
	sub, ok := claims["sub"].(float64)
	if !ok {
		return 0, fmt.Errorf("invalid sub claim")
	}
	return int(sub), nil
}

// parseRefreshToken validates a refresh token and returns the user ID and email.
// Rejects tokens whose "type" claim is not "refresh".
func (s *Server) parseRefreshToken(tokenStr string) (int, string, error) {
	token, err := jwt.Parse(tokenStr, s.keyFunc)
	if err != nil || !token.Valid {
		return 0, "", fmt.Errorf("invalid token")
	}
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok || claims["type"] != "refresh" {
		return 0, "", fmt.Errorf("wrong token type")
	}
	sub, ok := claims["sub"].(float64)
	if !ok {
		return 0, "", fmt.Errorf("invalid sub claim")
	}
	email, _ := claims["email"].(string)
	return int(sub), email, nil
}
