// Command seed populates the users and follows tables created by
// cmd/dbsetup: N users, and M randomly-chosen followers for each of them.
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"math/rand/v2"
	"os"
	"time"

	"github.com/jackc/pgx/v5"

	"none-perf-go/internal/dbconfig"
)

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

	conn, err := pgx.Connect(ctx, cfg.DSN())
	if err != nil {
		log.Fatalf("connect: %v", err)
	}
	defer conn.Close(ctx)

	start := time.Now()

	usersCopied, err := conn.CopyFrom(ctx,
		pgx.Identifier{"users"}, []string{"name"},
		pgx.CopyFromFunc(usersSource(n)),
	)
	if err != nil {
		log.Fatalf("seed users: %v", err)
	}

	followsCopied, err := conn.CopyFrom(ctx,
		pgx.Identifier{"follows"}, []string{"followee_user_id", "follower_user_id"},
		pgx.CopyFromFunc(followsSource(n, m)),
	)
	if err != nil {
		log.Fatalf("seed follows: %v", err)
	}

	log.Printf("seeded users=%d follows=%d elapsed=%s", usersCopied, followsCopied, time.Since(start).Round(time.Millisecond))
}

// usersSource generates rows {name} for user_1..user_n, relying on the
// users.id IDENTITY column (and a table freshly recreated by dbsetup) to
// assign ids 1..n in insertion order without needing to read them back.
func usersSource(n int) func() ([]any, error) {
	i := 0
	return func() ([]any, error) {
		if i >= n {
			return nil, nil
		}
		i++
		return []any{fmt.Sprintf("user_%d", i)}, nil
	}
}

// followsSource generates n*m rows {followee_user_id, follower_user_id}: m
// rows per followee (1..n), each with a uniformly random follower in
// [1, n]. No self-follow exclusion or de-duplication, as this data only
// needs to exercise the query patterns under test, not model a realistic
// social graph.
func followsSource(n, m int) func() ([]any, error) {
	total := n * m
	i := 0
	return func() ([]any, error) {
		if i >= total {
			return nil, nil
		}
		followeeID := i/m + 1
		followerID := rand.IntN(n) + 1
		i++
		return []any{followeeID, followerID}, nil
	}
}
