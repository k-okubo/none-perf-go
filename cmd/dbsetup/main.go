// Command dbsetup creates the target database if it doesn't exist yet, and
// (re)creates the users/follows tables and the index needed by the
// /simple and /joined query patterns.
package main

import (
	"context"
	"database/sql"
	"log"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"

	"none-perf-go/internal/dbconfig"
)

const schemaSQL = `
DROP TABLE IF EXISTS follows;
DROP TABLE IF EXISTS users;

CREATE TABLE users (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE follows (
    id                 BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    followee_user_id   BIGINT NOT NULL REFERENCES users(id),
    follower_user_id   BIGINT NOT NULL REFERENCES users(id),
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_follows_followee_user_id ON follows (followee_user_id);
`

func main() {
	ctx := context.Background()
	cfg := dbconfig.FromEnv()

	if err := createDatabaseIfNotExists(ctx, cfg); err != nil {
		log.Fatalf("create database: %v", err)
	}

	db, err := sql.Open("pgx", cfg.DSN())
	if err != nil {
		log.Fatalf("open %s: %v", cfg.DBName, err)
	}
	defer db.Close()

	if _, err := db.ExecContext(ctx, schemaSQL); err != nil {
		log.Fatalf("create schema: %v", err)
	}

	log.Printf("database %q ready: users, follows tables created", cfg.DBName)
}

func createDatabaseIfNotExists(ctx context.Context, cfg dbconfig.Config) error {
	admin, err := sql.Open("pgx", cfg.DSNWithDB("postgres"))
	if err != nil {
		return err
	}
	defer admin.Close()

	var exists bool
	err = admin.QueryRowContext(ctx,
		"SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = $1)", cfg.DBName,
	).Scan(&exists)
	if err != nil {
		return err
	}
	if exists {
		return nil
	}

	// Database names can't be passed as bound parameters; quote the
	// identifier ourselves since it cannot be parameterized in DDL.
	quoted := `"` + strings.ReplaceAll(cfg.DBName, `"`, `""`) + `"`
	_, err = admin.ExecContext(ctx, "CREATE DATABASE "+quoted)
	return err
}
