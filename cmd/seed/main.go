// Command seed populates the users and follows tables created by
// cmd/dbsetup: N users, and M randomly-chosen followers for each of them.
package main

import (
	"context"
	"database/sql"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"

	"none-perf-go/internal/dbconfig"
)

// batchSize is the number of rows per multi-row INSERT. follows uses 2
// placeholders per row (20000 per batch), well under MySQL's 65535
// prepared-statement placeholder limit.
const batchSize = 10000

func main() {
	users := flag.Int("users", 0, "number of users to create (N, required, >= 1)")
	followers := flag.Int("followers-per-user", -1, "number of followers per user (M, required, >= 0)")
	flag.Parse()

	if *users < 1 || *followers < 0 {
		fmt.Fprintln(os.Stderr, "usage: seed -users=N -followers-per-user=M  (N >= 1, M >= 0)")
		os.Exit(1)
	}
	n, m := *users, *followers

	ctx := context.Background()
	cfg := dbconfig.FromEnv()

	db, err := sql.Open("mysql", cfg.DSN())
	if err != nil {
		log.Fatalf("open: %v", err)
	}
	defer db.Close()
	if err := db.PingContext(ctx); err != nil {
		log.Fatalf("connect: %v", err)
	}

	start := time.Now()

	usersInserted, err := seedUsers(ctx, db, n)
	if err != nil {
		log.Fatalf("seed users: %v", err)
	}

	followsInserted, err := seedFollows(ctx, db, n, m)
	if err != nil {
		log.Fatalf("seed follows: %v", err)
	}

	log.Printf("seeded users=%d follows=%d elapsed=%s", usersInserted, followsInserted, time.Since(start).Round(time.Millisecond))
}

// seedUsers inserts names user_1..user_n in batched multi-row INSERTs
// inside a single transaction. The transaction pins one connection, so on
// a table freshly recreated by dbsetup the AUTO_INCREMENT column assigns
// ids 1..n in insertion order without needing to read them back.
func seedUsers(ctx context.Context, db *sql.DB, n int) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var inserted int64
	args := make([]any, 0, batchSize)
	for offset := 0; offset < n; offset += batchSize {
		count := min(batchSize, n-offset)
		args = args[:0]
		for i := 0; i < count; i++ {
			args = append(args, fmt.Sprintf("user_%d", offset+i+1))
		}
		query := "INSERT INTO users (name) VALUES " + placeholderRows(count, 1)
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return 0, err
		}
		inserted += int64(count)
	}
	return inserted, tx.Commit()
}

// seedFollows inserts n*m rows {followee_user_id, follower_user_id}: m
// rows per followee (1..n), each with a uniformly random follower in
// [1, n]. No self-follow exclusion or de-duplication, as this data only
// needs to exercise the query patterns under test, not model a realistic
// social graph.
func seedFollows(ctx context.Context, db *sql.DB, n, m int) (int64, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	total := n * m
	var inserted int64
	args := make([]any, 0, 2*batchSize)
	for offset := 0; offset < total; offset += batchSize {
		count := min(batchSize, total-offset)
		args = args[:0]
		for i := 0; i < count; i++ {
			followeeID := (offset+i)/m + 1
			followerID := rand.IntN(n) + 1
			args = append(args, followeeID, followerID)
		}
		query := "INSERT INTO follows (followee_user_id, follower_user_id) VALUES " + placeholderRows(count, 2)
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return 0, err
		}
		inserted += int64(count)
	}
	return inserted, tx.Commit()
}

// placeholderRows returns "(?,...),(?,...),..." for rows rows of cols
// placeholders each.
func placeholderRows(rows, cols int) string {
	row := "(?" + strings.Repeat(",?", cols-1) + ")"
	return row + strings.Repeat(","+row, rows-1)
}
