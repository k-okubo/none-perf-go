// Command server runs the N+1-vs-JOIN benchmark API:
//
//	GET /simple?range=X  - 1 + N queries (N+1 pattern)
//	GET /joined?range=X  - 1 query (JOIN pattern)
package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"none-perf-go/internal/dbconfig"
)

func main() {
	cfg := dbconfig.FromEnv()

	db, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		log.Fatalf("open %s: %v", cfg.DBName, err)
	}
	defer db.Close()

	// Bound the pool so a request burst can't open unlimited connections
	// to Postgres, and keep idle connections warm (MaxIdleConns ==
	// MaxOpenConns) so they aren't closed and their server-side prepared
	// statements lost between bursts. ConnMaxLifetime/ConnMaxIdleTime are
	// left unlimited: this is a long-running benchmark server, not a
	// short-lived process needing periodic connection recycling.
	db.SetMaxOpenConns(cfg.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MaxOpenConns)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)

	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(pingCtx); err != nil {
		log.Fatalf("ping %s: %v", cfg.DBName, err)
	}

	ctx := context.Background()
	stmtFollowerIDs, err := db.PrepareContext(ctx,
		"SELECT follower_user_id FROM follows WHERE followee_user_id = $1")
	if err != nil {
		log.Fatalf("prepare follower ids statement: %v", err)
	}
	stmtUserByID, err := db.PrepareContext(ctx,
		"SELECT id, name FROM users WHERE id = $1")
	if err != nil {
		log.Fatalf("prepare user by id statement: %v", err)
	}
	stmtJoined, err := db.PrepareContext(ctx, `
		SELECT u.id, u.name
		FROM follows f
		JOIN users u ON u.id = f.follower_user_id
		WHERE f.followee_user_id = $1`)
	if err != nil {
		log.Fatalf("prepare joined statement: %v", err)
	}

	app := &App{
		DB:              db,
		StmtFollowerIDs: stmtFollowerIDs,
		StmtUserByID:    stmtUserByID,
		StmtJoined:      stmtJoined,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /simple", app.HandleSimple)
	mux.HandleFunc("GET /joined", app.HandleJoined)

	addr := ":" + getenv("PORT", "8080")
	log.Printf("listening on %s (db=%s)", addr, cfg.DBName)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
