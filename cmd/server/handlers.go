package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"strconv"
	"time"
)

// queryTimeout bounds how long a single request's DB calls may hold a
// pooled connection, independent of the client's own connection lifetime.
// Without this, a hung Postgres query would hold its pooled connection
// indefinitely, shrinking the pool available to every other request.
const queryTimeout = 5 * time.Second

// App holds the DB handle and the prepared statements shared by every
// request. *sql.Stmt is safe for concurrent use, so a single App can be
// shared across all goroutines spawned by the HTTP server.
type App struct {
	DB              *sql.DB
	StmtFollowerIDs *sql.Stmt // SELECT follower_user_id FROM follows WHERE followee_user_id = $1
	StmtUserByID    *sql.Stmt // SELECT id, name FROM users WHERE id = $1
	StmtJoined      *sql.Stmt // SELECT u.id, u.name FROM follows f JOIN users u ... WHERE f.followee_user_id = $1
}

type follower struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type followersResponse struct {
	Followers []follower `json:"followers"`
}

// HandleSimple implements the N+1 pattern: one query to list follower ids,
// then one additional query per follower id to fetch its name.
func (a *App) HandleSimple(w http.ResponseWriter, r *http.Request) {
	n, ok := writeRange(w, r)
	if !ok {
		return
	}
	followeeID := rand.IntN(n) + 1
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	rows, err := a.StmtFollowerIDs.QueryContext(ctx, followeeID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	var followerIDs []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		followerIDs = append(followerIDs, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	followers := make([]follower, 0, len(followerIDs))
	for _, id := range followerIDs {
		var f follower
		if err := a.StmtUserByID.QueryRowContext(ctx, id).Scan(&f.ID, &f.Name); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		followers = append(followers, f)
	}

	writeJSON(w, followersResponse{Followers: followers})
}

// HandleJoined implements the single-query pattern via a JOIN.
func (a *App) HandleJoined(w http.ResponseWriter, r *http.Request) {
	n, ok := writeRange(w, r)
	if !ok {
		return
	}
	followeeID := rand.IntN(n) + 1
	ctx, cancel := context.WithTimeout(r.Context(), queryTimeout)
	defer cancel()

	rows, err := a.StmtJoined.QueryContext(ctx, followeeID)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	followers := make([]follower, 0)
	for rows.Next() {
		var f follower
		if err := rows.Scan(&f.ID, &f.Name); err != nil {
			rows.Close()
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		followers = append(followers, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, followersResponse{Followers: followers})
}

// writeRange parses and validates the "range" query parameter, writing a
// 400 response itself and returning ok=false if invalid.
func writeRange(w http.ResponseWriter, r *http.Request) (n int, ok bool) {
	raw := r.URL.Query().Get("range")
	if raw == "" {
		writeJSONError(w, http.StatusBadRequest, "range query parameter is required")
		return 0, false
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "range must be an integer")
		return 0, false
	}
	if n <= 0 {
		writeJSONError(w, http.StatusBadRequest, "range must be a positive integer")
		return 0, false
	}
	return n, true
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg})
}
